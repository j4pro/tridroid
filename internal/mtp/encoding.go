package mtp

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

// ErrShort is reported when a dataset ends before all fields were read.
var ErrShort = errors.New("mtp: dataset too short")

// Encoder appends little-endian PTP primitives to Buf.
type Encoder struct{ Buf []byte }

func (e *Encoder) U8(v uint8)   { e.Buf = append(e.Buf, v) }
func (e *Encoder) U16(v uint16) { e.Buf = binary.LittleEndian.AppendUint16(e.Buf, v) }
func (e *Encoder) U32(v uint32) { e.Buf = binary.LittleEndian.AppendUint32(e.Buf, v) }
func (e *Encoder) U64(v uint64) { e.Buf = binary.LittleEndian.AppendUint64(e.Buf, v) }

// String writes a PTP string: a count byte (UTF-16 units including the NUL), the units, and a NUL.
// The empty string is a single zero byte. Strings longer than 254 units are truncated.
func (e *Encoder) String(s string) {
	if s == "" {
		e.U8(0)
		return
	}
	units := utf16.Encode([]rune(s))
	if len(units) > 254 {
		units = units[:254]
	}
	e.U8(uint8(len(units) + 1))
	for _, u := range units {
		e.U16(u)
	}
	e.U16(0)
}

func (e *Encoder) U16Array(a []uint16) {
	e.U32(uint32(len(a)))
	for _, v := range a {
		e.U16(v)
	}
}

func (e *Encoder) U32Array(a []uint32) {
	e.U32(uint32(len(a)))
	for _, v := range a {
		e.U32(v)
	}
}

// Decoder reads little-endian PTP primitives. The first underflow sets Err (sticky); later reads return zero.
type Decoder struct {
	b   []byte
	off int
	Err error
}

func NewDecoder(b []byte) *Decoder { return &Decoder{b: b} }

// Remaining reports how many unread bytes are left.
func (d *Decoder) Remaining() int { return len(d.b) - d.off }

func (d *Decoder) take(n int) []byte {
	if d.Err != nil {
		return nil
	}
	if d.off+n > len(d.b) {
		d.Err = ErrShort
		return nil
	}
	p := d.b[d.off : d.off+n]
	d.off += n
	return p
}

func (d *Decoder) U8() uint8 {
	if p := d.take(1); p != nil {
		return p[0]
	}
	return 0
}

func (d *Decoder) U16() uint16 {
	if p := d.take(2); p != nil {
		return binary.LittleEndian.Uint16(p)
	}
	return 0
}

func (d *Decoder) U32() uint32 {
	if p := d.take(4); p != nil {
		return binary.LittleEndian.Uint32(p)
	}
	return 0
}

func (d *Decoder) U64() uint64 {
	if p := d.take(8); p != nil {
		return binary.LittleEndian.Uint64(p)
	}
	return 0
}

func (d *Decoder) String() string {
	n := int(d.U8())
	if n == 0 {
		return ""
	}
	units := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		units = append(units, d.U16())
	}
	if d.Err != nil {
		return ""
	}
	for len(units) > 0 && units[len(units)-1] == 0 {
		units = units[:len(units)-1]
	}
	return string(utf16.Decode(units))
}

func (d *Decoder) U16Array() []uint16 {
	n := d.U32()
	if d.Err != nil || int(n)*2 > d.Remaining() {
		if d.Err == nil {
			d.Err = ErrShort
		}
		return nil
	}
	a := make([]uint16, n)
	for i := range a {
		a[i] = d.U16()
	}
	return a
}

func (d *Decoder) U32Array() []uint32 {
	n := d.U32()
	if d.Err != nil || int(n)*4 > d.Remaining() {
		if d.Err == nil {
			d.Err = ErrShort
		}
		return nil
	}
	a := make([]uint32, n)
	for i := range a {
		a[i] = d.U32()
	}
	return a
}
