package app

import (
	"github.com/tridroid/tridroid/internal/device"
	"github.com/tridroid/tridroid/internal/settings"
)

// DeviceService lists phones.
type DeviceService struct{ c *Core }

// NewDeviceService binds the service to a core.
func NewDeviceService(c *Core) *DeviceService { return &DeviceService{c: c} }

func (d *DeviceService) List() []device.Device { return d.c.cfg.Devices.Devices() }
func (d *DeviceService) Refresh(id string)     { d.c.cfg.Devices.Refresh(id) }

// SettingsService reads and writes preferences.
type SettingsService struct{ c *Core }

// NewSettingsService binds the service to a core.
func NewSettingsService(c *Core) *SettingsService { return &SettingsService{c: c} }

func (s *SettingsService) Get() settings.Settings        { return s.c.Settings() }
func (s *SettingsService) Set(v settings.Settings) error { return s.c.SetSettings(v) }
