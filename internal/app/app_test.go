package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/device"
	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
	"github.com/tridroid/tridroid/internal/phonefs"
	"github.com/tridroid/tridroid/internal/transfer"
)

const sid = 0x10001

type fakeDevices struct{ fs *phonefs.FS }

func (f *fakeDevices) Devices() []device.Device {
	return []device.Device{{ID: "SER", Name: "Pixel", State: device.StateReady}}
}
func (f *fakeDevices) FS(id string) (*phonefs.FS, bool) { return f.fs, id == "SER" && f.fs != nil }
func (f *fakeDevices) Refresh(string)                   {}
func (f *fakeDevices) ReportError(string, error)        {}

type event struct {
	name string
	data any
}

type recorder struct {
	mu     sync.Mutex
	events []event
}

func (r *recorder) Emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, event{name, data})
	r.mu.Unlock()
}

func (r *recorder) find(name string) []any {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []any
	for _, e := range r.events {
		if e.name == name {
			out = append(out, e.data)
		}
	}
	return out
}

func newCore(t *testing.T) (*Core, *mtptest.Device, *recorder) {
	t.Helper()
	d := mtptest.New(mtptest.Options{Storages: []mtptest.StorageSpec{{ID: sid, Description: "Internal", Capacity: 1 << 30}}})
	s, err := mtp.OpenSession(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	home := t.TempDir()
	c, err := NewCore(Config{DataDir: t.TempDir(), Home: home, Devices: &fakeDevices{fs: phonefs.New(s)}, Emitter: rec})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, d, rec
}

func TestFilesService_RenameEmitsFilesChanged(t *testing.T) {
	c, d, rec := newCore(t)
	d.AddFile(sid, "/Download/a.txt", []byte("x"))
	f := &FilesService{c: c}
	e, err := f.Rename("SER", sid, "/Download/a.txt", "b.txt")
	if err != nil || e.Path != "/Download/b.txt" {
		t.Fatalf("e %+v err %v", e, err)
	}
	evs := rec.find(EventFilesChanged)
	if len(evs) != 1 || evs[0].(FilesChanged) != (FilesChanged{Dev: "SER", Storage: sid, Dir: "/Download"}) {
		t.Fatalf("events %+v", evs)
	}
}

func TestFilesService_DeleteAndMkdir(t *testing.T) {
	c, d, rec := newCore(t)
	d.AddFile(sid, "/x/a.txt", []byte("x"))
	d.AddFile(sid, "/x/b.txt", []byte("x"))
	f := &FilesService{c: c}
	if err := f.Delete("SER", sid, []string{"/x/a.txt", "/x/b.txt"}); err != nil {
		t.Fatal(err)
	}
	if d.Exists(sid, "/x/a.txt") || d.Exists(sid, "/x/b.txt") {
		t.Fatal("not deleted")
	}
	if _, err := f.Mkdir("SER", sid, "/x", "New folder"); err != nil || !d.Exists(sid, "/x/New folder") {
		t.Fatalf("mkdir %v", err)
	}
	if len(rec.find(EventFilesChanged)) < 2 {
		t.Fatal("expected files:changed events")
	}
	if _, err := f.List("NOPE", sid, "/"); err == nil {
		t.Fatal("unknown device should fail")
	}
}

func TestFilesService_HiddenFilesFiltered(t *testing.T) {
	c, d, _ := newCore(t)
	d.AddFile(sid, "/.hidden", []byte("x"))
	d.AddFile(sid, "/shown", []byte("x"))
	f := &FilesService{c: c}
	es, _ := f.List("SER", sid, "/")
	if len(es) != 1 || es[0].Name != "shown" {
		t.Fatalf("entries %+v", es)
	}
	st := c.Settings()
	st.ShowHidden = true
	if err := c.SetSettings(st); err != nil {
		t.Fatal(err)
	}
	if es, _ := f.List("SER", sid, "/"); len(es) != 2 {
		t.Fatalf("entries %+v", es)
	}
}

func TestTransferService_DownloadDefaultsAndFinishEvent(t *testing.T) {
	c, d, rec := newCore(t)
	d.AddFile(sid, "/DCIM/a.jpg", []byte("jpeg"))
	ts := &TransferService{c: c}
	id, err := ts.Download(transfer.JobSpec{DeviceID: "SER", StorageID: sid, Sources: []string{"/DCIM/a.jpg"}})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h := ts.History(); len(h) == 1 && h[0].ID == id {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	got, err := os.ReadFile(filepath.Join(c.Settings().DownloadDir, "a.jpg"))
	if err != nil || string(got) != "jpeg" {
		t.Fatalf("got %q err %v", got, err)
	}
	if len(rec.find(EventTransfersChanged)) == 0 {
		t.Fatal("no transfers:changed")
	}
}

func TestTransferService_UploadEmitsFilesChanged(t *testing.T) {
	c, d, rec := newCore(t)
	src := filepath.Join(t.TempDir(), "up.txt")
	os.WriteFile(src, []byte("hello"), 0o644)
	ts := &TransferService{c: c}
	if _, err := ts.Upload(transfer.JobSpec{DeviceID: "SER", StorageID: sid, Sources: []string{src}, DestDir: "/Download"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(rec.find(EventFilesChanged)) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if !d.Exists(sid, "/Download/up.txt") {
		t.Fatal("not uploaded")
	}
	evs := rec.find(EventFilesChanged)
	if len(evs) == 0 || evs[0].(FilesChanged).Dir != "/Download" {
		t.Fatalf("events %+v", evs)
	}
}

func TestTransferService_Conflicts(t *testing.T) {
	c, d, _ := newCore(t)
	d.AddFile(sid, "/Download/a.txt", []byte("x"))
	ts := &TransferService{c: c}
	src := filepath.Join(t.TempDir(), "A.txt")
	os.WriteFile(src, []byte("y"), 0o644)
	names, err := ts.Conflicts(transfer.JobSpec{DeviceID: "SER", StorageID: sid, Direction: transfer.Upload, Sources: []string{src}, DestDir: "/Download"})
	if err != nil || len(names) != 1 || names[0] != "A.txt" {
		t.Fatalf("names %v err %v", names, err)
	}
}

func TestScan_Totals(t *testing.T) {
	c, d, rec := newCore(t)
	d.AddFile(sid, "/DCIM/a.jpg", make([]byte, 100))
	d.AddFile(sid, "/DCIM/b.mp4", make([]byte, 50))
	d.AddFile(sid, "/Music/c.mp3", make([]byte, 7))
	f := &FilesService{c: c}
	if err := f.Scan("SER", sid); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, ev := range rec.find(EventScanProgress) {
			r := ev.(ScanResult)
			if r.Done {
				if r.Files != 3 || r.Totals[phonefs.CatImage].Bytes != 100 || r.Totals[phonefs.CatAudio].Count != 1 {
					t.Fatalf("result %+v", r)
				}
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
}

// A preview must not hold the phone in one huge transaction: it reads in chunks so listings,
// thumbnails and transfers can run in between.
func TestFilesService_PreviewFetchReadsInChunks(t *testing.T) {
	c, d, _ := newCore(t)
	data := make([]byte, 3*previewChunk+123)
	for i := range data {
		data[i] = byte(i)
	}
	name := fmt.Sprintf("/DCIM/clip-%d.mp4", time.Now().UnixNano()) // previews are cached in the temp dir
	d.AddFile(sid, name, data)
	f := NewFilesService(c)
	local, err := f.fetchTemp("SER", sid, name)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(local)
	if len(got) != len(data) || got[len(got)-1] != data[len(data)-1] {
		t.Fatal("preview copy differs")
	}
	if n := d.OpCount(uint16(mtp.OpGetObject)); n != 0 {
		t.Fatalf("used %d whole-object reads", n)
	}
	if n := d.OpCount(uint16(mtp.OpGetPartialObject64)); n < 4 {
		t.Fatalf("partial reads = %d, want >= 4", n)
	}
}

// History lists every file of a finished transfer, and the UI is told when history changes even if
// the transfer finished too quickly to ever appear in the active list.
func TestTransferService_HistoryListsEveryFileAndEmitsHistoryChanged(t *testing.T) {
	c, d, rec := newCore(t)
	dir := t.TempDir()
	var srcs []string
	for _, n := range []string{"a.mp3", "b.mp3", "c.mp3"} {
		p := filepath.Join(dir, n)
		os.WriteFile(p, []byte(n), 0o644)
		srcs = append(srcs, p)
	}
	ts := &TransferService{c: c}
	if _, err := ts.Upload(transfer.JobSpec{DeviceID: "SER", StorageID: sid, Sources: srcs, DestDir: "/Music"}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(rec.find(EventHistoryChanged)) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if len(rec.find(EventHistoryChanged)) == 0 {
		t.Fatal("no history:changed event")
	}
	if !d.Exists(sid, "/Music/c.mp3") {
		t.Fatal("not uploaded")
	}
	h := ts.History()
	if len(h) != 1 || len(h[0].Files) != 3 {
		t.Fatalf("history %+v", h)
	}
	f := h[0].Files[1]
	if f.Name != "b.mp3" || f.Path != "/Music/b.mp3" || f.Size != 5 || f.State != transfer.Completed {
		t.Fatalf("file %+v", f)
	}
}

// Home's category cards show every file of a kind from anywhere on the phone, newest first, built
// from the storage scan; deleted files drop out.
func TestFilesService_ByCategoryListsMatchingFilesFromEveryFolder(t *testing.T) {
	c, d, rec := newCore(t)
	d.AddFile(sid, "/DCIM/Camera/old.jpg", make([]byte, 10))
	d.AddFile(sid, "/Pictures/Screenshots/new.png", make([]byte, 20))
	d.AddFile(sid, "/Download/notes.pdf", make([]byte, 5))
	d.AddFile(sid, "/WhatsApp/Media/mid.jpeg", make([]byte, 30))
	f := &FilesService{c: c}
	if err := f.Scan("SER", sid); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !scanDone(rec) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	got := f.ByCategory("SER", sid, phonefs.CatImage)
	if !got.Done || len(got.Entries) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, e := range got.Entries {
		if e.Category != phonefs.CatImage || e.Path == "" {
			t.Fatalf("entry %+v", e)
		}
	}
	for i := 1; i < len(got.Entries); i++ {
		if got.Entries[i].Modified.After(got.Entries[i-1].Modified) {
			t.Fatal("not newest first")
		}
	}
	if err := f.Delete("SER", sid, []string{"/Pictures/Screenshots/new.png"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.ByCategory("SER", sid, phonefs.CatImage).Entries); n != 2 {
		t.Fatalf("after delete: %d", n)
	}
}

func scanDone(rec *recorder) bool {
	for _, ev := range rec.find(EventScanProgress) {
		if ev.(ScanResult).Done {
			return true
		}
	}
	return false
}
