package transfer

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
	"github.com/tridroid/tridroid/internal/phonefs"
)

const chunk = 64 << 10

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*13 + i/509)
	}
	return b
}

// lookupTable maps device IDs to filesystems and can be swapped by tests.
type lookupTable struct {
	mu sync.Mutex
	m  map[string]*phonefs.FS
}

func (l *lookupTable) set(id string, fs *phonefs.FS) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if fs == nil {
		delete(l.m, id)
		return
	}
	l.m[id] = fs
}

func (l *lookupTable) get(id string) (Device, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fs, ok := l.m[id]
	if !ok {
		return nil, false
	}
	return fs, true
}

type harness struct {
	t      *testing.T
	e      *Engine
	lookup *lookupTable
	dir    string
}

func newHarness(t *testing.T, fs *phonefs.FS, opts Options) *harness {
	t.Helper()
	h := &harness{t: t, lookup: &lookupTable{m: map[string]*phonefs.FS{}}}
	h.lookup.set("phone", fs)
	if opts.DataDir == "" {
		opts.DataDir = t.TempDir()
	}
	h.dir = opts.DataDir
	if opts.ChunkSize == 0 {
		opts.ChunkSize = chunk
	}
	e, err := NewEngine(opts, h.lookup.get, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.e = e
	t.Cleanup(func() { e.Close() })
	return h
}

func (h *harness) job(id string) Snapshot {
	for _, s := range h.e.Jobs() {
		if s.ID == id {
			return s
		}
	}
	for _, s := range h.e.History() {
		if s.ID == id {
			return s
		}
	}
	h.t.Fatalf("job %s not found", id)
	return Snapshot{}
}

func (h *harness) waitState(id string, want State) Snapshot {
	h.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s := h.job(id); s.State == want {
			return s
		}
		time.Sleep(2 * time.Millisecond)
	}
	s := h.job(id)
	h.t.Fatalf("job %s: state %s (%s), want %s", id, s.State, s.Reason, want)
	return s
}

func (h *harness) enqueue(spec JobSpec) string {
	h.t.Helper()
	spec.DeviceID = "phone"
	if spec.StorageID == 0 {
		spec.StorageID = sid
	}
	if spec.Conflict == "" {
		spec.Conflict = KeepBoth
	}
	id, err := h.e.Enqueue(ctx, spec)
	if err != nil {
		h.t.Fatal(err)
	}
	return id
}

func noPartFiles(t *testing.T, root string) {
	t.Helper()
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if strings.HasSuffix(p, ".tridroid-part") {
			t.Errorf("leftover part file %s", p)
		}
		return nil
	})
}

func TestEngine_DownloadFolder(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	a, b, c := pattern(200_000), pattern(10), pattern(chunk*2)
	d.AddFile(sid, "/DCIM/Camera/a.jpg", a)
	d.AddFile(sid, "/DCIM/Camera/b.jpg", b)
	d.AddFile(sid, "/DCIM/Deep/x/c.bin", c)
	h := newHarness(t, fs, Options{})
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/DCIM"}, DestDir: dest})
	s := h.waitState(id, Completed)
	if s.FilesDone != 3 || s.FilesTotal != 3 || s.BytesDone != int64(len(a)+len(b)+len(c)) {
		t.Fatalf("snapshot %+v", s)
	}
	for p, want := range map[string][]byte{"DCIM/Camera/a.jpg": a, "DCIM/Camera/b.jpg": b, "DCIM/Deep/x/c.bin": c} {
		got, err := os.ReadFile(filepath.Join(dest, p))
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s: err %v equal %v", p, err, bytes.Equal(got, want))
		}
	}
	noPartFiles(t, dest)
}

func TestEngine_DownloadSetsModTime(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a.txt", []byte("x"))
	h := newHarness(t, fs, Options{})
	dest := t.TempDir()
	h.waitState(h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a.txt"}, DestDir: dest}), Completed)
	st, err := os.Stat(filepath.Join(dest, "a.txt"))
	if err != nil || st.ModTime().Year() != 2026 || st.ModTime().Month() != 6 {
		t.Fatalf("mtime %v err %v", st.ModTime(), err)
	}
}

func TestEngine_UploadChunkedUsesEdit(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	src := filepath.Join(t.TempDir(), "big.bin")
	data := pattern(1 << 20)
	writeFile(t, src, data)
	h := newHarness(t, fs, Options{})
	h.waitState(h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/Download"}), Completed)
	got, ok := d.ReadFile(sid, "/Download/big.bin")
	if !ok || !bytes.Equal(got, data) {
		t.Fatalf("ok %v equal %v", ok, bytes.Equal(got, data))
	}
	if n := d.OpCount(uint16(mtp.OpSendPartialObject)); n != 16 {
		t.Fatalf("SendPartialObject ops %d", n)
	}
	if d.Exists(sid, "/Download/big.bin.tridroid-part") {
		t.Fatal("temporary name left behind")
	}
}

func TestEngine_UploadFallbackWithoutEdit(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	src := filepath.Join(t.TempDir(), "big.bin")
	data := pattern(1 << 20)
	writeFile(t, src, data)
	h := newHarness(t, fs, Options{})
	h.waitState(h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/"}), Completed)
	got, _ := d.ReadFile(sid, "/big.bin")
	if !bytes.Equal(got, data) || d.OpCount(uint16(mtp.OpSendObject)) != 1 {
		t.Fatalf("equal %v sendobject %d", bytes.Equal(got, data), d.OpCount(uint16(mtp.OpSendObject)))
	}
}

func TestEngine_UploadFolderWithSmallFiles(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	root := filepath.Join(t.TempDir(), "Album")
	for i := 0; i < 20; i++ {
		writeFile(t, filepath.Join(root, "sub", string(rune('a'+i))+".txt"), []byte{byte(i)})
	}
	h := newHarness(t, fs, Options{})
	s := h.waitState(h.enqueue(JobSpec{Direction: Upload, Sources: []string{root}, DestDir: "/Pictures"}), Completed)
	if s.FilesDone != 20 {
		t.Fatalf("files %d", s.FilesDone)
	}
	if got, ok := d.ReadFile(sid, "/Pictures/Album/sub/t.txt"); !ok || got[0] != 19 {
		t.Fatalf("got %v ok %v", got, ok)
	}
}

func TestEngine_ReplaceUpload(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	d.AddFile(sid, "/a.txt", []byte("old"))
	src := filepath.Join(t.TempDir(), "a.txt")
	writeFile(t, src, []byte("new!"))
	h := newHarness(t, fs, Options{})
	h.waitState(h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/", Conflict: Replace}), Completed)
	if got, _ := d.ReadFile(sid, "/a.txt"); string(got) != "new!" {
		t.Fatalf("got %q", got)
	}
}

func TestEngine_PauseResume(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 20)
	d.AddFile(sid, "/v.mp4", data)
	var once sync.Once
	var h *harness
	var id string
	ready := make(chan struct{})
	h = newHarness(t, fs, Options{AfterStep: func(jobID string) {
		<-ready
		once.Do(func() { h.e.Pause(jobID) })
	}})
	dest := t.TempDir()
	id = h.enqueue(JobSpec{Direction: Download, Sources: []string{"/v.mp4"}, DestDir: dest})
	close(ready)
	s := h.waitState(id, Paused)
	before := s.BytesDone
	time.Sleep(200 * time.Millisecond)
	if after := h.job(id).BytesDone; after != before || before == 0 || before == int64(len(data)) {
		t.Fatalf("before %d after %d", before, after)
	}
	if err := h.e.Resume(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Completed)
	if got, _ := os.ReadFile(filepath.Join(dest, "v.mp4")); !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
}

func TestEngine_DeviceDetachMidJobPausesAndResumes(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 10)
	d.AddFile(sid, "/movie.mkv", data)
	var once sync.Once
	h := newHarness(t, fs, Options{AfterStep: func(string) { once.Do(d.Unplug) }})
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/movie.mkv"}, DestDir: dest})
	s := h.waitState(id, Paused)
	if s.Reason != ReasonDisconnected {
		t.Fatalf("reason %q", s.Reason)
	}
	done := s.BytesDone
	if done == 0 {
		t.Fatal("no progress before unplug")
	}
	// Phone comes back as a new session with the same content.
	fs2, d2 := newPhone(t, mtptest.Options{})
	d2.AddFile(sid, "/movie.mkv", data)
	h.lookup.set("phone", fs2)
	h.e.DeviceAttached("phone")
	h.waitState(id, Completed)
	if got := d2.BytesRead(); got != int64(len(data))-done {
		t.Fatalf("re-read %d bytes, want %d", got, int64(len(data))-done)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "movie.mkv")); !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
}

func TestEngine_DeviceMissingPauses(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a", pattern(10))
	h := newHarness(t, fs, Options{})
	h.e.PauseAll()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a"}, DestDir: t.TempDir()})
	h.lookup.set("phone", nil)
	h.e.DeviceDetached("phone")
	h.e.Resume(id)
	if s := h.waitState(id, Paused); s.Reason != ReasonDisconnected {
		t.Fatalf("reason %q", s.Reason)
	}
}

func TestEngine_RoundRobin(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a.bin", pattern(chunk*8))
	d.AddFile(sid, "/b.bin", pattern(chunk*8))
	var mu sync.Mutex
	var order []string
	h := newHarness(t, fs, Options{MaxActive: 2, AfterStep: func(id string) {
		mu.Lock()
		order = append(order, id)
		mu.Unlock()
	}})
	h.e.PauseAll()
	dest := t.TempDir()
	a := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a.bin"}, DestDir: dest})
	b := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/b.bin"}, DestDir: dest})
	h.e.ResumeAll()
	h.waitState(a, Completed)
	h.waitState(b, Completed)
	mu.Lock()
	defer mu.Unlock()
	firstB := -1
	lastA := -1
	for i, id := range order {
		if id == b && firstB < 0 {
			firstB = i
		}
		if id == a {
			lastA = i
		}
	}
	if firstB < 0 || firstB > lastA {
		t.Fatalf("not interleaved: %v", order)
	}
}

func TestEngine_Cancel(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/v.mp4", pattern(chunk*20))
	var once sync.Once
	var h *harness
	ready := make(chan struct{})
	h = newHarness(t, fs, Options{AfterStep: func(id string) { <-ready; once.Do(func() { h.e.Cancel(id) }) }})
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/v.mp4"}, DestDir: dest})
	close(ready)
	h.waitState(id, Canceled)
	time.Sleep(50 * time.Millisecond)
	noPartFiles(t, dest)
	if _, err := os.Stat(filepath.Join(dest, "v.mp4")); !os.IsNotExist(err) {
		t.Fatal("final file exists after cancel")
	}
}

func TestEngine_CancelUploadRemovesRemotePartial(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	src := filepath.Join(t.TempDir(), "big.bin")
	writeFile(t, src, pattern(chunk*20))
	var once sync.Once
	var h *harness
	ready := make(chan struct{})
	h = newHarness(t, fs, Options{AfterStep: func(id string) { <-ready; once.Do(func() { h.e.Cancel(id) }) }})
	id := h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/"})
	close(ready)
	h.waitState(id, Canceled)
	deadline := time.Now().Add(2 * time.Second)
	for d.Exists(sid, "/big.bin.tridroid-part") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if d.Exists(sid, "/big.bin.tridroid-part") || d.Exists(sid, "/big.bin") {
		t.Fatal("partial upload left on phone")
	}
}

func TestEngine_RestartRestoresPaused(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 20)
	d.AddFile(sid, "/v.mp4", data)
	dataDir := t.TempDir()
	dest := t.TempDir()
	closed := make(chan struct{})
	var once sync.Once
	var a *harness
	ready := make(chan struct{})
	a = newHarness(t, fs, Options{DataDir: dataDir, AfterStep: func(string) {
		<-ready
		once.Do(func() { go func() { a.e.Close(); close(closed) }() })
	}})
	id := a.enqueue(JobSpec{Direction: Download, Sources: []string{"/v.mp4"}, DestDir: dest})
	close(ready)
	<-closed
	b := newHarness(t, fs, Options{DataDir: dataDir})
	s := b.job(id)
	if s.State != Paused || s.Reason != ReasonRestarted || s.BytesDone == 0 {
		t.Fatalf("restored %+v", s)
	}
	b.e.Resume(id)
	b.waitState(id, Completed)
	if got, _ := os.ReadFile(filepath.Join(dest, "v.mp4")); !bytes.Equal(got, data) {
		t.Fatal("content differs after restart")
	}
}

func TestEngine_EmptyFileAndFolder(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	d.AddFile(sid, "/In/empty.txt", nil)
	d.AddDir(sid, "/In/EmptyDir")
	h := newHarness(t, fs, Options{})
	dest := t.TempDir()
	h.waitState(h.enqueue(JobSpec{Direction: Download, Sources: []string{"/In"}, DestDir: dest}), Completed)
	if st, err := os.Stat(filepath.Join(dest, "In/empty.txt")); err != nil || st.Size() != 0 {
		t.Fatalf("empty file: %v", err)
	}
	if st, err := os.Stat(filepath.Join(dest, "In/EmptyDir")); err != nil || !st.IsDir() {
		t.Fatalf("empty dir: %v", err)
	}
	up := filepath.Join(t.TempDir(), "Up")
	os.MkdirAll(filepath.Join(up, "E"), 0o755)
	writeFile(t, filepath.Join(up, "zero.bin"), nil)
	h.waitState(h.enqueue(JobSpec{Direction: Upload, Sources: []string{up}, DestDir: "/"}), Completed)
	if !d.Exists(sid, "/Up/E") || !d.Exists(sid, "/Up/zero.bin") {
		t.Fatal("upload of empty file/folder missing")
	}
}

func TestEngine_SizeMismatchFails(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	hd := d.AddFile(sid, "/lie.bin", pattern(100))
	d.SetReportedSize(hd, 5000)
	h := newHarness(t, fs, Options{})
	dest := t.TempDir()
	s := h.waitState(h.enqueue(JobSpec{Direction: Download, Sources: []string{"/lie.bin"}, DestDir: dest}), Failed)
	if !strings.Contains(s.Reason, "size mismatch") {
		t.Fatalf("reason %q", s.Reason)
	}
	if _, err := os.Stat(filepath.Join(dest, "lie.bin")); !os.IsNotExist(err) {
		t.Fatal("final file exists")
	}
	noPartFiles(t, dest)
}

func TestEngine_RetryAfterFailure(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(1000)
	d.AddFile(sid, "/a.bin", data)
	h := newHarness(t, fs, Options{})
	d.FailNext(uint16(mtp.OpGetPartialObject64), uint16(mtp.RespGeneralError))
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a.bin"}, DestDir: dest})
	h.waitState(id, Failed)
	if err := h.e.Retry(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Completed)
	if got, _ := os.ReadFile(filepath.Join(dest, "a.bin")); !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
}

func TestEngine_MoveToAndHistory(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a", pattern(10))
	h := newHarness(t, fs, Options{})
	h.e.PauseAll()
	a := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a"}, DestDir: t.TempDir()})
	b := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a"}, DestDir: t.TempDir()})
	if err := h.e.MoveTo(b, 0); err != nil {
		t.Fatal(err)
	}
	if js := h.e.Jobs(); js[0].ID != b || js[1].ID != a {
		t.Fatalf("order %s %s", js[0].ID, js[1].ID)
	}
	var finished []string
	var mu sync.Mutex
	h.e.OnFinished(func(s Snapshot) { mu.Lock(); finished = append(finished, s.ID); mu.Unlock() })
	h.e.ResumeAll()
	h.waitState(a, Completed)
	h.waitState(b, Completed)
	if len(h.e.Jobs()) != 0 || len(h.e.History()) != 2 {
		t.Fatalf("jobs %d history %d", len(h.e.Jobs()), len(h.e.History()))
	}
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	if len(finished) != 2 {
		t.Fatalf("finished callbacks %v", finished)
	}
	mu.Unlock()
	if err := h.e.ClearHistory(); err != nil || len(h.e.History()) != 0 {
		t.Fatal("clear history")
	}
}

func TestEngine_Emits(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a", pattern(10))
	var mu sync.Mutex
	var got [][]Snapshot
	lookup := &lookupTable{m: map[string]*phonefs.FS{"phone": fs}}
	e, err := NewEngine(Options{DataDir: t.TempDir(), ChunkSize: chunk}, lookup.get, func(s []Snapshot) {
		mu.Lock()
		got = append(got, s)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if _, err := e.Enqueue(ctx, JobSpec{DeviceID: "phone", StorageID: sid, Direction: Download, Sources: []string{"/a"}, DestDir: t.TempDir(), Conflict: KeepBoth}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("expected at least two emissions (queued, completed)")
}

func TestEngine_Configure(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a.bin", pattern(chunk*4))
	var mu sync.Mutex
	steps := 0
	h := newHarness(t, fs, Options{AfterStep: func(string) { mu.Lock(); steps++; mu.Unlock() }})
	h.e.Configure(chunk*4, 5)
	h.waitState(h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a.bin"}, DestDir: t.TempDir()}), Completed)
	mu.Lock()
	defer mu.Unlock()
	if steps != 1 {
		t.Fatalf("steps %d, want 1 with a 4-chunk step size", steps)
	}
}

func TestEngine_OnFinishedFiresForCancel(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a", pattern(10))
	h := newHarness(t, fs, Options{})
	h.e.PauseAll()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/a"}, DestDir: t.TempDir()})
	got := make(chan Snapshot, 1)
	h.e.OnFinished(func(s Snapshot) { got <- s })
	h.e.Cancel(id)
	select {
	case s := <-got:
		if s.State != Canceled {
			t.Fatalf("state %s", s.State)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no callback for cancel")
	}
}
