package mtp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// bufSize is the size of one bulk transfer. Large transfers keep the USB pipe busy.
const bufSize = 1 << 20

// Session is an open MTP session. All methods are safe for concurrent use; each call is one
// transaction and transactions are serialized.
type Session struct {
	mu     sync.Mutex
	t      Transport
	tx     uint32
	info   DeviceInfo
	ops    map[OpCode]bool
	buf    []byte
	broken bool

	ioTimeout time.Duration // per USB read/write; a phone silent for this long is treated as gone
}

// DefaultIOTimeout bounds every USB read and write. Phones answer within seconds even for big
// deletes; anything longer means the MTP service is wedged.
const DefaultIOTimeout = 2 * time.Minute

// SetIOTimeout changes the per-read/write timeout.
func (s *Session) SetIOTimeout(d time.Duration) {
	s.mu.Lock()
	s.ioTimeout = d
	s.mu.Unlock()
}

func (s *Session) write(ctx context.Context, p []byte) error {
	ctx, cancel := context.WithTimeout(ctx, s.ioTimeout)
	defer cancel()
	return s.t.Write(ctx, p)
}

func (s *Session) read(ctx context.Context, p []byte) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, s.ioTimeout)
	defer cancel()
	return s.t.Read(ctx, p)
}

// OpenSession reads the device info and opens session 1.
func OpenSession(ctx context.Context, t Transport) (*Session, error) {
	s := &Session{t: t, buf: make([]byte, bufSize), ops: map[OpCode]bool{}, ioTimeout: DefaultIOTimeout}
	var di bytes.Buffer
	if _, err := s.transact(ctx, OpGetDeviceInfo, nil, nil, 0, &di); err != nil {
		return nil, err
	}
	info, err := ParseDeviceInfo(di.Bytes())
	if err != nil {
		return nil, err
	}
	s.info = info
	for _, op := range info.Operations {
		s.ops[OpCode(op)] = true
	}
	_, err = s.transact(ctx, OpOpenSession, []uint32{1}, nil, 0, nil)
	if IsCode(err, RespSessionAlreadyOpen) {
		_, _ = s.transact(ctx, OpCloseSession, nil, nil, 0, nil)
		_, err = s.transact(ctx, OpOpenSession, []uint32{1}, nil, 0, nil)
	}
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Info returns the device info read at open time.
func (s *Session) Info() DeviceInfo { return s.info }

// Supports reports whether the device advertises op.
func (s *Session) Supports(op OpCode) bool { return s.ops[op] }

// Close closes the MTP session and the transport.
func (s *Session) Close() error {
	s.SetIOTimeout(3 * time.Second) // don't let a dead phone hold up disconnect or quit
	_, _ = s.transact(context.Background(), OpCloseSession, nil, nil, 0, nil)
	return s.t.Close()
}

// transact runs one transaction: command, optional data phase (out or in), response.
func (s *Session) transact(ctx context.Context, op OpCode, params []uint32, out io.Reader, outLen int64, in io.Writer) ([]uint32, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.broken {
		return nil, ErrDisconnected
	}
	tx := s.tx
	if op != OpGetDeviceInfo && op != OpOpenSession {
		s.tx++
		tx = s.tx
	} else if op == OpOpenSession {
		tx, s.tx = 0, 0
	}
	// A started transaction is always driven to completion (we never cancel mid-way) so the
	// device and host stay in sync; only transport failures abort it.
	bg := context.WithoutCancel(ctx)
	if err := s.write(bg, EncodeCommand(uint16(op), tx, params...)); err != nil {
		return nil, s.fail(err)
	}
	var dataErr error
	if out != nil {
		var err error
		dataErr, err = s.sendData(bg, op, tx, out, outLen)
		if err != nil {
			return nil, s.fail(err)
		}
	}
	for {
		n, err := s.read(bg, s.buf)
		if err != nil {
			return nil, s.fail(err)
		}
		if n == 0 {
			continue // stray zero-length packet
		}
		h, err := ParseHeader(s.buf[:n])
		if err != nil {
			s.broken = true
			return nil, fmt.Errorf("%w: %v", ErrDisconnected, err)
		}
		if h.TxID != tx {
			continue // leftover from an earlier, abandoned transaction
		}
		switch h.Type {
		case ContainerData:
			werr, err := s.recvData(bg, h, n, in)
			if err != nil {
				return nil, s.fail(err)
			}
			if dataErr == nil {
				dataErr = werr
			}
		case ContainerResponse:
			_, rp, _ := ParseResponse(s.buf[:n])
			if RespCode(h.Code) != RespOK {
				return rp, &ResponseError{Op: op, Code: RespCode(h.Code)}
			}
			return rp, dataErr
		default:
			// events on the bulk pipe are ignored
		}
	}
}

func (s *Session) fail(err error) error {
	s.broken = true
	return fmt.Errorf("%w: %v", ErrDisconnected, err)
}

// sendData writes the data container. It returns a non-transport error (short source) separately so the
// transaction can still complete; the missing bytes are zero-filled.
func (s *Session) sendData(ctx context.Context, op OpCode, tx uint32, r io.Reader, n int64) (dataErr, linkErr error) {
	copy(s.buf, EncodeDataHeader(uint16(op), tx, n))
	fill := func(p []byte) {
		if dataErr != nil {
			clear(p)
			return
		}
		m, err := io.ReadFull(r, p)
		if err != nil {
			dataErr = fmt.Errorf("mtp: data source ended early: %w", err)
			clear(p[m:])
		}
	}
	first := int64(len(s.buf) - HeaderSize)
	if n < first {
		first = n
	}
	fill(s.buf[HeaderSize : HeaderSize+first])
	if err := s.write(ctx, s.buf[:HeaderSize+first]); err != nil {
		return dataErr, err
	}
	total := HeaderSize + first
	for rem := n - first; rem > 0; {
		c := int64(len(s.buf))
		if rem < c {
			c = rem
		}
		fill(s.buf[:c])
		if err := s.write(ctx, s.buf[:c]); err != nil {
			return dataErr, err
		}
		rem -= c
		total += c
	}
	if total%int64(s.t.PacketSize()) == 0 {
		if err := s.write(ctx, nil); err != nil {
			return dataErr, err
		}
	}
	return dataErr, nil
}

// recvData consumes a data phase whose first transfer (n bytes, header included) is in s.buf.
// A failing writer does not stop the read; its error is returned as werr.
func (s *Session) recvData(ctx context.Context, h Header, n int, w io.Writer) (werr, linkErr error) {
	emit := func(p []byte) {
		if w != nil && werr == nil && len(p) > 0 {
			_, werr = w.Write(p)
		}
	}
	emit(s.buf[HeaderSize:n])
	last := n
	if h.Length == 0xFFFFFFFF {
		// Unknown length: the phase ends with a short transfer.
		for last == len(s.buf) {
			m, err := s.read(ctx, s.buf)
			if err != nil {
				return werr, err
			}
			emit(s.buf[:m])
			last = m
		}
		return werr, nil
	}
	total := int64(h.Length)
	got := int64(n)
	for got < total {
		m, err := s.read(ctx, s.buf)
		if err != nil {
			return werr, err
		}
		if m == 0 {
			return werr, errors.New("mtp: data phase ended early")
		}
		emit(s.buf[:m])
		got += int64(m)
		last = m
	}
	if last == len(s.buf) && total%int64(s.t.PacketSize()) == 0 {
		if _, err := s.read(ctx, s.buf); err != nil { // zero-length packet
			return werr, err
		}
	}
	return werr, nil
}

func (s *Session) dataIn(ctx context.Context, op OpCode, params ...uint32) ([]byte, error) {
	var b bytes.Buffer
	_, err := s.transact(ctx, op, params, nil, 0, &b)
	return b.Bytes(), err
}

// StorageIDs lists storages. A locked Android phone returns none.
func (s *Session) StorageIDs(ctx context.Context) ([]uint32, error) {
	b, err := s.dataIn(ctx, OpGetStorageIDs)
	if err != nil {
		return nil, err
	}
	d := NewDecoder(b)
	ids := d.U32Array()
	return ids, d.Err
}

func (s *Session) StorageInfo(ctx context.Context, id uint32) (StorageInfo, error) {
	b, err := s.dataIn(ctx, OpGetStorageInfo, id)
	if err != nil {
		return StorageInfo{}, err
	}
	return ParseStorageInfo(b)
}

// ObjectHandles lists the children of parent (ParentRoot for the storage root).
func (s *Session) ObjectHandles(ctx context.Context, storage, parent uint32) ([]uint32, error) {
	b, err := s.dataIn(ctx, OpGetObjectHandles, storage, 0, parent)
	if err != nil {
		return nil, err
	}
	d := NewDecoder(b)
	hs := d.U32Array()
	return hs, d.Err
}

func (s *Session) ObjectInfo(ctx context.Context, h uint32) (ObjectInfo, error) {
	b, err := s.dataIn(ctx, OpGetObjectInfo, h)
	if err != nil {
		return ObjectInfo{}, err
	}
	return ParseObjectInfo(b)
}

// ObjectSize returns the 64-bit size, falling back to ObjectInfo when the property is unavailable.
func (s *Session) ObjectSize(ctx context.Context, h uint32) (uint64, error) {
	b, err := s.dataIn(ctx, OpGetObjectPropValue, h, uint32(PropObjectSize))
	if err == nil {
		d := NewDecoder(b)
		v := d.U64()
		if d.Err == nil {
			return v, nil
		}
	}
	var re *ResponseError
	if err != nil && !errors.As(err, &re) {
		return 0, err
	}
	oi, err := s.ObjectInfo(ctx, h)
	if err != nil {
		return 0, err
	}
	return uint64(oi.CompressedSize), nil
}

// PropList returns all properties of parent's direct children in one round-trip.
func (s *Session) PropList(ctx context.Context, parent uint32) ([]PropListEntry, error) {
	b, err := s.dataIn(ctx, OpGetObjectPropList, parent, 0, AllProps, 0, 1)
	if err != nil {
		return nil, err
	}
	return ParsePropList(b)
}

// PropListOf lists one property of every child of parent (depth 1).
func (s *Session) PropListOf(ctx context.Context, parent uint32, prop PropCode) ([]PropListEntry, error) {
	b, err := s.dataIn(ctx, OpGetObjectPropList, parent, 0, uint32(prop), 0, 1)
	if err != nil {
		return nil, err
	}
	return ParsePropList(b)
}

// ReadPartial streams up to n bytes of object h starting at off into w.
func (s *Session) ReadPartial(ctx context.Context, h uint32, off uint64, n uint32, w io.Writer) (int64, error) {
	cw := &countWriter{w: w}
	_, err := s.transact(ctx, OpGetPartialObject64, []uint32{h, uint32(off), uint32(off >> 32), n}, nil, 0, cw)
	return cw.n, err
}

// ReadAll streams the whole object into w.
func (s *Session) ReadAll(ctx context.Context, h uint32, w io.Writer) (int64, error) {
	cw := &countWriter{w: w}
	_, err := s.transact(ctx, OpGetObject, []uint32{h}, nil, 0, cw)
	return cw.n, err
}

func (s *Session) Thumb(ctx context.Context, h uint32) ([]byte, error) {
	return s.dataIn(ctx, OpGetThumb, h)
}

// CompressedSizeField is the ObjectInfo size field for a size: sizes ≥ 4 GiB are 0xFFFFFFFF.
func CompressedSizeField(size uint64) uint32 {
	if size >= 0xFFFFFFFF {
		return 0xFFFFFFFF
	}
	return uint32(size)
}

// SendObjectInfo announces a new object of the given size under parent and returns its handle.
func (s *Session) SendObjectInfo(ctx context.Context, storage, parent uint32, info ObjectInfo, size uint64) (uint32, error) {
	info.StorageID = storage
	info.ParentObject = parent
	info.CompressedSize = CompressedSizeField(size)
	b := info.Encode()
	rp, err := s.transact(ctx, OpSendObjectInfo, []uint32{storage, parent}, bytes.NewReader(b), int64(len(b)), nil)
	if err != nil {
		return 0, err
	}
	if len(rp) < 3 {
		return 0, errors.New("mtp: SendObjectInfo returned no handle")
	}
	return rp[2], nil
}

// SendObject sends the content of the object announced by the last SendObjectInfo.
func (s *Session) SendObject(ctx context.Context, r io.Reader, size int64) error {
	_, err := s.transact(ctx, OpSendObject, nil, r, size, nil)
	return err
}

func (s *Session) BeginEdit(ctx context.Context, h uint32) error {
	_, err := s.transact(ctx, OpBeginEditObject, []uint32{h}, nil, 0, nil)
	return err
}

// SendPartial writes n bytes from r at offset off of an object being edited.
func (s *Session) SendPartial(ctx context.Context, h uint32, off uint64, r io.Reader, n uint32) error {
	_, err := s.transact(ctx, OpSendPartialObject, []uint32{h, uint32(off), uint32(off >> 32), n}, r, int64(n), nil)
	return err
}

func (s *Session) Truncate(ctx context.Context, h uint32, size uint64) error {
	_, err := s.transact(ctx, OpTruncateObject, []uint32{h, uint32(size), uint32(size >> 32)}, nil, 0, nil)
	return err
}

func (s *Session) EndEdit(ctx context.Context, h uint32) error {
	_, err := s.transact(ctx, OpEndEditObject, []uint32{h}, nil, 0, nil)
	return err
}

func (s *Session) Delete(ctx context.Context, h uint32) error {
	_, err := s.transact(ctx, OpDeleteObject, []uint32{h}, nil, 0, nil)
	return err
}

// SetName renames an object.
func (s *Session) SetName(ctx context.Context, h uint32, name string) error {
	var e Encoder
	e.String(name)
	_, err := s.transact(ctx, OpSetObjectPropValue, []uint32{h, uint32(PropObjectFileName)}, bytes.NewReader(e.Buf), int64(len(e.Buf)), nil)
	return err
}

// Move moves an object to parent (ParentRoot for the root) on storage.
func (s *Session) Move(ctx context.Context, h, storage, parent uint32) error {
	_, err := s.transact(ctx, OpMoveObject, []uint32{h, storage, parent}, nil, 0, nil)
	return err
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
