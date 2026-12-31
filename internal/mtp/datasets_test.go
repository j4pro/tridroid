package mtp

import (
	"reflect"
	"testing"
	"time"
)

func TestDeviceInfo_RoundTrip(t *testing.T) {
	in := DeviceInfo{
		StandardVersion: 100, VendorExtID: 6, VendorExtVersion: 100,
		VendorExtDesc: "microsoft.com: 1.0; android.com: 1.0;", FunctionalMode: 0,
		Operations: []uint16{0x1001, 0x95C1}, Events: []uint16{0x4002}, DeviceProps: []uint16{0xD402},
		CaptureFormats: []uint16{}, PlaybackFormats: []uint16{0x3000, 0x3001},
		Manufacturer: "Google", Model: "Pixel 9", DeviceVersion: "1.0", SerialNumber: "ABC123",
	}
	out, err := ParseDeviceInfo(in.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("\n in=%+v\nout=%+v", in, out)
	}
}

func TestStorageInfo_RoundTrip(t *testing.T) {
	in := StorageInfo{StorageType: 3, FilesystemType: 2, AccessCapability: 0, MaxCapacity: 256e9,
		FreeSpace: 100e9, FreeObjects: 0xFFFFFFFF, Description: "Internal shared storage", VolumeLabel: ""}
	out, err := ParseStorageInfo(in.Encode())
	if err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestObjectInfo_RoundTrip(t *testing.T) {
	mod := time.Date(2026, 12, 31, 20, 15, 0, 0, time.Local) // MTP dates carry no zone; Android uses phone-local time
	in := ObjectInfo{StorageID: 0x10001, Format: FormatUndefined, CompressedSize: 1234,
		ParentObject: 5, Filename: "IMG_0001.jpg", Modified: mod}
	enc := in.Encode()
	out, err := ParseObjectInfo(enc)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Modified.Equal(mod) || out.Filename != in.Filename || out.CompressedSize != 1234 || out.ParentObject != 5 || out.StorageID != 0x10001 {
		t.Fatalf("out=%+v", out)
	}
	var e Encoder
	e.String("20261231T201500")
	if !containsBytes(enc, e.Buf) {
		t.Fatal("date not encoded as 20261231T201500")
	}
}

func TestPropList_RoundTrip(t *testing.T) {
	in := []PropListEntry{
		{Handle: 1, Prop: PropObjectFileName, DataType: TypeString, Value: "a.txt"},
		{Handle: 1, Prop: PropObjectSize, DataType: TypeUint64, Value: uint64(5 << 30)},
		{Handle: 2, Prop: PropStorageID, DataType: TypeUint32, Value: uint32(0x10001)},
		{Handle: 2, Prop: PropObjectFormat, DataType: TypeUint16, Value: uint16(0x3001)},
	}
	out, err := ParsePropList(EncodePropList(in))
	if err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func containsBytes(hay, needle []byte) bool {
	for i := 0; i+len(needle) <= len(hay); i++ {
		if string(hay[i:i+len(needle)]) == string(needle) {
			return true
		}
	}
	return false
}
