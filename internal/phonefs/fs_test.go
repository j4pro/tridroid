package phonefs

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
)

const sid = 0x10001

var ctx = context.Background()

func setup(t *testing.T, opts mtptest.Options) (*FS, *mtptest.Device) {
	t.Helper()
	if opts.Storages == nil {
		opts.Storages = []mtptest.StorageSpec{{ID: sid, Description: "Internal shared storage", Capacity: 64 << 30}}
	}
	d := mtptest.New(opts)
	s, err := mtp.OpenSession(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	return New(s), d
}

func populate(d *mtptest.Device) {
	d.AddFile(sid, "/DCIM/Camera/IMG_1.jpg", []byte("1"))
	d.AddFile(sid, "/DCIM/Camera/IMG_2.jpg", []byte("22"))
	d.AddDir(sid, "/DCIM/Camera/Sub")
	d.AddFile(sid, "/Download/b.pdf", []byte("pdf"))
	d.AddFile(sid, "/Download/a.zip", []byte("zip!"))
	d.AddDir(sid, "/Download/Zeta")
	d.AddDir(sid, "/Download/alpha")
}

func names(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Name)
	}
	return out
}

func TestList_PropListAndFallbackAgree(t *testing.T) {
	a, da := setup(t, mtptest.Options{SupportsPropList: true})
	b, db := setup(t, mtptest.Options{})
	populate(da)
	populate(db)
	for i := 0; i < 200; i++ {
		da.AddFile(sid, fmt.Sprintf("/Big/f%03d.txt", i), []byte("x"))
		db.AddFile(sid, fmt.Sprintf("/Big/f%03d.txt", i), []byte("x"))
	}
	for _, dir := range []string{"/", "/DCIM/Camera", "/Download", "/Big"} {
		ea, err := a.List(ctx, sid, dir)
		if err != nil {
			t.Fatal(err)
		}
		eb, err := b.List(ctx, sid, dir)
		if err != nil {
			t.Fatal(err)
		}
		for i := range ea {
			ea[i].Handle, eb[i].Handle, ea[i].Parent, eb[i].Parent = 0, 0, 0, 0
		}
		if !reflect.DeepEqual(ea, eb) {
			t.Fatalf("%s differs:\n%+v\n%+v", dir, ea, eb)
		}
	}
	before := da.OpCount(uint16(mtp.OpGetObjectPropList))
	a.Invalidate(sid, "/Big")
	if _, err := a.List(ctx, sid, "/Big"); err != nil {
		t.Fatal(err)
	}
	if n := da.OpCount(uint16(mtp.OpGetObjectPropList)) - before; n != 1 {
		t.Fatalf("listing 200 files took %d PropList ops", n)
	}
	if da.OpCount(uint16(mtp.OpGetObjectInfo)) > 10 {
		t.Fatalf("proplist path should not use GetObjectInfo per file (%d calls)", da.OpCount(uint16(mtp.OpGetObjectInfo)))
	}
}

func TestList_SortedDirsFirst(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	es, err := f.List(ctx, sid, "/Download")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := names(es), []string{"alpha", "Zeta", "a.zip", "b.pdf"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if es[2].Path != "/Download/a.zip" || es[2].Size != 4 || es[2].Category != CatArchive || es[0].Category != CatFolder {
		t.Fatalf("entry %+v", es[2])
	}
}

func TestStat(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	e, err := f.Stat(ctx, sid, "/DCIM/Camera/IMG_2.jpg")
	if err != nil || e.Size != 2 || e.IsDir {
		t.Fatalf("e %+v err %v", e, err)
	}
	if _, err := f.Stat(ctx, sid, "/DCIM/nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err %v", err)
	}
	if e, err := f.Stat(ctx, sid, "/dcim/camera"); err != nil || e.Path != "/DCIM/Camera" {
		t.Fatalf("case-insensitive stat: %+v %v", e, err)
	}
	if root, err := f.Stat(ctx, sid, "/"); err != nil || !root.IsDir {
		t.Fatalf("root %+v %v", root, err)
	}
}

func TestMkdirAll_Nested(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	f.List(ctx, sid, "/Download") // warm cache: mkdir must invalidate it
	e, err := f.MkdirAll(ctx, sid, "/Download/x/y/z")
	if err != nil || !e.IsDir || e.Path != "/Download/x/y/z" {
		t.Fatalf("e %+v err %v", e, err)
	}
	if !d.Exists(sid, "/Download/x/y/z") {
		t.Fatal("not created")
	}
	es, _ := f.List(ctx, sid, "/Download")
	if len(es) != 5 {
		t.Fatalf("stale cache: %v", names(es))
	}
	if _, err := f.MkdirAll(ctx, sid, "/Download/x/y"); err != nil {
		t.Fatalf("existing dir: %v", err)
	}
	if _, err := f.MkdirAll(ctx, sid, "/Download/a.zip/q"); !errors.Is(err, ErrExists) {
		t.Fatalf("file in the way: %v", err)
	}
}

func TestRename(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	if _, err := f.Rename(ctx, sid, "/Download/a.zip", "b.pdf"); !errors.Is(err, ErrExists) {
		t.Fatalf("conflict err %v", err)
	}
	e, err := f.Rename(ctx, sid, "/Download/a.zip", "c.zip")
	if err != nil || e.Path != "/Download/c.zip" || !d.Exists(sid, "/Download/c.zip") {
		t.Fatalf("e %+v err %v", e, err)
	}
	if _, err := f.Rename(ctx, sid, "/Download/c.zip", "C.zip"); err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
	if _, err := f.Rename(ctx, sid, "/Download/C.zip", "bad/name"); err == nil {
		t.Fatal("slash in name accepted")
	}
}

func TestDelete_Recursive(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	if err := f.Delete(ctx, sid, "/DCIM"); err != nil {
		t.Fatal(err)
	}
	if d.Exists(sid, "/DCIM") || d.Exists(sid, "/DCIM/Camera/IMG_1.jpg") {
		t.Fatal("still exists")
	}
	es, _ := f.List(ctx, sid, "/")
	if !reflect.DeepEqual(names(es), []string{"Download"}) {
		t.Fatalf("root %v", names(es))
	}
}

func TestMove(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	f.List(ctx, sid, "/DCIM/Camera/Sub")
	e, err := f.Move(ctx, sid, "/Download/b.pdf", "/DCIM/Camera/Sub")
	if err != nil || e.Path != "/DCIM/Camera/Sub/b.pdf" || !d.Exists(sid, "/DCIM/Camera/Sub/b.pdf") {
		t.Fatalf("e %+v err %v", e, err)
	}
	if es, _ := f.List(ctx, sid, "/DCIM/Camera/Sub"); len(es) != 1 {
		t.Fatal("destination cache stale")
	}
	if _, err := f.Move(ctx, sid, "/DCIM", "/DCIM/Camera"); err == nil {
		t.Fatal("moving a folder into itself must fail")
	}
}

func TestWalk(t *testing.T) {
	f, d := setup(t, mtptest.Options{})
	populate(d)
	var got []string
	err := f.Walk(ctx, sid, "/DCIM", func(e Entry) error { got = append(got, e.Path); return nil })
	want := []string{"/DCIM", "/DCIM/Camera", "/DCIM/Camera/Sub", "/DCIM/Camera/IMG_1.jpg", "/DCIM/Camera/IMG_2.jpg"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v err %v", got, err)
	}
}

func TestStorages(t *testing.T) {
	f, d := setup(t, mtptest.Options{Storages: []mtptest.StorageSpec{
		{ID: sid, Description: "Internal shared storage", Capacity: 64 << 30},
		{ID: 0x20001, Description: "SD card", Capacity: 32 << 30},
	}})
	d.AddFile(sid, "/a", make([]byte, 1000))
	ss, err := f.Storages(ctx)
	if err != nil || len(ss) != 2 || ss[0].Name != "Internal shared storage" || ss[0].Free != 64<<30-1000 {
		t.Fatalf("ss %+v err %v", ss, err)
	}
}

func TestStorages_LockedReturnsErrLocked(t *testing.T) {
	f, _ := setup(t, mtptest.Options{Locked: true})
	if _, err := f.Storages(ctx); !errors.Is(err, ErrLocked) {
		t.Fatalf("err %v", err)
	}
}

// Some phones echo the folder itself in a depth-1 prop list; it must not appear as its own child,
// or a walk descends into the same folder forever.
func TestList_IgnoresFolderEchoedInItsOwnPropList(t *testing.T) {
	f, d := setup(t, mtptest.Options{SupportsPropList: true, PropListIncludesSelf: true})
	d.AddFile(sid, "/Documents/a.pdf", []byte("pdf"))
	d.AddDir(sid, "/Documents/Inner")
	es, err := f.List(ctx, sid, "/Documents")
	if err != nil {
		t.Fatal(err)
	}
	if got := names(es); !reflect.DeepEqual(got, []string{"Inner", "a.pdf"}) {
		t.Fatalf("got %v", got)
	}
	wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	files := 0
	if err := f.Walk(wctx, sid, "/", func(e Entry) error {
		if !e.IsDir {
			files++
		}
		return nil
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}
	if files != 1 {
		t.Fatalf("walk counted %d files, want 1", files)
	}
}

// Some phones (seen on an OPPO CPH2701, in folders of photos) refuse the all-properties prop list.
// Listing must still be one round trip per property, not one per file.
func TestList_FallsBackToPerPropertyPropLists(t *testing.T) {
	f, d := setup(t, mtptest.Options{SupportsPropList: true, PropListAllUnsupported: true})
	for i := 0; i < 40; i++ {
		d.AddFile(sid, fmt.Sprintf("/DCIM/Camera/IMG_%02d.jpg", i), []byte("jpg"))
	}
	if _, err := f.Stat(ctx, sid, "/DCIM/Camera"); err != nil { // resolving the path lists the root by handles
		t.Fatal(err)
	}
	before := d.OpCount(uint16(mtp.OpGetObjectInfo))
	es, err := f.List(ctx, sid, "/DCIM/Camera")
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 40 || es[0].Name != "IMG_00.jpg" || es[0].Size != 3 || es[0].Category != CatImage {
		t.Fatalf("got %d entries, first %+v", len(es), es[0])
	}
	if n := d.OpCount(uint16(mtp.OpGetObjectInfo)) - before; n > 0 {
		t.Fatalf("listing used %d per-file GetObjectInfo calls", n)
	}
}
