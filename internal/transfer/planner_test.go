package transfer

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
	"github.com/tridroid/tridroid/internal/phonefs"
)

const sid = 0x10001

var ctx = context.Background()

func newPhone(t *testing.T, opts mtptest.Options) (*phonefs.FS, *mtptest.Device) {
	t.Helper()
	if opts.Storages == nil {
		opts.Storages = []mtptest.StorageSpec{{ID: sid, Description: "Internal shared storage", Capacity: 64 << 30}}
	}
	d := mtptest.New(opts)
	s, err := mtp.OpenSession(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	return phonefs.New(s), d
}

func writeFile(t *testing.T, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func dsts(items []Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Dst)
	}
	return out
}

func TestPlanDownload_FolderRecursive(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/DCIM/Camera/a.jpg", []byte("aa"))
	d.AddFile(sid, "/DCIM/Camera/b.jpg", []byte("bbb"))
	d.AddDir(sid, "/DCIM/Empty")
	dest := t.TempDir()
	items, err := PlanDownload(ctx, fs, JobSpec{StorageID: sid, Direction: Download, Sources: []string{"/DCIM"}, DestDir: dest, Conflict: KeepBoth})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(dest, "DCIM"), filepath.Join(dest, "DCIM/Camera"), filepath.Join(dest, "DCIM/Camera/a.jpg"),
		filepath.Join(dest, "DCIM/Camera/b.jpg"), filepath.Join(dest, "DCIM/Empty"),
	}
	if !reflect.DeepEqual(dsts(items), want) {
		t.Fatalf("got %v\nwant %v", dsts(items), want)
	}
	if items[2].Size != 2 || items[2].Src != "/DCIM/Camera/a.jpg" || items[2].Handle == 0 || !items[0].IsDir {
		t.Fatalf("item %+v", items[2])
	}
}

func TestPlanDownload_KeepBoth(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a.txt", []byte("x"))
	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "a.txt"), []byte("old"))
	items, err := PlanDownload(ctx, fs, JobSpec{StorageID: sid, Sources: []string{"/a.txt"}, DestDir: dest, Conflict: KeepBoth})
	if err != nil || len(items) != 1 || items[0].Dst != filepath.Join(dest, "a (1).txt") {
		t.Fatalf("items %+v err %v", items, err)
	}
}

func TestPlanDownload_CaseInsensitiveCollision(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/photo.jpg", []byte("x"))
	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "Photo.JPG"), []byte("old"))
	items, err := PlanDownload(ctx, fs, JobSpec{StorageID: sid, Sources: []string{"/photo.jpg"}, DestDir: dest, Conflict: KeepBoth})
	if err != nil || items[0].Dst != filepath.Join(dest, "photo (1).jpg") {
		t.Fatalf("items %+v err %v", items, err)
	}
}

func TestPlanDownload_ReplaceAndSkip(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/a.txt", []byte("x"))
	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "a.txt"), []byte("old"))
	items, _ := PlanDownload(ctx, fs, JobSpec{StorageID: sid, Sources: []string{"/a.txt"}, DestDir: dest, Conflict: Replace})
	if items[0].Dst != filepath.Join(dest, "a.txt") || items[0].Skipped {
		t.Fatalf("replace %+v", items[0])
	}
	items, _ = PlanDownload(ctx, fs, JobSpec{StorageID: sid, Sources: []string{"/a.txt"}, DestDir: dest, Conflict: Skip})
	if !items[0].Skipped {
		t.Fatalf("skip %+v", items[0])
	}
}

func TestPlanDownload_DuplicateSourceNames(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/A/x.txt", []byte("1"))
	d.AddFile(sid, "/B/x.txt", []byte("2"))
	dest := t.TempDir()
	items, err := PlanDownload(ctx, fs, JobSpec{StorageID: sid, Sources: []string{"/A/x.txt", "/B/x.txt"}, DestDir: dest, Conflict: KeepBoth})
	if err != nil || items[0].Dst == items[1].Dst {
		t.Fatalf("items %v err %v", dsts(items), err)
	}
}

func TestPlanUpload_SkipAndKeepBoth(t *testing.T) {
	fs, d := newPhone(t, mtptest.Options{})
	d.AddFile(sid, "/Download/a.txt", []byte("x"))
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "A.TXT"), []byte("new"))
	writeFile(t, filepath.Join(src, "b.txt"), []byte("bb"))
	spec := JobSpec{StorageID: sid, Direction: Upload, Sources: []string{filepath.Join(src, "A.TXT"), filepath.Join(src, "b.txt")}, DestDir: "/Download", Conflict: Skip}
	items, err := PlanUpload(ctx, fs, spec)
	if err != nil || len(items) != 2 || !items[0].Skipped || items[1].Skipped || items[1].Dst != "/Download/b.txt" || items[1].Size != 2 {
		t.Fatalf("items %+v err %v", items, err)
	}
	spec.Conflict = KeepBoth
	items, _ = PlanUpload(ctx, fs, spec)
	if items[0].Dst != "/Download/A (1).TXT" {
		t.Fatalf("keepBoth %+v", items[0])
	}
}

func TestPlanUpload_EmptyFolderAndJunk(t *testing.T) {
	fs, _ := newPhone(t, mtptest.Options{})
	src := t.TempDir()
	root := filepath.Join(src, "Album")
	if err := os.MkdirAll(filepath.Join(root, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".DS_Store"), []byte("junk"))
	writeFile(t, filepath.Join(root, "p.jpg"), []byte("p"))
	items, err := PlanUpload(ctx, fs, JobSpec{StorageID: sid, Direction: Upload, Sources: []string{root}, DestDir: "/New", Conflict: KeepBoth})
	want := []string{"/New/Album", "/New/Album/Empty", "/New/Album/p.jpg"}
	if err != nil || !reflect.DeepEqual(dsts(items), want) || !items[1].IsDir {
		t.Fatalf("items %v err %v", dsts(items), err)
	}
}

func TestTitle(t *testing.T) {
	if got := Title([]string{"/a/b.jpg"}); got != "b.jpg" {
		t.Fatal(got)
	}
	if got := Title([]string{"/a/b.jpg", "/c", "/d"}); got != "b.jpg and 2 more" {
		t.Fatal(got)
	}
}
