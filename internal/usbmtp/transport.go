package usbmtp

import (
	"context"
	"sync"

	"github.com/google/gousb"
)

// transport implements mtp.Transport over libusb bulk endpoints. Each Read/Write is one bulk transfer;
// with 1 MiB transfers the gap between transfers is negligible next to the phone's MTP throughput.
type transport struct {
	cfg    *gousb.Config
	intf   *gousb.Interface
	in     *gousb.InEndpoint
	out    *gousb.OutEndpoint
	packet int
	once   sync.Once
}

func openTransport(dev *gousb.Device, mi mtpIntf) (*transport, error) {
	cfgNum := mi.cfg
	if active, err := dev.ActiveConfigNum(); err == nil {
		cfgNum = active
	}
	cfg, err := dev.Config(cfgNum)
	if err != nil {
		return nil, err
	}
	intf, err := cfg.Interface(mi.num, mi.alt)
	if err != nil {
		cfg.Close()
		return nil, err
	}
	in, err := intf.InEndpoint(mi.in)
	if err != nil {
		intf.Close()
		cfg.Close()
		return nil, err
	}
	out, err := intf.OutEndpoint(mi.out)
	if err != nil {
		intf.Close()
		cfg.Close()
		return nil, err
	}
	packet := mi.packet
	if packet <= 0 {
		packet = 512
	}
	return &transport{cfg: cfg, intf: intf, in: in, out: out, packet: packet}, nil
}

func (t *transport) Write(ctx context.Context, p []byte) error {
	_, err := t.out.WriteContext(ctx, p)
	return err
}

func (t *transport) Read(ctx context.Context, p []byte) (int, error) {
	return t.in.ReadContext(ctx, p)
}

func (t *transport) PacketSize() int { return t.packet }

func (t *transport) Close() error {
	t.once.Do(func() {
		t.intf.Close()
		t.cfg.Close()
	})
	return nil
}
