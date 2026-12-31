package transfer

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
)

// After a reconnect Android hands out object handles again, so a handle remembered from the old
// connection may now name a different file. These tests replug a phone whose old handle numbers
// belong to a decoy and check that nothing touches it.

func TestEngine_UserPauseThenReplugDoesNotReuseOldHandle_Download(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 4)
	d.AddFile(sid, "/movie.mkv", data) // handle 1
	var h *harness
	var once sync.Once
	h = newHarness(t, fs, Options{AfterStep: func(id string) { once.Do(func() { _ = h.e.Pause(id) }) }})
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/movie.mkv"}, DestDir: dest})
	h.waitState(id, Paused)

	h.e.DeviceDetached("phone")
	fs2, d2 := newPhone(t, mtptest.Options{})
	d2.AddFile(sid, "/decoy.bin", bytes.Repeat([]byte{0xEE}, chunk*8)) // now handle 1
	d2.AddFile(sid, "/movie.mkv", data)
	h.lookup.set("phone", fs2)
	h.e.DeviceAttached("phone")
	if err := h.e.Resume(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Completed)
	if got, _ := os.ReadFile(filepath.Join(dest, "movie.mkv")); !bytes.Equal(got, data) {
		t.Fatal("downloaded file contains bytes from another object")
	}
}

func uploadEditSetup(t *testing.T) (*harness, *mtptest.Device, string, []byte) {
	fs, _ := newPhone(t, mtptest.Options{SupportsEdit: true})
	data := pattern(chunk * 4)
	src := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var h *harness
	var once sync.Once
	h = newHarness(t, fs, Options{AfterStep: func(id string) { once.Do(func() { _ = h.e.Pause(id) }) }})
	id := h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/up"})
	s := h.waitState(id, Paused)
	if s.BytesDone == 0 {
		t.Fatal("no progress before pause")
	}
	h.e.DeviceDetached("phone")
	// The phone returns: same files, but the decoy now owns the old handle numbers 1 and 2.
	fs2, d2 := newPhone(t, mtptest.Options{SupportsEdit: true})
	d2.AddFile(sid, "/x/decoy.bin", []byte("precious"))
	d2.AddFile(sid, "/up/big.bin"+partSuffix, data[:s.BytesDone])
	h.lookup.set("phone", fs2)
	h.e.DeviceAttached("phone")
	return h, d2, id, data
}

func TestEngine_UserPauseThenReplugDoesNotReuseOldHandle_Upload(t *testing.T) {
	h, d2, id, data := uploadEditSetup(t)
	if err := h.e.Resume(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Completed)
	if got, ok := d2.ReadFile(sid, "/x/decoy.bin"); !ok || string(got) != "precious" {
		t.Fatalf("decoy was modified or renamed: %q %v", got, ok)
	}
	if got, _ := d2.ReadFile(sid, "/up/big.bin"); !bytes.Equal(got, data) {
		t.Fatal("uploaded file differs")
	}
}

func TestEngine_CancelAfterReplugDeletesOnlyOurTempFile(t *testing.T) {
	h, d2, id, _ := uploadEditSetup(t)
	if err := h.e.Cancel(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Canceled)
	if !d2.Exists(sid, "/x/decoy.bin") || !d2.Exists(sid, "/x") {
		t.Fatal("cancel deleted an unrelated object")
	}
	for deadline := time.Now().Add(2 * time.Second); d2.Exists(sid, "/up/big.bin"+partSuffix); {
		if time.Now().After(deadline) {
			t.Fatal("temp file left behind")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !d2.Exists(sid, "/x/decoy.bin") {
		t.Fatal("cancel deleted an unrelated object")
	}
}

func TestEngine_InterruptedSmallUploadDoesNotDeleteByStaleHandle(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	src := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.AddDir(sid, "/up") // handle 1; note.txt will be handle 2
	d.UnplugDuring(uint16(mtp.OpSendObject))
	h := newHarness(t, fs, Options{})
	id := h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/up"})
	h.waitState(id, Paused)
	h.e.DeviceDetached("phone")

	fs2, d2 := newPhone(t, mtptest.Options{})
	d2.AddDir(sid, "/up")                          // 1
	d2.AddFile(sid, "/up/keep.jpg", []byte("jpg")) // 2 — the old handle number
	h.lookup.set("phone", fs2)
	h.e.DeviceAttached("phone")
	h.waitState(id, Completed)
	if !d2.Exists(sid, "/up/keep.jpg") {
		t.Fatal("resumed upload deleted an unrelated file by its old handle")
	}
	if got, _ := d2.ReadFile(sid, "/up/note.txt"); string(got) != "hello" {
		t.Fatalf("got %q", got)
	}
}

func TestEngine_ReplaceLargeUploadNeverDeletesSameNamedFolder(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{SupportsEdit: true})
	d.AddFile(sid, "/up/Backup/inside.txt", []byte("keep me"))
	data := pattern(chunk * 3)
	src := filepath.Join(t.TempDir(), "Backup")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, fs, Options{})
	id := h.enqueue(JobSpec{Direction: Upload, Sources: []string{src}, DestDir: "/up", Conflict: Replace})
	h.waitState(id, Completed)
	if got, ok := d.ReadFile(sid, "/up/Backup/inside.txt"); !ok || string(got) != "keep me" {
		t.Fatal("replace deleted a folder with the same name")
	}
}

func TestEngine_DownloadResumesSafelyWhenPartFileVanished(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 4)
	d.AddFile(sid, "/movie.mkv", data)
	var h *harness
	var once sync.Once
	h = newHarness(t, fs, Options{AfterStep: func(id string) { once.Do(func() { _ = h.e.Pause(id) }) }})
	dest := t.TempDir()
	id := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/movie.mkv"}, DestDir: dest})
	h.waitState(id, Paused)
	parts, _ := filepath.Glob(filepath.Join(dest, "*"+partSuffix))
	if len(parts) != 1 {
		t.Fatalf("parts: %v", parts)
	}
	os.Remove(parts[0]) // user cleaned up Downloads, or the OS lost the unsynced data
	if err := h.e.Resume(id); err != nil {
		t.Fatal(err)
	}
	h.waitState(id, Completed)
	if got, _ := os.ReadFile(filepath.Join(dest, "movie.mkv")); !bytes.Equal(got, data) {
		t.Fatal("finished file is not the phone's file (zero-filled gap?)")
	}
}

func TestEngine_TwoJobsSameDestinationDoNotShareAPartFile(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	data := pattern(chunk * 6)
	d.AddFile(sid, "/movie.mkv", data)
	h := newHarness(t, fs, Options{MaxActive: 2})
	h.e.PauseAll()
	dest := t.TempDir()
	a := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/movie.mkv"}, DestDir: dest})
	b := h.enqueue(JobSpec{Direction: Download, Sources: []string{"/movie.mkv"}, DestDir: dest})
	h.e.ResumeAll()
	h.waitState(a, Completed)
	h.waitState(b, Completed)
	files, _ := filepath.Glob(filepath.Join(dest, "movie*.mkv"))
	if len(files) != 2 {
		t.Fatalf("files: %v", files)
	}
	for _, f := range files {
		if got, _ := os.ReadFile(f); !bytes.Equal(got, data) {
			t.Fatalf("%s is corrupt", filepath.Base(f))
		}
	}
}
