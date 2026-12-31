package mtp

import (
	"bytes"
	"errors"
	"testing"
)

func TestEncoder_String(t *testing.T) {
	var e Encoder
	e.String("Hi")
	if want := []byte{3, 'H', 0, 'i', 0, 0, 0}; !bytes.Equal(e.Buf, want) {
		t.Fatalf("got %v want %v", e.Buf, want)
	}
	var empty Encoder
	empty.String("")
	if !bytes.Equal(empty.Buf, []byte{0}) {
		t.Fatalf("empty: got %v", empty.Buf)
	}
	var u Encoder
	name := "Ünïcødé 📷.jpg"
	u.String(name)
	u.U32(0xDEADBEEF)
	d := NewDecoder(u.Buf)
	if got := d.String(); got != name {
		t.Fatalf("round trip got %q", got)
	}
	if got := d.U32(); got != 0xDEADBEEF || d.Err != nil {
		t.Fatalf("trailing u32 %x err %v", got, d.Err)
	}
}

func TestEncoder_Integers(t *testing.T) {
	var e Encoder
	e.U8(1)
	e.U16(0x0203)
	e.U32(0x04050607)
	e.U64(0x08090A0B0C0D0E0F)
	e.U32Array([]uint32{7, 9})
	d := NewDecoder(e.Buf)
	if d.U8() != 1 || d.U16() != 0x0203 || d.U32() != 0x04050607 || d.U64() != 0x08090A0B0C0D0E0F {
		t.Fatal("integer round trip failed")
	}
	if a := d.U32Array(); len(a) != 2 || a[0] != 7 || a[1] != 9 {
		t.Fatalf("array %v", a)
	}
	if d.Err != nil {
		t.Fatal(d.Err)
	}
}

func TestDecoder_ShortSetsErr(t *testing.T) {
	d := NewDecoder([]byte{1})
	d.U32()
	if !errors.Is(d.Err, ErrShort) {
		t.Fatalf("err = %v", d.Err)
	}
}
