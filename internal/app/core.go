// Package app wires devices, files and transfers into services bound to the UI.
package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/tridroid/tridroid/internal/device"
	"github.com/tridroid/tridroid/internal/phonefs"
	"github.com/tridroid/tridroid/internal/settings"
	"github.com/tridroid/tridroid/internal/thumbs"
	"github.com/tridroid/tridroid/internal/transfer"
)

// Emitter sends events to the UI.
type Emitter interface{ Emit(name string, data any) }

// Devices is the device manager as seen by services.
type Devices interface {
	Devices() []device.Device
	FS(id string) (*phonefs.FS, bool)
	Refresh(id string)
	ReportError(id string, err error)
}

// ErrNoDevice means the phone is not connected or not ready.
var ErrNoDevice = errors.New("the phone is not connected — plug it in, unlock it and choose “File transfer”")

// Config builds a Core.
type Config struct {
	DataDir    string
	Home       string
	Devices    Devices
	Emitter    Emitter
	Notify     func(title, body string) // optional
	OnSettings func(settings.Settings)  // optional, called after settings change
}

// Core is shared state behind all services.
type Core struct {
	cfg    Config
	Engine *transfer.Engine
	Thumbs *thumbs.Cache

	mu       sync.Mutex
	settings settings.Settings
	scans    map[string]context.CancelFunc
	results  map[string]ScanResult
	ready    map[string]bool
	index    map[string]map[phonefs.Category][]phonefs.Entry // scan key -> files by category
}

// NewCore loads settings and starts the transfer engine.
func NewCore(cfg Config) (*Core, error) {
	st, err := settings.Load(cfg.DataDir, cfg.Home)
	if err != nil {
		return nil, err
	}
	c := &Core{cfg: cfg, settings: st, Thumbs: thumbs.NewCache(1000), scans: map[string]context.CancelFunc{},
		results: map[string]ScanResult{}, ready: map[string]bool{}, index: map[string]map[phonefs.Category][]phonefs.Entry{}}
	lookup := func(id string) (transfer.Device, bool) {
		fs, ok := cfg.Devices.FS(id)
		if !ok {
			return nil, false
		}
		return fs, true
	}
	eng, err := transfer.NewEngine(transfer.Options{
		ChunkSize: int64(st.ChunkMiB) << 20, MaxActive: st.MaxActive, DataDir: cfg.DataDir,
	}, lookup, func(s []transfer.Snapshot) { c.emit(EventTransfersChanged, s) })
	if err != nil {
		return nil, err
	}
	c.Engine = eng
	eng.OnFinished(c.onFinished)
	return c, nil
}

// Close stops the engine and any scans.
func (c *Core) Close() {
	c.mu.Lock()
	for _, cancel := range c.scans {
		cancel()
	}
	c.mu.Unlock()
	_ = c.Engine.Close()
}

func (c *Core) emit(name string, data any) {
	if c.cfg.Emitter != nil {
		c.cfg.Emitter.Emit(name, data)
	}
}

// fs returns a ready device's filesystem.
func (c *Core) fs(dev string) (*phonefs.FS, error) {
	fs, ok := c.cfg.Devices.FS(dev)
	if !ok {
		return nil, ErrNoDevice
	}
	return fs, nil
}

// report forwards an operation error to the device manager and makes it readable.
func (c *Core) report(dev string, err error) error {
	if err == nil {
		return nil
	}
	c.cfg.Devices.ReportError(dev, err)
	return friendly(err)
}

func friendly(err error) error {
	switch {
	case errors.Is(err, phonefs.ErrLocked):
		return errors.New("the phone is locked — unlock it to continue")
	case errors.Is(err, phonefs.ErrExists):
		return fmt.Errorf("an item with that name already exists")
	case errors.Is(err, phonefs.ErrNotFound):
		return fmt.Errorf("that item no longer exists on the phone")
	}
	return err
}

// Settings returns the current settings.
func (c *Core) Settings() settings.Settings {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.settings
	s.Favorites = append([]settings.Favorite{}, s.Favorites...)
	return s
}

// SetSettings validates, saves and applies settings.
func (c *Core) SetSettings(s settings.Settings) error {
	s = s.Clamped()
	if s.DownloadDir == "" {
		s.DownloadDir = settings.Defaults(c.cfg.Home).DownloadDir
	}
	if err := settings.Save(c.cfg.DataDir, s); err != nil {
		return err
	}
	c.mu.Lock()
	c.settings = s
	c.mu.Unlock()
	c.Engine.Configure(int64(s.ChunkMiB)<<20, s.MaxActive)
	if c.cfg.OnSettings != nil {
		c.cfg.OnSettings(s)
	}
	return nil
}

// OnDevicesChanged is called by the device manager.
func (c *Core) OnDevicesChanged(ds []device.Device) {
	c.mu.Lock()
	now := map[string]bool{}
	for _, d := range ds {
		if d.State == device.StateReady {
			now[d.ID] = true
		}
	}
	var attached, detached []string
	for id := range now {
		if !c.ready[id] {
			attached = append(attached, id)
		}
	}
	for id := range c.ready {
		if !now[id] {
			detached = append(detached, id)
		}
	}
	c.ready = now
	c.mu.Unlock()
	for _, id := range detached {
		c.Engine.DeviceDetached(id)
	}
	for _, id := range attached {
		c.Engine.DeviceAttached(id)
	}
	c.emit(EventDevicesChanged, ds)
}

func (c *Core) onFinished(s transfer.Snapshot) {
	c.emit(EventHistoryChanged, s.ID)
	if s.Spec.Direction == transfer.Upload {
		c.emit(EventFilesChanged, FilesChanged{Dev: s.Spec.DeviceID, Storage: s.Spec.StorageID, Dir: s.Spec.DestDir})
	}
	if c.cfg.Notify == nil || !c.Settings().Notify {
		return
	}
	switch s.State {
	case transfer.Completed:
		verb := "Saved to your Mac"
		if s.Spec.Direction == transfer.Upload {
			verb = "Sent to your phone"
		}
		c.cfg.Notify("Transfer complete", fmt.Sprintf("%s — %s", s.Title, verb))
	case transfer.Failed:
		c.cfg.Notify("Transfer failed", fmt.Sprintf("%s — %s", s.Title, s.Reason))
	}
}

func scanKey(dev string, storage uint32) string { return fmt.Sprintf("%s|%d", dev, storage) }
