package mtp

import (
	"fmt"
	"strings"
	"time"
)

// DeviceInfo is the PTP DeviceInfo dataset.
type DeviceInfo struct {
	StandardVersion  uint16
	VendorExtID      uint32
	VendorExtVersion uint16
	VendorExtDesc    string
	FunctionalMode   uint16
	Operations       []uint16
	Events           []uint16
	DeviceProps      []uint16
	CaptureFormats   []uint16
	PlaybackFormats  []uint16
	Manufacturer     string
	Model            string
	DeviceVersion    string
	SerialNumber     string
}

func (d DeviceInfo) Encode() []byte {
	var e Encoder
	e.U16(d.StandardVersion)
	e.U32(d.VendorExtID)
	e.U16(d.VendorExtVersion)
	e.String(d.VendorExtDesc)
	e.U16(d.FunctionalMode)
	e.U16Array(d.Operations)
	e.U16Array(d.Events)
	e.U16Array(d.DeviceProps)
	e.U16Array(d.CaptureFormats)
	e.U16Array(d.PlaybackFormats)
	e.String(d.Manufacturer)
	e.String(d.Model)
	e.String(d.DeviceVersion)
	e.String(d.SerialNumber)
	return e.Buf
}

func ParseDeviceInfo(b []byte) (DeviceInfo, error) {
	d := NewDecoder(b)
	di := DeviceInfo{
		StandardVersion:  d.U16(),
		VendorExtID:      d.U32(),
		VendorExtVersion: d.U16(),
		VendorExtDesc:    d.String(),
		FunctionalMode:   d.U16(),
		Operations:       d.U16Array(),
		Events:           d.U16Array(),
		DeviceProps:      d.U16Array(),
		CaptureFormats:   d.U16Array(),
		PlaybackFormats:  d.U16Array(),
		Manufacturer:     d.String(),
		Model:            d.String(),
		DeviceVersion:    d.String(),
		SerialNumber:     d.String(),
	}
	return di, d.Err
}

// StorageInfo is the PTP StorageInfo dataset.
type StorageInfo struct {
	StorageType      uint16
	FilesystemType   uint16
	AccessCapability uint16
	MaxCapacity      uint64
	FreeSpace        uint64
	FreeObjects      uint32
	Description      string
	VolumeLabel      string
}

func (s StorageInfo) Encode() []byte {
	var e Encoder
	e.U16(s.StorageType)
	e.U16(s.FilesystemType)
	e.U16(s.AccessCapability)
	e.U64(s.MaxCapacity)
	e.U64(s.FreeSpace)
	e.U32(s.FreeObjects)
	e.String(s.Description)
	e.String(s.VolumeLabel)
	return e.Buf
}

func ParseStorageInfo(b []byte) (StorageInfo, error) {
	d := NewDecoder(b)
	s := StorageInfo{
		StorageType:      d.U16(),
		FilesystemType:   d.U16(),
		AccessCapability: d.U16(),
		MaxCapacity:      d.U64(),
		FreeSpace:        d.U64(),
		FreeObjects:      d.U32(),
		Description:      d.String(),
		VolumeLabel:      d.String(),
	}
	return s, d.Err
}

// ObjectInfo is the PTP ObjectInfo dataset (fields TriDroid does not use are written as zero).
type ObjectInfo struct {
	StorageID       uint32
	Format          FormatCode
	Protection      uint16
	CompressedSize  uint32
	ParentObject    uint32
	AssociationType uint16
	Filename        string
	Captured        time.Time
	Modified        time.Time
}

func (o ObjectInfo) Encode() []byte {
	var e Encoder
	e.U32(o.StorageID)
	e.U16(uint16(o.Format))
	e.U16(o.Protection)
	e.U32(o.CompressedSize)
	e.U16(0) // thumb format
	e.U32(0) // thumb size
	e.U32(0) // thumb width
	e.U32(0) // thumb height
	e.U32(0) // image width
	e.U32(0) // image height
	e.U32(0) // bit depth
	e.U32(o.ParentObject)
	e.U16(o.AssociationType)
	e.U32(0) // association desc
	e.U32(0) // sequence number
	e.String(o.Filename)
	e.String(FormatDate(o.Captured))
	e.String(FormatDate(o.Modified))
	e.String("") // keywords
	return e.Buf
}

func ParseObjectInfo(b []byte) (ObjectInfo, error) {
	d := NewDecoder(b)
	var o ObjectInfo
	o.StorageID = d.U32()
	o.Format = FormatCode(d.U16())
	o.Protection = d.U16()
	o.CompressedSize = d.U32()
	d.U16()
	d.U32()
	d.U32()
	d.U32()
	d.U32()
	d.U32()
	d.U32()
	o.ParentObject = d.U32()
	o.AssociationType = d.U16()
	d.U32()
	d.U32()
	o.Filename = d.String()
	o.Captured = ParseDate(d.String())
	o.Modified = ParseDate(d.String())
	if d.Err != nil {
		return o, fmt.Errorf("mtp: ObjectInfo: %w", d.Err)
	}
	return o, nil
}

// FormatDate renders t in its own location as YYYYMMDDThhmmss; the zero time renders as "".
func FormatDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("20060102T150405")
}

// ParseDate parses an MTP date. Fractions and zone suffixes are tolerated; the zone is ignored and the
// result is in time.Local, since Android reports phone-local times.
func ParseDate(s string) time.Time {
	if len(s) < 15 {
		return time.Time{}
	}
	t, err := time.ParseInLocation("20060102T150405", s[:15], time.Local)
	if err != nil {
		return time.Time{}
	}
	if strings.HasSuffix(s, "Z") {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC).Local()
	}
	return t
}

// PropListEntry is one element of an ObjectPropList dataset.
type PropListEntry struct {
	Handle   uint32
	Prop     PropCode
	DataType uint16
	Value    any
}

func EncodePropList(entries []PropListEntry) []byte {
	var e Encoder
	e.U32(uint32(len(entries)))
	for _, p := range entries {
		e.U32(p.Handle)
		e.U16(uint16(p.Prop))
		e.U16(p.DataType)
		encodeValue(&e, p.DataType, p.Value)
	}
	return e.Buf
}

func encodeValue(e *Encoder, dt uint16, v any) {
	switch dt {
	case TypeInt8, TypeUint8:
		e.U8(toU64[uint8](v))
	case TypeInt16, TypeUint16:
		e.U16(toU64[uint16](v))
	case TypeInt32, TypeUint32:
		e.U32(toU64[uint32](v))
	case TypeInt64, TypeUint64:
		e.U64(toU64[uint64](v))
	case TypeInt128, TypeUint128:
		e.U64(toU64[uint64](v))
		e.U64(0)
	case TypeString:
		s, _ := v.(string)
		e.String(s)
	}
}

func toU64[T uint8 | uint16 | uint32 | uint64](v any) T {
	switch x := v.(type) {
	case uint8:
		return T(x)
	case uint16:
		return T(x)
	case uint32:
		return T(x)
	case uint64:
		return T(x)
	case int:
		return T(x)
	}
	return 0
}

func ParsePropList(b []byte) ([]PropListEntry, error) {
	d := NewDecoder(b)
	n := d.U32()
	if d.Err != nil {
		return nil, d.Err
	}
	out := make([]PropListEntry, 0, min(int(n), 1<<16))
	for i := uint32(0); i < n; i++ {
		p := PropListEntry{Handle: d.U32(), Prop: PropCode(d.U16()), DataType: d.U16()}
		switch p.DataType {
		case TypeInt8, TypeUint8:
			p.Value = d.U8()
		case TypeInt16, TypeUint16:
			p.Value = d.U16()
		case TypeInt32, TypeUint32:
			p.Value = d.U32()
		case TypeInt64, TypeUint64:
			p.Value = d.U64()
		case TypeInt128, TypeUint128:
			p.Value = d.U64()
			d.U64()
		case TypeString:
			p.Value = d.String()
		default:
			return out, fmt.Errorf("mtp: unsupported property data type 0x%04x", p.DataType)
		}
		if d.Err != nil {
			return out, fmt.Errorf("mtp: ObjectPropList: %w", d.Err)
		}
		out = append(out, p)
	}
	return out, nil
}
