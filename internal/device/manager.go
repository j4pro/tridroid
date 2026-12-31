// Package device tracks phones plugged in over USB and their MTP sessions.
package device

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/phonefs"
	"github.com/tridroid/tridroid/internal/usbmtp"
)

// Enumerator finds candidates and opens transports (implemented by usbmtp.Enumerator).
type Enumerator interface {
	Scan() ([]usbmtp.Candidate, error)
	Open(usbmtp.Candidate) (mtp.Transport, error)
}

// State is a device's connection state.
type State string

const (
	StateConnecting   State = "connecting"
	StateReady        State = "ready"
	StateLocked       State = "locked"
	StateChargingOnly State = "charging-only"
	StateBusy         State = "busy"
	StateError        State = "error"
)

// User-facing messages.
const (
	MsgChargingOnly = "The phone is only charging. On the phone, tap the USB notification and choose “File transfer”."
	MsgBusy         = "Another app is using the phone. Quit Android File Transfer, Image Capture or OpenMTP."
	// A locked phone and one left on "Charging only" can look identical over MTP (no storage), so say both.
	MsgLocked     = "Unlock your phone and make sure USB is set to “File transfer”"
	MsgBusySystem = "macOS's camera service won't let go of the phone. Unplug it, plug it back in, then click Try again."
	MsgUSB2       = "Connected at USB 2.0 — a USB 3 cable or port can be up to 10× faster"
)

// Device is what the UI sees.
type Device struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Manufacturer string            `json:"manufacturer"`
	Model        string            `json:"model"`
	Speed        string            `json:"speed"`
	State        State             `json:"state"`
	Message      string            `json:"message"`
	Storages     []phonefs.Storage `json:"storages"`
}

type conn struct {
	cand        usbmtp.Candidate
	dev         Device
	sess        *mtp.Session
	fs          *phonefs.FS
	failedAt    time.Time
	lastRefresh time.Time
}

// Manager polls USB and keeps sessions open.
type Manager struct {
	e        Enumerator
	interval time.Duration
	onChange func([]Device)

	mu    sync.Mutex
	conns map[string]*conn // by candidate key
	last  []Device

	retryAfter   time.Duration // wait before reopening a busy/errored device
	refreshEvery time.Duration // storage free-space refresh

	cancel context.CancelFunc
	done   chan struct{}
}

// NewManager creates a manager. onChange may be nil.
func NewManager(e Enumerator, interval time.Duration, onChange func([]Device)) *Manager {
	if interval <= 0 {
		interval = time.Second
	}
	return &Manager{e: e, interval: interval, onChange: onChange, conns: map[string]*conn{},
		retryAfter: 2 * time.Second, refreshEvery: 15 * time.Second}
}

// Start polls in the background until Stop.
func (m *Manager) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.done = make(chan struct{})
	go func() {
		defer close(m.done)
		t := time.NewTicker(m.interval)
		defer t.Stop()
		for {
			m.Poll(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Stop ends polling and closes all sessions.
func (m *Manager) Stop() {
	if m.cancel != nil {
		m.cancel()
		<-m.done
	}
	m.mu.Lock()
	var open []*mtp.Session
	for k, c := range m.conns {
		if c.sess != nil {
			open = append(open, c.sess)
		}
		delete(m.conns, k)
	}
	m.mu.Unlock()
	for _, s := range open { // closing talks to the phone; never do it while holding m.mu
		_ = s.Close()
	}
}

// Poll runs one scan/update cycle.
func (m *Manager) Poll(ctx context.Context) {
	cands, _ := m.e.Scan()
	present := map[string]usbmtp.Candidate{}
	for _, c := range cands {
		present[c.Key] = c
	}

	m.mu.Lock()
	for k, c := range m.conns {
		if _, ok := present[k]; !ok {
			if c.sess != nil {
				_ = c.sess.Close()
			}
			delete(m.conns, k)
		}
	}
	var work []*conn
	for k, cand := range present {
		c := m.conns[k]
		if c == nil {
			c = &conn{cand: cand, dev: baseDevice(cand)}
			m.conns[k] = c
		}
		work = append(work, c)
	}
	m.mu.Unlock()

	for _, c := range work {
		m.update(ctx, c)
	}
	m.emitIfChanged()
}

func baseDevice(c usbmtp.Candidate) Device {
	id := c.Serial
	if id == "" {
		id = c.Key
	}
	name := c.Product
	if name == "" {
		name = "Android phone"
	}
	return Device{ID: id, Name: name, Manufacturer: c.Manufacturer, Model: c.Product, Speed: c.Speed, State: StateConnecting}
}

func (m *Manager) update(ctx context.Context, c *conn) {
	m.mu.Lock()
	cand, sess, dev := c.cand, c.sess, c.dev
	m.mu.Unlock()

	if !cand.HasMTP {
		dev.State, dev.Message, dev.Storages = StateChargingOnly, MsgChargingOnly, nil
		m.set(c, dev, nil, nil)
		return
	}
	if sess == nil {
		if !c.failedAt.IsZero() && time.Since(c.failedAt) < m.retryAfter {
			return
		}
		t, err := m.e.Open(cand)
		if err != nil {
			dev.State, dev.Storages = StateBusy, nil
			dev.Message = busyMessage(err)
			if !errors.Is(err, usbmtp.ErrBusy) {
				dev.State, dev.Message = StateError, "Couldn't connect: "+err.Error()
			}
			c.failedAt = time.Now()
			m.set(c, dev, nil, nil)
			return
		}
		s, err := mtp.OpenSession(ctx, t)
		if err != nil {
			_ = t.Close()
			dev.State, dev.Message, dev.Storages = StateError, "The phone didn't answer. Unlock it, set USB to “File transfer”, then click Try again.", nil
			c.failedAt = time.Now()
			m.set(c, dev, nil, nil)
			return
		}
		sess = s
		info := s.Info()
		if info.SerialNumber != "" {
			dev.ID = info.SerialNumber
		}
		if info.Model != "" {
			dev.Model, dev.Name = info.Model, info.Model
		}
		if info.Manufacturer != "" {
			dev.Manufacturer = info.Manufacturer
		}
		m.set(c, dev, s, phonefs.New(s))
	}
	if dev.State == StateReady && time.Since(c.lastRefresh) < m.refreshEvery {
		return
	}
	m.mu.Lock()
	fs := c.fs
	m.mu.Unlock()
	storages, err := fs.Storages(ctx)
	c.lastRefresh = time.Now()
	switch {
	case errors.Is(err, phonefs.ErrLocked):
		dev.State, dev.Message, dev.Storages = StateLocked, MsgLocked, nil
	case errors.Is(err, mtp.ErrDisconnected):
		m.drop(c)
		return
	case err != nil:
		dev.State, dev.Message = StateError, err.Error()
	default:
		dev.State, dev.Storages, dev.Message = StateReady, storages, ""
		// USB 3 devices report bcdUSB >= 0x0210 even on a USB 2 link; below that the phone's own port
		// is the limit and a different cable or Mac port won't help.
		phoneIsUSB2Only := cand.USBVersion != 0 && cand.USBVersion < 0x0210
		if (cand.Speed == "usb2" || cand.Speed == "usb1") && !phoneIsUSB2Only {
			dev.Message = MsgUSB2
		}
	}
	m.set(c, dev, sess, fs)
}

func (m *Manager) set(c *conn, d Device, s *mtp.Session, fs *phonefs.FS) {
	m.mu.Lock()
	c.dev, c.sess, c.fs = d, s, fs
	m.mu.Unlock()
}

func (m *Manager) drop(c *conn) {
	m.mu.Lock()
	sess := c.sess
	c.sess, c.fs = nil, nil
	c.dev.State, c.dev.Storages, c.dev.Message = StateConnecting, nil, ""
	m.mu.Unlock()
	if sess != nil {
		_ = sess.Close()
	}
}

// ReportError lets callers report a failed operation; a disconnected session is dropped so the next
// poll reopens it (or removes the device if it was unplugged).
func (m *Manager) ReportError(id string, err error) {
	if !errors.Is(err, mtp.ErrDisconnected) {
		return
	}
	m.mu.Lock()
	var target *conn
	for _, c := range m.conns {
		if c.dev.ID == id {
			target = c
		}
	}
	m.mu.Unlock()
	if target != nil {
		m.drop(target)
		m.emitIfChanged()
	}
}

// Refresh forces a storage refresh for a device on the next poll.
// busyMessage says who holds the phone when macOS tells us.
func busyMessage(err error) string {
	var be *usbmtp.BusyError
	if errors.As(err, &be) && be.Holder != "" {
		if usbmtp.IsSystemClaimer(be.Holder) {
			return MsgBusySystem
		}
		return fmt.Sprintf("“%s” is using the phone. Quit it, then click Try again.", be.Holder)
	}
	return MsgBusy
}

func (m *Manager) Refresh(id string) {
	m.mu.Lock()
	for _, c := range m.conns {
		if c.dev.ID == id {
			c.lastRefresh = time.Time{}
			c.failedAt = time.Time{} // "Try again": retry now, not after the back-off
			if c.fs != nil {
				c.fs.InvalidateAll()
			}
		}
	}
	m.mu.Unlock()
}

// Devices returns the current devices sorted by name.
func (m *Manager) Devices() []Device {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Device, 0, len(m.conns))
	for _, c := range m.conns {
		out = append(out, c.dev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// FS returns the filesystem of a ready device.
func (m *Manager) FS(id string) (*phonefs.FS, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.conns {
		if c.dev.ID == id && c.dev.State == StateReady && c.fs != nil {
			return c.fs, true
		}
	}
	return nil, false
}

func (m *Manager) emitIfChanged() {
	ds := m.Devices()
	m.mu.Lock()
	changed := !reflect.DeepEqual(ds, m.last)
	if changed {
		m.last = ds
	}
	m.mu.Unlock()
	if changed && m.onChange != nil {
		m.onChange(ds)
	}
}
