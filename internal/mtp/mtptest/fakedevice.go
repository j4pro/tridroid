// Package mtptest provides an in-memory Android-like MTP device that implements mtp.Transport.
package mtptest

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
)

// ErrUnplugged is returned by every Read/Write after Unplug.
var ErrUnplugged = errors.New("mtptest: device unplugged")

// StorageSpec describes one fake storage.
type StorageSpec struct {
	ID          uint32
	Description string
	Capacity    uint64
}

// Options configures a fake device.
type Options struct {
	Storages         []StorageSpec
	SupportsEdit     bool
	SupportsPropList bool
	Locked           bool
	Manufacturer     string
	Model            string
	Serial           string
	PacketSize       int // default 512
	// PropListIncludesSelf mimics phones whose depth-1 GetObjectPropList reply also lists the folder itself.
	PropListIncludesSelf bool
	// PropListAllUnsupported mimics phones that reject the all-properties form (0xFFFFFFFF) with
	// 0xA801 but answer one property at a time.
	PropListAllUnsupported bool
}

type object struct {
	handle   uint32
	storage  uint32
	parent   uint32 // 0 = storage root
	name     string
	isDir    bool
	data     []byte
	sizeOver uint64 // when non-zero, reported size instead of len(data)
	modified time.Time
}

func (o *object) size() uint64 {
	if o.sizeOver != 0 {
		return o.sizeOver
	}
	return uint64(len(o.data))
}

// Device is the fake phone.
type Device struct {
	mu        sync.Mutex
	opts      Options
	objects   map[uint32]*object
	next      uint32
	open      bool
	unplugged bool
	locked    bool
	unplugOp  uint16 // unplug as soon as this op's data phase starts

	// host → device data phase in progress
	pendingCmd  *command
	pendingData []byte
	pendingLen  int64 // expected payload length, -1 unknown

	// device → host
	out     [][]byte
	outPos  int
	zlpNext bool

	sendTarget uint32 // object created by the last SendObjectInfo
	sendSize   uint64
	editing    map[uint32]bool

	counts    map[uint16]int
	failNext  map[uint16]uint16
	bytesRead int64
}

type command struct {
	op     mtp.OpCode
	tx     uint32
	params []uint32
}

// New creates a fake device.
func New(opts Options) *Device {
	if opts.PacketSize == 0 {
		opts.PacketSize = 512
	}
	if opts.Model == "" {
		opts.Model = "Pixel Fake"
	}
	if opts.Manufacturer == "" {
		opts.Manufacturer = "Google"
	}
	if opts.Serial == "" {
		opts.Serial = "FAKE0001"
	}
	return &Device{
		opts: opts, objects: map[uint32]*object{}, next: 1, locked: opts.Locked,
		editing: map[uint32]bool{}, counts: map[uint16]int{}, failNext: map[uint16]uint16{},
	}
}

// ---- test helpers -------------------------------------------------------

// AddDir creates a directory (and parents) and returns its handle.
func (d *Device) AddDir(storage uint32, p string) uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.mkdirAll(storage, p)
}

// AddFile creates a file (and parent dirs) and returns its handle.
func (d *Device) AddFile(storage uint32, p string, data []byte) uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	p = path.Clean("/" + p)
	parent := d.mkdirAll(storage, path.Dir(p))
	o := &object{handle: d.next, storage: storage, parent: parent, name: path.Base(p),
		data: append([]byte(nil), data...), modified: time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)}
	d.next++
	d.objects[o.handle] = o
	return o.handle
}

// ReadFile returns a file's content.
func (d *Device) ReadFile(storage uint32, p string) ([]byte, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	o := d.lookup(storage, p)
	if o == nil || o.isDir {
		return nil, false
	}
	return append([]byte(nil), o.data...), true
}

// Exists reports whether a path exists.
func (d *Device) Exists(storage uint32, p string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if path.Clean("/"+p) == "/" {
		return true
	}
	return d.lookup(storage, p) != nil
}

// SetReportedSize makes the object report size instead of its real length.
func (d *Device) SetReportedSize(h uint32, size uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o := d.objects[h]; o != nil {
		o.sizeOver = size
	}
}

// SetLocked simulates locking/unlocking the phone.
func (d *Device) SetLocked(v bool) { d.mu.Lock(); d.locked = v; d.mu.Unlock() }

// Unplug makes every further Read/Write fail.
func (d *Device) Unplug() { d.mu.Lock(); d.unplugged = true; d.mu.Unlock() }

// OpCount reports how many times op was received.
func (d *Device) OpCount(op uint16) int { d.mu.Lock(); defer d.mu.Unlock(); return d.counts[op] }

// FailNext makes the next occurrence of op respond with code.
// UnplugDuring makes the cable "fall out" when the next data phase of op begins.
func (d *Device) UnplugDuring(op uint16) { d.mu.Lock(); d.unplugOp = op; d.mu.Unlock() }

func (d *Device) FailNext(op uint16, code uint16) { d.mu.Lock(); d.failNext[op] = code; d.mu.Unlock() }

// LastSendInfoSize reports the CompressedSize field of the most recent SendObjectInfo.
func (d *Device) LastSendInfoSize() uint64 { d.mu.Lock(); defer d.mu.Unlock(); return d.sendSize }

// BytesRead reports how many object bytes the host has read (GetObject + GetPartialObject64).
func (d *Device) BytesRead() int64 { d.mu.Lock(); defer d.mu.Unlock(); return d.bytesRead }

// ObjectCount reports the number of objects on the device.
func (d *Device) ObjectCount() int { d.mu.Lock(); defer d.mu.Unlock(); return len(d.objects) }

func (d *Device) mkdirAll(storage uint32, p string) uint32 {
	p = path.Clean("/" + p)
	if p == "/" {
		return 0
	}
	parent := d.mkdirAll(storage, path.Dir(p))
	if o := d.child(storage, parent, path.Base(p)); o != nil {
		return o.handle
	}
	o := &object{handle: d.next, storage: storage, parent: parent, name: path.Base(p), isDir: true,
		modified: time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)}
	d.next++
	d.objects[o.handle] = o
	return o.handle
}

func (d *Device) child(storage, parent uint32, name string) *object {
	for _, o := range d.objects {
		if o.storage == storage && o.parent == parent && o.name == name {
			return o
		}
	}
	return nil
}

func (d *Device) lookup(storage uint32, p string) *object {
	var cur uint32
	var o *object
	for _, part := range strings.Split(strings.Trim(path.Clean("/"+p), "/"), "/") {
		if part == "" {
			continue
		}
		o = d.child(storage, cur, part)
		if o == nil {
			return nil
		}
		cur = o.handle
	}
	return o
}

func (d *Device) children(storage, parent uint32) []*object {
	var out []*object
	for _, o := range d.objects {
		if (storage == mtp.StorageAll || o.storage == storage) && o.parent == parent {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].handle < out[j].handle })
	return out
}

// ---- mtp.Transport --------------------------------------------------------

func (d *Device) PacketSize() int { return d.opts.PacketSize }
func (d *Device) Close() error    { return nil }

func (d *Device) Write(_ context.Context, p []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.unplugged {
		return ErrUnplugged
	}
	if d.pendingCmd != nil {
		if len(p) == 0 {
			return nil // ZLP
		}
		if d.unplugOp != 0 && uint16(d.pendingCmd.op) == d.unplugOp {
			// Like Android, an object whose data never arrived is discarded.
			if d.pendingCmd.op == mtp.OpSendObject {
				delete(d.objects, d.sendTarget)
			}
			d.unplugged, d.unplugOp, d.pendingCmd = true, 0, nil
			return ErrUnplugged
		}
		d.pendingData = append(d.pendingData, p...)
		d.maybeFinishDataOut()
		return nil
	}
	if len(p) == 0 {
		return nil
	}
	h, params, err := mtp.ParseResponse(p)
	if err != nil || h.Type != mtp.ContainerCommand {
		return errors.New("mtptest: expected command container")
	}
	cmd := &command{op: mtp.OpCode(h.Code), tx: h.TxID, params: params}
	d.counts[h.Code]++
	if hasDataOut(cmd.op) {
		d.pendingCmd = cmd
		d.pendingData = nil
		switch cmd.op {
		case mtp.OpSendObject:
			d.pendingLen = int64(d.sendSize)
		case mtp.OpSendPartialObject:
			d.pendingLen = int64(param(cmd.params, 3))
		default:
			d.pendingLen = -1
		}
		return nil
	}
	d.execute(cmd, nil)
	return nil
}

func hasDataOut(op mtp.OpCode) bool {
	switch op {
	case mtp.OpSendObjectInfo, mtp.OpSendObject, mtp.OpSendPartialObject, mtp.OpSetObjectPropValue:
		return true
	}
	return false
}

func (d *Device) maybeFinishDataOut() {
	if len(d.pendingData) < mtp.HeaderSize {
		return
	}
	h, _ := mtp.ParseHeader(d.pendingData)
	var want int64
	if h.Length == 0xFFFFFFFF {
		if d.pendingLen < 0 {
			return
		}
		want = d.pendingLen + mtp.HeaderSize
	} else {
		want = int64(h.Length)
	}
	if int64(len(d.pendingData)) < want {
		return
	}
	cmd := d.pendingCmd
	payload := d.pendingData[mtp.HeaderSize:want]
	d.pendingCmd, d.pendingData = nil, nil
	d.execute(cmd, payload)
}

func (d *Device) Read(_ context.Context, p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.unplugged {
		return 0, ErrUnplugged
	}
	if d.zlpNext {
		d.zlpNext = false
		return 0, nil
	}
	if len(d.out) == 0 {
		return 0, errors.New("mtptest: read with nothing pending")
	}
	msg := d.out[0]
	n := copy(p, msg[d.outPos:])
	d.outPos += n
	if d.outPos == len(msg) {
		d.out = d.out[1:]
		d.outPos = 0
		// The transfer filled p exactly and the message is a packet multiple: the device sent a ZLP
		// that arrives as its own transfer.
		if n == len(p) && len(msg)%d.opts.PacketSize == 0 {
			d.zlpNext = true
		}
	}
	return n, nil
}

// ---- operation handling ---------------------------------------------------

func param(p []uint32, i int) uint32 {
	if i < len(p) {
		return p[i]
	}
	return 0
}

func (d *Device) respond(cmd *command, code mtp.RespCode, params ...uint32) {
	d.out = append(d.out, mtp.EncodeContainer(mtp.ContainerResponse, uint16(code), cmd.tx, params...))
}

func (d *Device) data(cmd *command, payload []byte) {
	b := append(mtp.EncodeDataHeader(uint16(cmd.op), cmd.tx, int64(len(payload))), payload...)
	d.out = append(d.out, b)
}

func (d *Device) supported() []uint16 {
	ops := []mtp.OpCode{mtp.OpGetDeviceInfo, mtp.OpOpenSession, mtp.OpCloseSession, mtp.OpGetStorageIDs,
		mtp.OpGetStorageInfo, mtp.OpGetObjectHandles, mtp.OpGetObjectInfo, mtp.OpGetObject, mtp.OpGetThumb,
		mtp.OpDeleteObject, mtp.OpSendObjectInfo, mtp.OpSendObject, mtp.OpMoveObject,
		mtp.OpGetObjectPropValue, mtp.OpSetObjectPropValue, mtp.OpGetPartialObject64}
	if d.opts.SupportsPropList {
		ops = append(ops, mtp.OpGetObjectPropList)
	}
	if d.opts.SupportsEdit {
		ops = append(ops, mtp.OpSendPartialObject, mtp.OpTruncateObject, mtp.OpBeginEditObject, mtp.OpEndEditObject)
	}
	out := make([]uint16, len(ops))
	for i, o := range ops {
		out[i] = uint16(o)
	}
	return out
}

func (d *Device) isSupported(op mtp.OpCode) bool {
	for _, o := range d.supported() {
		if o == uint16(op) {
			return true
		}
	}
	return false
}

func (d *Device) storageExists(id uint32) bool {
	for _, s := range d.opts.Storages {
		if s.ID == id {
			return true
		}
	}
	return false
}

func (d *Device) execute(cmd *command, payload []byte) {
	if code, ok := d.failNext[uint16(cmd.op)]; ok {
		delete(d.failNext, uint16(cmd.op))
		d.respond(cmd, mtp.RespCode(code))
		return
	}
	if !d.isSupported(cmd.op) {
		d.respond(cmd, mtp.RespOperationNotSupported)
		return
	}
	if cmd.op != mtp.OpOpenSession && cmd.op != mtp.OpGetDeviceInfo && !d.open {
		d.respond(cmd, mtp.RespSessionNotOpen)
		return
	}
	p := cmd.params
	switch cmd.op {
	case mtp.OpGetDeviceInfo:
		info := mtp.DeviceInfo{StandardVersion: 100, VendorExtID: 6, VendorExtVersion: 100,
			VendorExtDesc: "microsoft.com: 1.0; android.com: 1.0;", Operations: d.supported(),
			Events: []uint16{}, DeviceProps: []uint16{}, CaptureFormats: []uint16{}, PlaybackFormats: []uint16{0x3000, 0x3001},
			Manufacturer: d.opts.Manufacturer, Model: d.opts.Model, DeviceVersion: "1.0", SerialNumber: d.opts.Serial}
		d.data(cmd, info.Encode())
		d.respond(cmd, mtp.RespOK)
	case mtp.OpOpenSession:
		if d.open {
			d.respond(cmd, mtp.RespSessionAlreadyOpen)
			return
		}
		d.open = true
		d.respond(cmd, mtp.RespOK)
	case mtp.OpCloseSession:
		d.open = false
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetStorageIDs:
		var e mtp.Encoder
		var ids []uint32
		if !d.locked {
			for _, s := range d.opts.Storages {
				ids = append(ids, s.ID)
			}
		}
		e.U32Array(ids)
		d.data(cmd, e.Buf)
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetStorageInfo:
		for _, s := range d.opts.Storages {
			if s.ID == param(p, 0) {
				var used uint64
				for _, o := range d.objects {
					if o.storage == s.ID {
						used += o.size()
					}
				}
				free := uint64(0)
				if s.Capacity > used {
					free = s.Capacity - used
				}
				si := mtp.StorageInfo{StorageType: 3, FilesystemType: 2, MaxCapacity: s.Capacity,
					FreeSpace: free, FreeObjects: 0xFFFFFFFF, Description: s.Description}
				d.data(cmd, si.Encode())
				d.respond(cmd, mtp.RespOK)
				return
			}
		}
		d.respond(cmd, mtp.RespInvalidStorageID)
	case mtp.OpGetObjectHandles:
		parent := param(p, 2)
		if parent == mtp.ParentRoot {
			parent = 0
		}
		var e mtp.Encoder
		var hs []uint32
		for _, o := range d.children(param(p, 0), parent) {
			hs = append(hs, o.handle)
		}
		e.U32Array(hs)
		d.data(cmd, e.Buf)
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetObjectInfo:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		d.data(cmd, d.info(o).Encode())
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetObject:
		o := d.objects[param(p, 0)]
		if o == nil || o.isDir {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		d.data(cmd, o.data)
		d.bytesRead += int64(len(o.data))
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetPartialObject64:
		o := d.objects[param(p, 0)]
		if o == nil || o.isDir {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		off := uint64(param(p, 1)) | uint64(param(p, 2))<<32
		n := uint64(param(p, 3))
		start := min(off, uint64(len(o.data)))
		end := min(start+n, uint64(len(o.data)))
		d.data(cmd, o.data[start:end])
		d.bytesRead += int64(end - start)
		d.respond(cmd, mtp.RespOK, uint32(end-start))
	case mtp.OpGetThumb:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		ext := strings.ToLower(path.Ext(o.name))
		if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".mp4" {
			d.respond(cmd, 0x2010) // NoThumbnailPresent
			return
		}
		d.data(cmd, []byte("THUMB:"+o.name))
		d.respond(cmd, mtp.RespOK)
	case mtp.OpDeleteObject:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		if o.isDir && len(d.children(o.storage, o.handle)) > 0 {
			d.respond(cmd, 0x2012) // PartialDeletion: require children-first deletion like conservative devices
			return
		}
		delete(d.objects, o.handle)
		d.respond(cmd, mtp.RespOK)
	case mtp.OpSendObjectInfo:
		info, err := mtp.ParseObjectInfo(payload)
		storage, parent := param(p, 0), param(p, 1)
		if parent == mtp.ParentRoot {
			parent = 0
		}
		if err != nil || !d.storageExists(storage) {
			d.respond(cmd, mtp.RespInvalidParameter)
			return
		}
		if parent != 0 {
			if po := d.objects[parent]; po == nil || !po.isDir {
				d.respond(cmd, mtp.RespInvalidParentObject)
				return
			}
		}
		o := &object{handle: d.next, storage: storage, parent: parent, name: info.Filename,
			isDir: info.Format == mtp.FormatAssociation, modified: info.Modified}
		if o.modified.IsZero() {
			o.modified = time.Now()
		}
		d.next++
		d.objects[o.handle] = o
		d.sendTarget, d.sendSize = o.handle, uint64(info.CompressedSize)
		d.respond(cmd, mtp.RespOK, storage, parent, o.handle)
	case mtp.OpSendObject:
		o := d.objects[d.sendTarget]
		if o == nil {
			d.respond(cmd, mtp.RespGeneralError)
			return
		}
		o.data = append([]byte(nil), payload...)
		d.sendTarget = 0
		d.respond(cmd, mtp.RespOK)
	case mtp.OpBeginEditObject:
		if d.objects[param(p, 0)] == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		d.editing[param(p, 0)] = true
		d.respond(cmd, mtp.RespOK)
	case mtp.OpEndEditObject:
		delete(d.editing, param(p, 0))
		d.respond(cmd, mtp.RespOK)
	case mtp.OpSendPartialObject:
		o := d.objects[param(p, 0)]
		if o == nil || !d.editing[o.handle] {
			d.respond(cmd, mtp.RespGeneralError)
			return
		}
		off := uint64(param(p, 1)) | uint64(param(p, 2))<<32
		if off > uint64(len(o.data)) {
			d.respond(cmd, mtp.RespInvalidParameter)
			return
		}
		end := off + uint64(len(payload))
		if end > uint64(len(o.data)) {
			o.data = append(o.data, make([]byte, end-uint64(len(o.data)))...)
		}
		copy(o.data[off:], payload)
		d.respond(cmd, mtp.RespOK, uint32(len(payload)))
	case mtp.OpTruncateObject:
		o := d.objects[param(p, 0)]
		if o == nil || !d.editing[o.handle] {
			d.respond(cmd, mtp.RespGeneralError)
			return
		}
		size := uint64(param(p, 1)) | uint64(param(p, 2))<<32
		if size < uint64(len(o.data)) {
			o.data = o.data[:size]
		} else {
			o.data = append(o.data, make([]byte, size-uint64(len(o.data)))...)
		}
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetObjectPropValue:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		var e mtp.Encoder
		switch mtp.PropCode(param(p, 1)) {
		case mtp.PropObjectSize:
			e.U64(o.size())
		case mtp.PropObjectFileName, mtp.PropName:
			e.String(o.name)
		default:
			d.respond(cmd, 0xA801) // InvalidObjectPropCode
			return
		}
		d.data(cmd, e.Buf)
		d.respond(cmd, mtp.RespOK)
	case mtp.OpSetObjectPropValue:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		if mtp.PropCode(param(p, 1)) != mtp.PropObjectFileName {
			d.respond(cmd, 0xA801)
			return
		}
		o.name = mtp.NewDecoder(payload).String()
		d.respond(cmd, mtp.RespOK)
	case mtp.OpMoveObject:
		o := d.objects[param(p, 0)]
		if o == nil {
			d.respond(cmd, mtp.RespInvalidObjectHandle)
			return
		}
		parent := param(p, 2)
		if parent == mtp.ParentRoot {
			parent = 0
		}
		o.storage, o.parent = param(p, 1), parent
		d.respond(cmd, mtp.RespOK)
	case mtp.OpGetObjectPropList:
		h := param(p, 0)
		prop := param(p, 2)
		depth := param(p, 4)
		if prop == mtp.AllProps && d.opts.PropListAllUnsupported {
			d.respond(cmd, 0xA801)
			return
		}
		var objs []*object
		switch {
		case depth == 0:
			if o := d.objects[h]; o != nil {
				objs = []*object{o}
			}
		case depth == 1 && d.objects[h] != nil:
			objs = d.children(d.objects[h].storage, h)
			if d.opts.PropListIncludesSelf {
				objs = append([]*object{d.objects[h]}, objs...)
			}
		default:
			d.respond(cmd, 0xA808) // SpecificationByDepthUnsupported
			return
		}
		var entries []mtp.PropListEntry
		for _, o := range objs {
			f := uint16(mtp.FormatUndefined)
			if o.isDir {
				f = uint16(mtp.FormatAssociation)
			}
			entries = append(entries,
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropStorageID, DataType: mtp.TypeUint32, Value: o.storage},
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropObjectFormat, DataType: mtp.TypeUint16, Value: f},
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropObjectSize, DataType: mtp.TypeUint64, Value: o.size()},
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropObjectFileName, DataType: mtp.TypeString, Value: o.name},
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropDateModified, DataType: mtp.TypeString, Value: mtp.FormatDate(o.modified)},
				mtp.PropListEntry{Handle: o.handle, Prop: mtp.PropParentObject, DataType: mtp.TypeUint32, Value: o.parent},
			)
		}
		if prop != mtp.AllProps {
			kept := entries[:0]
			for _, e := range entries {
				if uint32(e.Prop) == prop {
					kept = append(kept, e)
				}
			}
			entries = kept
		}
		d.data(cmd, mtp.EncodePropList(entries))
		d.respond(cmd, mtp.RespOK)
	default:
		d.respond(cmd, mtp.RespOperationNotSupported)
	}
}

func (d *Device) info(o *object) mtp.ObjectInfo {
	f := mtp.FormatUndefined
	var assoc uint16
	if o.isDir {
		f, assoc = mtp.FormatAssociation, mtp.AssocGeneric
	}
	size := o.size()
	cs := uint32(size)
	if size > 0xFFFFFFFF {
		cs = 0xFFFFFFFF
	}
	return mtp.ObjectInfo{StorageID: o.storage, Format: f, CompressedSize: cs, ParentObject: o.parent,
		AssociationType: assoc, Filename: o.name, Modified: o.modified}
}

var _ mtp.Transport = (*Device)(nil)
