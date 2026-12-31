package mtptest

import (
	"context"
	"errors"
	"testing"

	"github.com/tridroid/tridroid/internal/mtp"
)

// roundTrip sends a command and collects the optional data container payload and the response.
func roundTrip(t *testing.T, d *Device, tx uint32, op mtp.OpCode, params ...uint32) ([]byte, uint16, []uint32) {
	t.Helper()
	ctx := context.Background()
	if err := d.Write(ctx, mtp.EncodeCommand(uint16(op), tx, params...)); err != nil {
		t.Fatal(err)
	}
	var data []byte
	buf := make([]byte, 1<<20)
	for {
		n, err := d.Read(ctx, buf)
		if err != nil {
			t.Fatal(err)
		}
		h, err := mtp.ParseHeader(buf[:n])
		if err != nil {
			t.Fatal(err)
		}
		switch h.Type {
		case mtp.ContainerData:
			data = append([]byte(nil), buf[mtp.HeaderSize:n]...)
			for len(data)+mtp.HeaderSize < int(h.Length) {
				m, err := d.Read(ctx, buf)
				if err != nil {
					t.Fatal(err)
				}
				data = append(data, buf[:m]...)
			}
		case mtp.ContainerResponse:
			_, p, _ := mtp.ParseResponse(buf[:n])
			return data, h.Code, p
		}
	}
}

func TestFake_GetDeviceInfo(t *testing.T) {
	d := New(Options{Model: "Pixel Fake", Storages: []StorageSpec{{ID: 0x10001, Description: "Internal", Capacity: 1 << 30}}})
	_, code, _ := roundTrip(t, d, 1, mtp.OpOpenSession, 1)
	if code != uint16(mtp.RespOK) {
		t.Fatalf("open: %x", code)
	}
	data, code, _ := roundTrip(t, d, 2, mtp.OpGetDeviceInfo)
	if code != uint16(mtp.RespOK) {
		t.Fatalf("code %x", code)
	}
	info, err := mtp.ParseDeviceInfo(data)
	if err != nil || info.Model != "Pixel Fake" {
		t.Fatalf("info %+v err %v", info, err)
	}
}

func TestFake_LockedHasNoStorages(t *testing.T) {
	d := New(Options{Locked: true, Storages: []StorageSpec{{ID: 0x10001}}})
	roundTrip(t, d, 1, mtp.OpOpenSession, 1)
	data, _, _ := roundTrip(t, d, 2, mtp.OpGetStorageIDs)
	if ids := mtp.NewDecoder(data).U32Array(); len(ids) != 0 {
		t.Fatalf("ids %v", ids)
	}
	d.SetLocked(false)
	data, _, _ = roundTrip(t, d, 3, mtp.OpGetStorageIDs)
	if ids := mtp.NewDecoder(data).U32Array(); len(ids) != 1 {
		t.Fatalf("ids %v", ids)
	}
}

func TestFake_UnpluggedErrors(t *testing.T) {
	d := New(Options{})
	d.Unplug()
	if err := d.Write(context.Background(), mtp.EncodeCommand(0x1002, 1, 1)); !errors.Is(err, ErrUnplugged) {
		t.Fatalf("err %v", err)
	}
	if _, err := d.Read(context.Background(), make([]byte, 512)); !errors.Is(err, ErrUnplugged) {
		t.Fatalf("err %v", err)
	}
}

func TestFake_AddAndReadFile(t *testing.T) {
	d := New(Options{Storages: []StorageSpec{{ID: 0x10001}}})
	h := d.AddFile(0x10001, "/DCIM/Camera/a.jpg", []byte("hello"))
	if h == 0 {
		t.Fatal("zero handle")
	}
	got, ok := d.ReadFile(0x10001, "/DCIM/Camera/a.jpg")
	if !ok || string(got) != "hello" {
		t.Fatalf("got %q ok %v", got, ok)
	}
	roundTrip(t, d, 1, mtp.OpOpenSession, 1)
	data, _, _ := roundTrip(t, d, 2, mtp.OpGetObjectHandles, 0x10001, 0, mtp.ParentRoot)
	if ids := mtp.NewDecoder(data).U32Array(); len(ids) != 1 {
		t.Fatalf("root children %v", ids)
	}
	if d.OpCount(uint16(mtp.OpGetObjectHandles)) != 1 {
		t.Fatal("op count")
	}
}
