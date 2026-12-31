package mtp_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
)

const sid = 0x10001

func newFake(opts mtptest.Options) *mtptest.Device {
	if opts.Storages == nil {
		opts.Storages = []mtptest.StorageSpec{{ID: sid, Description: "Internal shared storage", Capacity: 64 << 30}}
	}
	return mtptest.New(opts)
}

func open(t *testing.T, d *mtptest.Device) *mtp.Session {
	t.Helper()
	s, err := mtp.OpenSession(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func pattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i/251)
	}
	return b
}

var ctx = context.Background()

func TestSession_OpenAndInfo(t *testing.T) {
	d := newFake(mtptest.Options{Model: "Pixel 9", SupportsEdit: true})
	s := open(t, d)
	if s.Info().Model != "Pixel 9" {
		t.Fatalf("model %q", s.Info().Model)
	}
	if !s.Supports(mtp.OpBeginEditObject) || s.Supports(mtp.OpGetObjectPropList) {
		t.Fatal("Supports mismatch")
	}
	ids, err := s.StorageIDs(ctx)
	if err != nil || len(ids) != 1 || ids[0] != sid {
		t.Fatalf("ids %v err %v", ids, err)
	}
	si, err := s.StorageInfo(ctx, sid)
	if err != nil || si.MaxCapacity != 64<<30 {
		t.Fatalf("si %+v err %v", si, err)
	}
}

func TestSession_OpenWhenAlreadyOpen(t *testing.T) {
	d := newFake(mtptest.Options{})
	open(t, d)
	s := open(t, d) // second host session (e.g. app restart without close)
	if _, err := s.StorageIDs(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSession_ListRoot(t *testing.T) {
	d := newFake(mtptest.Options{})
	d.AddDir(sid, "/DCIM")
	d.AddDir(sid, "/Download")
	d.AddFile(sid, "/notes.txt", []byte("x"))
	s := open(t, d)
	hs, err := s.ObjectHandles(ctx, sid, mtp.ParentRoot)
	if err != nil || len(hs) != 3 {
		t.Fatalf("hs %v err %v", hs, err)
	}
	names := map[string]bool{}
	for _, h := range hs {
		oi, err := s.ObjectInfo(ctx, h)
		if err != nil {
			t.Fatal(err)
		}
		names[oi.Filename] = oi.Format == mtp.FormatAssociation
	}
	if !names["DCIM"] || !names["Download"] || names["notes.txt"] {
		t.Fatalf("names %v", names)
	}
}

func TestSession_PropList(t *testing.T) {
	d := newFake(mtptest.Options{SupportsPropList: true})
	dir := d.AddDir(sid, "/Music")
	d.AddFile(sid, "/Music/a.mp3", pattern(10))
	d.AddFile(sid, "/Music/b.mp3", pattern(20))
	s := open(t, d)
	entries, err := s.PropList(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[uint32]uint64{}
	for _, e := range entries {
		if e.Prop == mtp.PropObjectSize {
			sizes[e.Handle] = e.Value.(uint64)
		}
	}
	if len(sizes) != 2 {
		t.Fatalf("sizes %v", sizes)
	}
}

func TestSession_ReadPartial(t *testing.T) {
	data := pattern(3<<20 + 17)
	d := newFake(mtptest.Options{})
	h := d.AddFile(sid, "/big.bin", data)
	s := open(t, d)
	var buf bytes.Buffer
	n, err := s.ReadPartial(ctx, h, 1<<20, 1<<20, &buf)
	if err != nil || n != 1<<20 {
		t.Fatalf("n %d err %v", n, err)
	}
	if !bytes.Equal(buf.Bytes(), data[1<<20:2<<20]) {
		t.Fatal("bytes differ")
	}
	buf.Reset()
	n, err = s.ReadPartial(ctx, h, 3<<20, 1<<20, &buf)
	if err != nil || n != 17 || !bytes.Equal(buf.Bytes(), data[3<<20:]) {
		t.Fatalf("tail n %d err %v", n, err)
	}
	buf.Reset()
	if n, err := s.ReadAll(ctx, h, &buf); err != nil || n != int64(len(data)) || !bytes.Equal(buf.Bytes(), data) {
		t.Fatalf("ReadAll n %d err %v", n, err)
	}
}

func TestSession_ExactPacketMultiple(t *testing.T) {
	for _, size := range []int{512 * 4, (1 << 20) - 12, 1 << 20, 0} {
		data := pattern(size)
		d := newFake(mtptest.Options{})
		h := d.AddFile(sid, "/f.bin", data)
		s := open(t, d)
		var buf bytes.Buffer
		if _, err := s.ReadAll(ctx, h, &buf); err != nil || !bytes.Equal(buf.Bytes(), data) {
			t.Fatalf("size %d: err %v len %d", size, err, buf.Len())
		}
		// the session must stay in sync for the next transaction
		if _, err := s.StorageIDs(ctx); err != nil {
			t.Fatalf("size %d: next op: %v", size, err)
		}
	}
}

func TestSession_SendObjectRoundTrip(t *testing.T) {
	d := newFake(mtptest.Options{})
	d.AddDir(sid, "/Download")
	s := open(t, d)
	hs, _ := s.ObjectHandles(ctx, sid, mtp.ParentRoot)
	data := pattern(2<<20 + 5)
	h, err := s.SendObjectInfo(ctx, sid, hs[0], mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: "x.bin"}, uint64(len(data)))
	if err != nil || h == 0 {
		t.Fatalf("h %d err %v", h, err)
	}
	if err := s.SendObject(ctx, bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	got, ok := d.ReadFile(sid, "/Download/x.bin")
	if !ok || !bytes.Equal(got, data) {
		t.Fatal("content differs")
	}
}

func TestSession_EditAppend(t *testing.T) {
	d := newFake(mtptest.Options{SupportsEdit: true})
	s := open(t, d)
	h, err := s.SendObjectInfo(ctx, sid, mtp.ParentRoot, mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: "e.bin"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendObject(ctx, bytes.NewReader(nil), 0); err != nil {
		t.Fatal(err)
	}
	a, b := pattern(1<<20), pattern(1000)
	if err := s.BeginEdit(ctx, h); err != nil {
		t.Fatal(err)
	}
	if err := s.SendPartial(ctx, h, 0, bytes.NewReader(a), uint32(len(a))); err != nil {
		t.Fatal(err)
	}
	if err := s.SendPartial(ctx, h, uint64(len(a)), bytes.NewReader(b), uint32(len(b))); err != nil {
		t.Fatal(err)
	}
	if err := s.Truncate(ctx, h, uint64(len(a)+len(b))); err != nil {
		t.Fatal(err)
	}
	if err := s.EndEdit(ctx, h); err != nil {
		t.Fatal(err)
	}
	got, _ := d.ReadFile(sid, "/e.bin")
	if !bytes.Equal(got, append(append([]byte{}, a...), b...)) {
		t.Fatal("content differs")
	}
	if sz, err := s.ObjectSize(ctx, h); err != nil || sz != uint64(len(a)+len(b)) {
		t.Fatalf("size %d err %v", sz, err)
	}
}

func TestSession_RenameMoveDeleteThumb(t *testing.T) {
	d := newFake(mtptest.Options{})
	dir := d.AddDir(sid, "/Pictures")
	h := d.AddFile(sid, "/a.jpg", pattern(10))
	s := open(t, d)
	if err := s.SetName(ctx, h, "b.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(ctx, h, sid, dir); err != nil {
		t.Fatal(err)
	}
	if !d.Exists(sid, "/Pictures/b.jpg") {
		t.Fatal("not moved/renamed")
	}
	if th, err := s.Thumb(ctx, h); err != nil || string(th) != "THUMB:b.jpg" {
		t.Fatalf("thumb %q err %v", th, err)
	}
	if err := s.Delete(ctx, h); err != nil || d.Exists(sid, "/Pictures/b.jpg") {
		t.Fatalf("delete err %v", err)
	}
}

func TestSession_ErrorCode(t *testing.T) {
	d := newFake(mtptest.Options{})
	h := d.AddFile(sid, "/a", nil)
	s := open(t, d)
	d.FailNext(uint16(mtp.OpGetObjectInfo), uint16(mtp.RespInvalidObjectHandle))
	_, err := s.ObjectInfo(ctx, h)
	var re *mtp.ResponseError
	if !errors.As(err, &re) || re.Code != mtp.RespInvalidObjectHandle || re.Op != mtp.OpGetObjectInfo {
		t.Fatalf("err %v", err)
	}
	if _, err := s.ObjectInfo(ctx, h); err != nil {
		t.Fatalf("session out of sync after error: %v", err)
	}
}

func TestSession_Unplug(t *testing.T) {
	d := newFake(mtptest.Options{})
	s := open(t, d)
	d.Unplug()
	if _, err := s.StorageIDs(ctx); !errors.Is(err, mtp.ErrDisconnected) {
		t.Fatalf("err %v", err)
	}
}

func TestSession_LargeObjectSizes(t *testing.T) {
	d := newFake(mtptest.Options{})
	h := d.AddFile(sid, "/movie.mkv", pattern(10))
	d.SetReportedSize(h, 5<<30)
	s := open(t, d)
	if sz, err := s.ObjectSize(ctx, h); err != nil || sz != 5<<30 {
		t.Fatalf("size %d err %v", sz, err)
	}
	if _, err := s.SendObjectInfo(ctx, sid, mtp.ParentRoot, mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: "huge.bin"}, 5<<30); err != nil {
		t.Fatal(err)
	}
	if got := d.LastSendInfoSize(); got != 0xFFFFFFFF {
		t.Fatalf("compressed size field %#x", got)
	}
}

func TestSession_ContextCanceledBeforeTransaction(t *testing.T) {
	d := newFake(mtptest.Options{})
	s := open(t, d)
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.StorageIDs(c); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	if _, err := s.StorageIDs(ctx); err != nil {
		t.Fatal(err)
	}
}
