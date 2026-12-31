// Package phonefs exposes a phone's MTP storages as path-addressed directories and files.
package phonefs

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExists   = errors.New("already exists")
	ErrLocked   = errors.New("phone is locked")
	ErrNotDir   = errors.New("not a folder")
)

// Storage is one storage volume on the phone.
type Storage struct {
	ID        uint32 `json:"id"`
	Name      string `json:"name"`
	Capacity  uint64 `json:"capacity"`
	Free      uint64 `json:"free"`
	Removable bool   `json:"removable"`
}

// Entry is a file or folder.
type Entry struct {
	Handle    uint32    `json:"handle"`
	StorageID uint32    `json:"storageId"`
	Parent    uint32    `json:"parent"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	IsDir     bool      `json:"isDir"`
	Size      int64     `json:"size"`
	Modified  time.Time `json:"modified"`
	Category  Category  `json:"category"`
}

type dirKey struct {
	storage uint32
	dir     string
}

// FS is a path view over one MTP session. Directory listings are cached until invalidated.
type FS struct {
	s     *mtp.Session
	mu    sync.Mutex
	cache map[dirKey][]Entry

	perProp atomic.Bool // the phone rejects all-properties prop lists; ask one property at a time
}

// listedProps are fetched one at a time when a phone refuses the all-properties form.
var listedProps = []mtp.PropCode{mtp.PropObjectFileName, mtp.PropObjectFormat, mtp.PropObjectSize,
	mtp.PropDateModified, mtp.PropStorageID, mtp.PropParentObject}

func (f *FS) propList(ctx context.Context, parent uint32) ([]mtp.PropListEntry, error) {
	if !f.perProp.Load() {
		props, err := f.s.PropList(ctx, parent)
		var re *mtp.ResponseError
		if !errors.As(err, &re) {
			return props, err
		}
		f.perProp.Store(true)
	}
	var all []mtp.PropListEntry
	for _, p := range listedProps {
		es, err := f.s.PropListOf(ctx, parent, p)
		if err != nil {
			return nil, err
		}
		all = append(all, es...)
	}
	return all, nil
}

// New wraps a session.
func New(s *mtp.Session) *FS { return &FS{s: s, cache: map[dirKey][]Entry{}} }

// Session returns the underlying session.
func (f *FS) Session() *mtp.Session { return f.s }

func clean(p string) string { return path.Clean("/" + p) }

// Storages lists storages. A phone that reports none is locked.
func (f *FS) Storages(ctx context.Context) ([]Storage, error) {
	ids, err := f.s.StorageIDs(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, ErrLocked
	}
	out := make([]Storage, 0, len(ids))
	for _, id := range ids {
		si, err := f.s.StorageInfo(ctx, id)
		if err != nil {
			if mtp.IsCode(err, mtp.RespStoreNotAvailable) {
				continue
			}
			return nil, err
		}
		name := si.Description
		if name == "" {
			name = si.VolumeLabel
		}
		if name == "" {
			name = "Storage"
		}
		out = append(out, Storage{ID: id, Name: name, Capacity: si.MaxCapacity, Free: si.FreeSpace,
			Removable: si.StorageType == 2 || si.StorageType == 4})
	}
	if len(out) == 0 {
		return nil, ErrLocked
	}
	return out, nil
}

// List returns a folder's entries: folders first, then by name (case-insensitive).
func (f *FS) List(ctx context.Context, storage uint32, dir string) ([]Entry, error) {
	dir = clean(dir)
	if es, ok := f.cached(storage, dir); ok {
		return es, nil
	}
	parent := mtp.ParentRoot
	if dir != "/" {
		d, err := f.Stat(ctx, storage, dir)
		if err != nil {
			return nil, err
		}
		if !d.IsDir {
			return nil, fmt.Errorf("%s: %w", dir, ErrNotDir)
		}
		parent, dir = d.Handle, d.Path // canonical case
		if es, ok := f.cached(storage, dir); ok {
			return es, nil
		}
	}
	key := dirKey{storage, dir}
	es, err := f.children(ctx, storage, parent, dir)
	if err != nil {
		return nil, err
	}
	sort.Slice(es, func(i, j int) bool {
		if es[i].IsDir != es[j].IsDir {
			return es[i].IsDir
		}
		a, b := strings.ToLower(es[i].Name), strings.ToLower(es[j].Name)
		if a != b {
			return a < b
		}
		return es[i].Name < es[j].Name
	})
	f.mu.Lock()
	f.cache[key] = es
	f.mu.Unlock()
	return append([]Entry(nil), es...), nil
}

func (f *FS) cached(storage uint32, dir string) ([]Entry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	es, ok := f.cache[dirKey{storage, dir}]
	if !ok {
		return nil, false
	}
	return append([]Entry(nil), es...), true
}

func (f *FS) children(ctx context.Context, storage, parent uint32, dir string) ([]Entry, error) {
	if parent != mtp.ParentRoot && f.s.Supports(mtp.OpGetObjectPropList) {
		if es, err := f.childrenPropList(ctx, storage, parent, dir); err == nil {
			return es, nil
		} else if errors.Is(err, mtp.ErrDisconnected) {
			return nil, err
		}
	}
	hs, err := f.s.ObjectHandles(ctx, storage, parent)
	if err != nil {
		return nil, err
	}
	es := make([]Entry, 0, len(hs))
	for _, h := range hs {
		oi, err := f.s.ObjectInfo(ctx, h)
		if err != nil {
			if mtp.IsCode(err, mtp.RespInvalidObjectHandle) {
				continue // deleted meanwhile
			}
			return nil, err
		}
		size := uint64(oi.CompressedSize)
		isDir := oi.Format == mtp.FormatAssociation
		if !isDir && size == 0xFFFFFFFF {
			if s, err := f.s.ObjectSize(ctx, h); err == nil {
				size = s
			}
		}
		es = append(es, f.entry(h, storage, parent, dir, oi.Filename, isDir, size, oi.Modified))
	}
	return es, nil
}

func (f *FS) childrenPropList(ctx context.Context, storage, parent uint32, dir string) ([]Entry, error) {
	props, err := f.propList(ctx, parent)
	if err != nil {
		return nil, err
	}
	type acc struct {
		name     string
		isDir    bool
		size     uint64
		modified time.Time
		storage  uint32
		parent   uint32
		hasPar   bool
	}
	var order []uint32
	m := map[uint32]*acc{}
	for _, p := range props {
		a := m[p.Handle]
		if a == nil {
			a = &acc{storage: storage}
			m[p.Handle] = a
			order = append(order, p.Handle)
		}
		switch p.Prop {
		case mtp.PropObjectFileName:
			a.name, _ = p.Value.(string)
		case mtp.PropObjectFormat:
			v, _ := p.Value.(uint16)
			a.isDir = mtp.FormatCode(v) == mtp.FormatAssociation
		case mtp.PropObjectSize:
			switch v := p.Value.(type) {
			case uint64:
				a.size = v
			case uint32:
				a.size = uint64(v)
			}
		case mtp.PropDateModified:
			s, _ := p.Value.(string)
			a.modified = mtp.ParseDate(s)
		case mtp.PropStorageID:
			if v, ok := p.Value.(uint32); ok {
				a.storage = v
			}
		case mtp.PropParentObject:
			if v, ok := p.Value.(uint32); ok {
				a.parent, a.hasPar = v, true
			}
		}
	}
	es := make([]Entry, 0, len(order))
	for _, h := range order {
		a := m[h]
		// Some phones echo the folder itself (or stray objects) in a depth-1 reply; keep only true children.
		if a.name == "" || a.storage != storage || h == parent || (a.hasPar && a.parent != parent) {
			continue
		}
		es = append(es, f.entry(h, storage, parent, dir, a.name, a.isDir, a.size, a.modified))
	}
	return es, nil
}

func (f *FS) entry(h, storage, parent uint32, dir, name string, isDir bool, size uint64, mod time.Time) Entry {
	if isDir {
		size = 0
	}
	return Entry{Handle: h, StorageID: storage, Parent: parent, Name: name, Path: path.Join(dir, name),
		IsDir: isDir, Size: int64(size), Modified: mod, Category: CategoryOf(name, isDir)}
}

// Stat looks up a path. Names match exactly first, then case-insensitively (Android storage is
// case-insensitive).
func (f *FS) Stat(ctx context.Context, storage uint32, p string) (Entry, error) {
	p = clean(p)
	if p == "/" {
		return Entry{Handle: mtp.ParentRoot, StorageID: storage, Name: "", Path: "/", IsDir: true, Category: CatFolder}, nil
	}
	parent, err := f.Stat(ctx, storage, path.Dir(p))
	if err != nil {
		return Entry{}, err
	}
	if !parent.IsDir {
		return Entry{}, fmt.Errorf("%s: %w", parent.Path, ErrNotDir)
	}
	es, err := f.List(ctx, storage, parent.Path)
	if err != nil {
		return Entry{}, err
	}
	name := path.Base(p)
	for _, e := range es {
		if e.Name == name {
			return e, nil
		}
	}
	for _, e := range es {
		if strings.EqualFold(e.Name, name) {
			return e, nil
		}
	}
	return Entry{}, fmt.Errorf("%s: %w", p, ErrNotFound)
}

// MkdirAll creates a folder and any missing parents.
func (f *FS) MkdirAll(ctx context.Context, storage uint32, p string) (Entry, error) {
	p = clean(p)
	if p == "/" {
		return f.Stat(ctx, storage, p)
	}
	parent, err := f.MkdirAll(ctx, storage, path.Dir(p))
	if err != nil {
		return Entry{}, err
	}
	if e, err := f.Stat(ctx, storage, p); err == nil {
		if !e.IsDir {
			return Entry{}, fmt.Errorf("%s: %w", p, ErrExists)
		}
		return e, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Entry{}, err
	}
	info := mtp.ObjectInfo{Format: mtp.FormatAssociation, AssociationType: mtp.AssocGeneric, Filename: path.Base(p), Modified: time.Now()}
	if _, err := f.s.SendObjectInfo(ctx, storage, parent.Handle, info, 0); err != nil {
		return Entry{}, err
	}
	f.Invalidate(storage, parent.Path)
	return f.Stat(ctx, storage, p)
}

func validName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return fmt.Errorf("invalid name %q", name)
	}
	return nil
}

// Rename renames an entry in place.
func (f *FS) Rename(ctx context.Context, storage uint32, p, newName string) (Entry, error) {
	if err := validName(newName); err != nil {
		return Entry{}, err
	}
	e, err := f.Stat(ctx, storage, p)
	if err != nil {
		return Entry{}, err
	}
	dir := path.Dir(e.Path)
	siblings, err := f.List(ctx, storage, dir)
	if err != nil {
		return Entry{}, err
	}
	for _, s := range siblings {
		if s.Handle != e.Handle && strings.EqualFold(s.Name, newName) {
			return Entry{}, fmt.Errorf("%s: %w", path.Join(dir, newName), ErrExists)
		}
	}
	if err := f.s.SetName(ctx, e.Handle, newName); err != nil {
		return Entry{}, err
	}
	f.Invalidate(storage, dir)
	f.invalidateTree(storage, e.Path)
	return f.Stat(ctx, storage, path.Join(dir, newName))
}

// Delete removes an entry; folders are removed recursively, children first.
func (f *FS) Delete(ctx context.Context, storage uint32, p string) error {
	e, err := f.Stat(ctx, storage, p)
	if err != nil {
		return err
	}
	if e.Path == "/" {
		return errors.New("refusing to delete the storage root")
	}
	if err := f.deleteEntry(ctx, storage, e); err != nil {
		return err
	}
	f.Invalidate(storage, path.Dir(e.Path))
	return nil
}

func (f *FS) deleteEntry(ctx context.Context, storage uint32, e Entry) error {
	if e.IsDir {
		kids, err := f.List(ctx, storage, e.Path)
		if err != nil {
			return err
		}
		for _, k := range kids {
			if err := f.deleteEntry(ctx, storage, k); err != nil {
				return err
			}
		}
		f.invalidateTree(storage, e.Path)
	}
	err := f.s.Delete(ctx, e.Handle)
	if mtp.IsCode(err, mtp.RespInvalidObjectHandle) {
		return nil // already gone
	}
	return err
}

// Move moves an entry into dstDir on the same storage.
func (f *FS) Move(ctx context.Context, storage uint32, p, dstDir string) (Entry, error) {
	e, err := f.Stat(ctx, storage, p)
	if err != nil {
		return Entry{}, err
	}
	dst, err := f.Stat(ctx, storage, dstDir)
	if err != nil {
		return Entry{}, err
	}
	if !dst.IsDir {
		return Entry{}, fmt.Errorf("%s: %w", dstDir, ErrNotDir)
	}
	if dst.Path == e.Path || strings.HasPrefix(dst.Path+"/", e.Path+"/") {
		return Entry{}, errors.New("cannot move a folder into itself")
	}
	if path.Dir(e.Path) == dst.Path {
		return e, nil
	}
	if _, err := f.Stat(ctx, storage, path.Join(dst.Path, e.Name)); err == nil {
		return Entry{}, fmt.Errorf("%s: %w", path.Join(dst.Path, e.Name), ErrExists)
	}
	if err := f.s.Move(ctx, e.Handle, storage, dst.Handle); err != nil {
		return Entry{}, err
	}
	f.Invalidate(storage, path.Dir(e.Path))
	f.Invalidate(storage, dst.Path)
	f.invalidateTree(storage, e.Path)
	return f.Stat(ctx, storage, path.Join(dst.Path, e.Name))
}

// Walk calls fn for root and then every descendant, depth-first, folders before files at each level.
func (f *FS) Walk(ctx context.Context, storage uint32, root string, fn func(Entry) error) error {
	e, err := f.Stat(ctx, storage, root)
	if err != nil {
		return err
	}
	return f.walk(ctx, storage, e, fn)
}

func (f *FS) walk(ctx context.Context, storage uint32, e Entry, fn func(Entry) error) error {
	if err := fn(e); err != nil {
		return err
	}
	if !e.IsDir {
		return nil
	}
	kids, err := f.List(ctx, storage, e.Path)
	if err != nil {
		return err
	}
	for _, k := range kids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := f.walk(ctx, storage, k, fn); err != nil {
			return err
		}
	}
	return nil
}

// Invalidate drops the cached listing of dir.
func (f *FS) Invalidate(storage uint32, dir string) {
	f.mu.Lock()
	delete(f.cache, dirKey{storage, clean(dir)})
	f.mu.Unlock()
}

// InvalidateAll drops every cached listing.
func (f *FS) InvalidateAll() {
	f.mu.Lock()
	f.cache = map[dirKey][]Entry{}
	f.mu.Unlock()
}

func (f *FS) invalidateTree(storage uint32, root string) {
	root = clean(root)
	f.mu.Lock()
	for k := range f.cache {
		if k.storage == storage && (k.dir == root || strings.HasPrefix(k.dir, root+"/")) {
			delete(f.cache, k)
		}
	}
	f.mu.Unlock()
}
