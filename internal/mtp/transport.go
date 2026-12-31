package mtp

import "context"

// Transport moves raw bulk bytes between host and device.
//
// Write sends p as one bulk-out transfer (it may span many USB packets). A zero-length Write sends a
// zero-length packet.
//
// Read performs one bulk-in transfer into p and returns how many bytes it received. A transfer ends
// when p is full or the device sends a short (or zero-length) packet, mirroring libusb semantics: a
// data phase that is an exact multiple of the packet size and exactly fills p is followed by a
// separate zero-length Read.
type Transport interface {
	Write(ctx context.Context, p []byte) error
	Read(ctx context.Context, p []byte) (int, error)
	// PacketSize is wMaxPacketSize of the bulk endpoints (512 for USB 2, 1024 for USB 3).
	PacketSize() int
	Close() error
}
