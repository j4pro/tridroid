package usbmtp

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/gousb"

	"github.com/tridroid/tridroid/internal/mtp"
)

// Candidate is a USB device that is, or may be, an Android phone.
type Candidate struct {
	Key          string // "bus:addr", unique while plugged in
	VID, PID     uint16
	Serial       string
	Manufacturer string
	Product      string
	HasMTP       bool
	Speed        string // "usb3" "usb2" "usb1" "unknown"
	USBVersion   uint16 // bcdUSB from the device descriptor, e.g. 0x0200; 0 if unknown
}

type mtpIntf struct {
	cfg, num, alt int
	in, out       int // endpoint numbers
	packet        int
}

type tracked struct {
	c    Candidate
	dev  *gousb.Device
	intf mtpIntf
}

// Enumerator scans USB for phones and opens MTP transports.
type Enumerator struct {
	mu      sync.Mutex
	ctx     *gousb.Context
	tracked map[string]*tracked
	// Release controls whether Open kills macOS daemons that hold the device.
	Release bool
}

// NewEnumerator creates a libusb context.
func NewEnumerator() (*Enumerator, error) {
	return &Enumerator{ctx: gousb.NewContext(), tracked: map[string]*tracked{}, Release: true}, nil
}

// Close releases libusb.
func (e *Enumerator) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for k, t := range e.tracked {
		t.dev.Close()
		delete(e.tracked, k)
	}
	return e.ctx.Close()
}

func interesting(d *gousb.DeviceDesc) bool {
	if IsAndroidVendor(uint16(d.Vendor)) {
		return true
	}
	for _, cfg := range d.Configs {
		for _, in := range cfg.Interfaces {
			for _, alt := range in.AltSettings {
				if alt.Class == 6 && alt.SubClass == 1 && alt.Protocol == 1 {
					return true
				}
			}
		}
	}
	return false
}

// Scan returns current candidates. New devices are opened once to read their strings; devices that
// disappeared are closed.
func (e *Enumerator) Scan() ([]Candidate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	present := map[string]bool{}
	devs, err := e.ctx.OpenDevices(func(d *gousb.DeviceDesc) bool {
		if !interesting(d) {
			return false
		}
		key := fmt.Sprintf("%d:%d", d.Bus, d.Address)
		present[key] = true
		_, known := e.tracked[key]
		return !known
	})
	for _, dev := range devs {
		key := fmt.Sprintf("%d:%d", dev.Desc.Bus, dev.Desc.Address)
		e.tracked[key] = describe(key, dev)
	}
	for k, t := range e.tracked {
		if !present[k] {
			t.dev.Close()
			delete(e.tracked, k)
		}
	}
	out := make([]Candidate, 0, len(e.tracked))
	for _, t := range e.tracked {
		out = append(out, t.c)
	}
	if len(out) > 0 {
		err = nil // enumeration errors on unrelated devices don't matter once we found phones
	}
	return out, err
}

func describe(key string, dev *gousb.Device) *tracked {
	d := dev.Desc
	c := Candidate{Key: key, VID: uint16(d.Vendor), PID: uint16(d.Product), Speed: speedName(int(d.Speed)), USBVersion: uint16(d.Spec)}
	c.Manufacturer, _ = dev.Manufacturer()
	c.Product, _ = dev.Product()
	c.Serial, _ = dev.SerialNumber()
	t := &tracked{c: c, dev: dev}
	for cfgNum, cfg := range d.Configs {
		for _, in := range cfg.Interfaces {
			for _, alt := range in.AltSettings {
				name := ""
				if alt.Class == 255 {
					name, _ = dev.InterfaceDescription(cfgNum, alt.Number, alt.Alternate)
				}
				if !IsMTPInterface(uint8(alt.Class), uint8(alt.SubClass), uint8(alt.Protocol), name) {
					continue
				}
				mi := mtpIntf{cfg: cfgNum, num: alt.Number, alt: alt.Alternate, in: -1, out: -1}
				for _, ep := range alt.Endpoints {
					if ep.TransferType != gousb.TransferTypeBulk {
						continue
					}
					if ep.Direction == gousb.EndpointDirectionIn {
						mi.in, mi.packet = ep.Number, ep.MaxPacketSize
					} else {
						mi.out = ep.Number
					}
				}
				if mi.in >= 0 && mi.out >= 0 {
					t.c.HasMTP = true
					t.intf = mi
				}
			}
		}
	}
	return t
}

// ErrBusy means another process holds the phone's MTP interface.
var ErrBusy = errors.New("usbmtp: phone is in use by another app")

// BusyError is ErrBusy with the name of the process holding the phone, when macOS reports it.
type BusyError struct {
	Holder string
	Err    error
}

func (e *BusyError) Error() string {
	if e.Holder != "" {
		return fmt.Sprintf("usbmtp: phone is in use by %s: %v", e.Holder, e.Err)
	}
	return fmt.Sprintf("%v: %v", ErrBusy, e.Err)
}

func (e *BusyError) Is(target error) bool { return target == ErrBusy }

// isClaimConflict reports whether a claim failed because someone else holds the interface (as
// opposed to the phone vanishing or another USB error). gousb formats libusb errors with %v, so
// the libusb text is all there is to go on.
func isClaimConflict(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "bad access") || strings.Contains(msg, "resource busy")
}

// Open claims the MTP interface of c and returns a transport.
func (e *Enumerator) Open(c Candidate) (mtp.Transport, error) {
	e.mu.Lock()
	t := e.tracked[c.Key]
	e.mu.Unlock()
	if t == nil {
		return nil, errors.New("usbmtp: device is gone")
	}
	if !t.c.HasMTP {
		return nil, errors.New("usbmtp: device has no MTP interface")
	}
	// No auto-detach: on macOS detaching kernel drivers needs root, and MTP has no kernel driver anyway.
	// Daemons like ptpcamerad hold the interface from user space; ReleaseClaimers handles those.
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			if e.Release {
				_ = ReleaseClaimers()
			}
			time.Sleep(300 * time.Millisecond)
		}
		tr, err := openTransport(t.dev, t.intf)
		if err == nil {
			return tr, nil
		}
		lastErr = err
		if !isClaimConflict(err) {
			return nil, err // not someone else holding it: retrying after releasing daemons won't help
		}
	}
	return nil, &BusyError{Holder: ExclusiveOwner(t.c.Serial), Err: lastErr}
}
