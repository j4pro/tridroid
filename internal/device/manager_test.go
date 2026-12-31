package device

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/mtp/mtptest"
	"github.com/tridroid/tridroid/internal/usbmtp"
)

type fakeEnum struct {
	mu     sync.Mutex
	cands  []usbmtp.Candidate
	phones map[string]*mtptest.Device
	busy   bool
	holder string
}

func (f *fakeEnum) Scan() ([]usbmtp.Candidate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]usbmtp.Candidate(nil), f.cands...), nil
}

func (f *fakeEnum) Open(c usbmtp.Candidate) (mtp.Transport, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy {
		return nil, &usbmtp.BusyError{Holder: f.holder, Err: errors.New("bad access")}
	}
	return f.phones[c.Key], nil
}

func (f *fakeEnum) plug(c usbmtp.Candidate, d *mtptest.Device) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cands = append(f.cands, c)
	if f.phones == nil {
		f.phones = map[string]*mtptest.Device{}
	}
	f.phones[c.Key] = d
}

func (f *fakeEnum) unplug(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.cands {
		if c.Key == key {
			f.cands = append(f.cands[:i], f.cands[i+1:]...)
			break
		}
	}
	if d := f.phones[key]; d != nil {
		d.Unplug()
	}
}

var ctx = context.Background()

func phone(opts mtptest.Options) *mtptest.Device {
	opts.Storages = []mtptest.StorageSpec{{ID: 0x10001, Description: "Internal shared storage", Capacity: 128 << 30}}
	opts.Model = "Pixel 9 Pro"
	opts.Serial = "SER123"
	return mtptest.New(opts)
}

func cand(key string, speed string) usbmtp.Candidate {
	return usbmtp.Candidate{Key: key, VID: 0x18D1, PID: 0x4EE1, Manufacturer: "Google", Product: "Pixel 9 Pro", Serial: "SER123", HasMTP: true, Speed: speed}
}

type recorder struct {
	mu    sync.Mutex
	calls [][]Device
}

func (r *recorder) on(ds []Device) { r.mu.Lock(); r.calls = append(r.calls, ds); r.mu.Unlock() }
func (r *recorder) n() int         { r.mu.Lock(); defer r.mu.Unlock(); return len(r.calls) }

func TestManager_DetectsReady(t *testing.T) {
	e := &fakeEnum{}
	e.plug(cand("1:5", "usb3"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if len(ds) != 1 || ds[0].State != StateReady || ds[0].ID != "SER123" || ds[0].Model != "Pixel 9 Pro" || len(ds[0].Storages) != 1 {
		t.Fatalf("devices %+v", ds)
	}
	if fs, ok := m.FS("SER123"); !ok || fs == nil {
		t.Fatal("FS not available")
	}
}

func TestManager_LockedPhoneReportsLocked(t *testing.T) {
	e := &fakeEnum{}
	p := phone(mtptest.Options{Locked: true})
	e.plug(cand("1:5", "usb3"), p)
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if len(ds) != 1 || ds[0].State != StateLocked || !strings.Contains(ds[0].Message, "Unlock") {
		t.Fatalf("devices %+v", ds)
	}
	if _, ok := m.FS("SER123"); ok {
		t.Fatal("FS must not be offered while locked")
	}
	p.SetLocked(false)
	m.Poll(ctx)
	if ds := m.Devices(); ds[0].State != StateReady || len(ds[0].Storages) != 1 {
		t.Fatalf("after unlock %+v", ds)
	}
}

func TestManager_ChargingOnly(t *testing.T) {
	e := &fakeEnum{}
	c := cand("1:6", "usb2")
	c.HasMTP = false
	e.plug(c, nil)
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if len(ds) != 1 || ds[0].State != StateChargingOnly || !strings.Contains(ds[0].Message, "File transfer") {
		t.Fatalf("devices %+v", ds)
	}
}

func TestManager_Busy(t *testing.T) {
	e := &fakeEnum{busy: true}
	e.plug(cand("1:5", "usb3"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	if ds := m.Devices(); len(ds) != 1 || ds[0].State != StateBusy {
		t.Fatalf("devices %+v", ds)
	}
	e.mu.Lock()
	e.busy = false
	e.mu.Unlock()
	m.retryAfter = 0
	m.Poll(ctx)
	if ds := m.Devices(); ds[0].State != StateReady {
		t.Fatalf("after release %+v", ds)
	}
}

func TestManager_RemovedOnUnplug(t *testing.T) {
	e := &fakeEnum{}
	e.plug(cand("1:5", "usb3"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	e.unplug("1:5")
	m.Poll(ctx)
	if ds := m.Devices(); len(ds) != 0 {
		t.Fatalf("devices %+v", ds)
	}
}

func TestManager_DisconnectedSessionIsDropped(t *testing.T) {
	e := &fakeEnum{}
	p := phone(mtptest.Options{})
	e.plug(cand("1:5", "usb3"), p)
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	fs, _ := m.FS("SER123")
	p.Unplug()
	if _, err := fs.List(ctx, 0x10001, "/"); !errors.Is(err, mtp.ErrDisconnected) {
		t.Fatalf("err %v", err)
	}
	m.ReportError("SER123", mtp.ErrDisconnected)
	if _, ok := m.FS("SER123"); ok {
		t.Fatal("broken session still offered")
	}
}

func TestManager_USB2Warning(t *testing.T) {
	e := &fakeEnum{}
	e.plug(cand("1:5", "usb2"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if ds[0].State != StateReady || !strings.Contains(ds[0].Message, "USB 2.0") || ds[0].Speed != "usb2" {
		t.Fatalf("devices %+v", ds)
	}
}

func TestManager_OnChangeOnlyOnDiff(t *testing.T) {
	e := &fakeEnum{}
	e.plug(cand("1:5", "usb3"), phone(mtptest.Options{}))
	r := &recorder{}
	m := NewManager(e, time.Second, r.on)
	m.Poll(ctx)
	m.Poll(ctx)
	m.Poll(ctx)
	if r.n() != 1 {
		t.Fatalf("onChange called %d times", r.n())
	}
	e.unplug("1:5")
	m.Poll(ctx)
	if r.n() != 2 {
		t.Fatalf("onChange called %d times after unplug", r.n())
	}
}

func TestManager_StartStop(t *testing.T) {
	e := &fakeEnum{}
	e.plug(cand("1:5", "usb3"), phone(mtptest.Options{}))
	r := &recorder{}
	m := NewManager(e, 10*time.Millisecond, r.on)
	m.Start(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for r.n() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	m.Stop()
	if r.n() == 0 {
		t.Fatal("no poll happened")
	}
}

// A phone whose own port is USB 2.0 (bcdUSB 0x0200) can't go faster with another cable or port, so
// don't tell the user to buy one.
func TestManager_NoCableTipWhenThePhoneItselfIsUSB2(t *testing.T) {
	e := &fakeEnum{}
	c := cand("1:5", "usb2")
	c.USBVersion = 0x0200
	e.plug(c, phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if ds[0].State != StateReady || ds[0].Message != "" {
		t.Fatalf("devices %+v", ds)
	}
}

func TestManager_BusyNamesTheAppHoldingThePhone(t *testing.T) {
	e := &fakeEnum{busy: true, holder: "OpenMTP Helper"}
	e.plug(cand("1:5", "usb2"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	ds := m.Devices()
	if ds[0].State != StateBusy || !strings.Contains(ds[0].Message, "“OpenMTP Helper” is using the phone") {
		t.Fatalf("devices %+v", ds)
	}
}

func TestManager_BusyBySystemDaemonSuggestsReplugging(t *testing.T) {
	e := &fakeEnum{busy: true, holder: "ptpcamerad"}
	e.plug(cand("1:5", "usb2"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.Poll(ctx)
	if msg := m.Devices()[0].Message; !strings.Contains(strings.ToLower(msg), "unplug") {
		t.Fatalf("message %q", msg)
	}
}

// "Try again" must retry right away instead of waiting out the busy back-off.
func TestManager_RefreshRetriesABusyPhoneImmediately(t *testing.T) {
	e := &fakeEnum{busy: true}
	e.plug(cand("1:5", "usb2"), phone(mtptest.Options{}))
	m := NewManager(e, time.Second, nil)
	m.retryAfter = time.Hour
	m.Poll(ctx)
	e.mu.Lock()
	e.busy = false
	e.mu.Unlock()
	m.Refresh(m.Devices()[0].ID)
	m.Poll(ctx)
	if ds := m.Devices(); ds[0].State != StateReady {
		t.Fatalf("after Try again %+v", ds)
	}
}
