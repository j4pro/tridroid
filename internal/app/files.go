package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/phonefs"
	"github.com/tridroid/tridroid/internal/transfer"
)

// FilesService browses and edits files on the phone.
type FilesService struct{ c *Core }

// NewFilesService binds the service to a core.
func NewFilesService(c *Core) *FilesService { return &FilesService{c: c} }

// Storages lists a phone's storages.
func (f *FilesService) Storages(dev string) ([]phonefs.Storage, error) {
	fs, err := f.c.fs(dev)
	if err != nil {
		return nil, err
	}
	ss, err := fs.Storages(context.Background())
	return ss, f.c.report(dev, err)
}

// List returns a folder's entries (hidden files only when enabled in settings).
func (f *FilesService) List(dev string, storage uint32, dir string) ([]phonefs.Entry, error) {
	fs, err := f.c.fs(dev)
	if err != nil {
		return nil, err
	}
	es, err := fs.List(context.Background(), storage, dir)
	if err != nil {
		return nil, f.c.report(dev, err)
	}
	if f.c.Settings().ShowHidden {
		return es, nil
	}
	out := es[:0]
	for _, e := range es {
		if !strings.HasPrefix(e.Name, ".") {
			out = append(out, e)
		}
	}
	return out, nil
}

// Reload drops the cached listing of dir and lists it again.
func (f *FilesService) Reload(dev string, storage uint32, dir string) ([]phonefs.Entry, error) {
	if fs, ok := f.c.cfg.Devices.FS(dev); ok {
		fs.Invalidate(storage, dir)
	}
	return f.List(dev, storage, dir)
}

func (f *FilesService) changed(dev string, storage uint32, dir string) {
	f.c.emit(EventFilesChanged, FilesChanged{Dev: dev, Storage: storage, Dir: path.Clean("/" + dir)})
}

// Mkdir creates a folder named name inside dir.
func (f *FilesService) Mkdir(dev string, storage uint32, dir, name string) (phonefs.Entry, error) {
	fs, err := f.c.fs(dev)
	if err != nil {
		return phonefs.Entry{}, err
	}
	if name == "" || strings.ContainsAny(name, "/\x00") {
		return phonefs.Entry{}, friendly(phonefs.ErrNotFound)
	}
	ctx := context.Background()
	if _, err := fs.Stat(ctx, storage, path.Join(dir, name)); err == nil {
		return phonefs.Entry{}, friendly(phonefs.ErrExists)
	}
	e, err := fs.MkdirAll(ctx, storage, path.Join(dir, name))
	if err != nil {
		return e, f.c.report(dev, err)
	}
	f.changed(dev, storage, dir)
	return e, nil
}

// Rename renames an item.
func (f *FilesService) Rename(dev string, storage uint32, p, newName string) (phonefs.Entry, error) {
	fs, err := f.c.fs(dev)
	if err != nil {
		return phonefs.Entry{}, err
	}
	e, err := fs.Rename(context.Background(), storage, p, newName)
	if err != nil {
		return e, f.c.report(dev, err)
	}
	f.forgetIndexed(dev, storage, p)
	if !e.IsDir {
		f.c.mu.Lock()
		if idx := f.c.index[scanKey(dev, storage)]; idx != nil {
			idx[e.Category] = append(idx[e.Category], e)
		}
		f.c.mu.Unlock()
	}
	f.changed(dev, storage, path.Dir(e.Path))
	return e, nil
}

// Delete permanently deletes items (folders recursively).
func (f *FilesService) Delete(dev string, storage uint32, paths []string) error {
	fs, err := f.c.fs(dev)
	if err != nil {
		return err
	}
	dirs := map[string]bool{}
	defer func() {
		for d := range dirs {
			f.changed(dev, storage, d)
		}
	}()
	for _, p := range paths {
		if err := fs.Delete(context.Background(), storage, p); err != nil {
			return f.c.report(dev, err)
		}
		f.forgetIndexed(dev, storage, p)
		dirs[path.Dir(path.Clean("/"+p))] = true
	}
	return nil
}

// CategoryList is every file of one kind found by the storage scan so far.
type CategoryList struct {
	Entries []phonefs.Entry `json:"entries"`
	Done    bool            `json:"done"` // false while the scan is still running
}

// ByCategory lists every file of a category anywhere on the storage, newest first. It is built by
// Scan; while the scan runs it returns what has been found so far.
func (f *FilesService) ByCategory(dev string, storage uint32, cat phonefs.Category) CategoryList {
	key := scanKey(dev, storage)
	f.c.mu.Lock()
	out := CategoryList{Entries: append([]phonefs.Entry{}, f.c.index[key][cat]...), Done: f.c.results[key].Done}
	f.c.mu.Unlock()
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if !a.Modified.Equal(b.Modified) {
			return a.Modified.After(b.Modified)
		}
		return a.Path < b.Path
	})
	return out
}

// forgetIndexed drops paths (and anything under them) from the category index.
func (f *FilesService) forgetIndexed(dev string, storage uint32, paths ...string) {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	for cat, es := range f.c.index[scanKey(dev, storage)] {
		kept := es[:0]
		for _, e := range es {
			gone := false
			for _, p := range paths {
				p = path.Clean("/" + p)
				if e.Path == p || strings.HasPrefix(e.Path, p+"/") {
					gone = true
					break
				}
			}
			if !gone {
				kept = append(kept, e)
			}
		}
		f.c.index[scanKey(dev, storage)][cat] = kept
	}
}

// Move moves items into dstDir.
func (f *FilesService) Move(dev string, storage uint32, paths []string, dstDir string) error {
	fs, err := f.c.fs(dev)
	if err != nil {
		return err
	}
	dirs := map[string]bool{path.Clean("/" + dstDir): true}
	defer func() {
		for d := range dirs {
			f.changed(dev, storage, d)
		}
	}()
	for _, p := range paths {
		if _, err := fs.Move(context.Background(), storage, p, dstDir); err != nil {
			return f.c.report(dev, err)
		}
		dirs[path.Dir(path.Clean("/"+p))] = true
	}
	return nil
}

// Preview copies a file to a temporary folder and opens it in Quick Look.
func (f *FilesService) Preview(dev string, storage uint32, p string) error {
	local, err := f.fetchTemp(dev, storage, p)
	if err != nil {
		return err
	}
	cmd := exec.Command("/usr/bin/qlmanage", "-p", local)
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Open copies a file to a temporary folder and opens it with its default Mac app.
func (f *FilesService) Open(dev string, storage uint32, p string) error {
	local, err := f.fetchTemp(dev, storage, p)
	if err != nil {
		return err
	}
	return exec.Command("/usr/bin/open", local).Start()
}

// previewChunk is the largest single read for previews and Open; between chunks the session is free
// for listings, thumbnails and transfers.
const previewChunk = 8 << 20

func readChunked(ctx context.Context, s *mtp.Session, h uint32, size int64, w io.Writer) error {
	if !s.Supports(mtp.OpGetPartialObject64) {
		_, err := s.ReadAll(ctx, h, w)
		return err
	}
	for off := int64(0); off < size; {
		n, err := s.ReadPartial(ctx, h, uint64(off), uint32(min(previewChunk, size-off)), w)
		off += n
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("the phone returned no data")
		}
	}
	return nil
}

func (f *FilesService) fetchTemp(dev string, storage uint32, p string) (string, error) {
	fs, err := f.c.fs(dev)
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	e, err := fs.Stat(ctx, storage, p)
	if err != nil {
		return "", f.c.report(dev, err)
	}
	sum := sha1.Sum([]byte(scanKey(dev, storage) + e.Path))
	dir := filepath.Join(os.TempDir(), "TriDroid", "preview", hex.EncodeToString(sum[:8]))
	local := filepath.Join(dir, e.Name)
	if st, err := os.Stat(local); err == nil && st.Size() == e.Size {
		return local, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp := local + ".tridroid-part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	err = readChunked(ctx, fs.Session(), e.Handle, e.Size, out)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return "", f.c.report(dev, err)
	}
	return local, os.Rename(tmp, local)
}

// ScanResult returns the last finished or in-progress scan of a storage.
func (f *FilesService) ScanResult(dev string, storage uint32) (ScanResult, bool) {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	r, ok := f.c.results[scanKey(dev, storage)]
	return r, ok
}

// Scan walks a storage in the background, emitting scan:progress with category totals. It yields to
// running transfers on the same phone so it never slows them down.
func (f *FilesService) Scan(dev string, storage uint32) error {
	fs, err := f.c.fs(dev)
	if err != nil {
		return err
	}
	key := scanKey(dev, storage)
	ctx, cancel := context.WithCancel(context.Background())
	f.c.mu.Lock()
	if prev, ok := f.c.scans[key]; ok {
		prev()
	}
	f.c.scans[key] = cancel
	f.c.index[key] = map[phonefs.Category][]phonefs.Entry{}
	f.c.mu.Unlock()

	go func() {
		defer cancel()
		res := ScanResult{Dev: dev, Storage: storage, Totals: map[phonefs.Category]CategoryTotal{}}
		last := time.Now()
		err := fs.Walk(ctx, storage, "/", func(e phonefs.Entry) error {
			for f.busy(dev) {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(500 * time.Millisecond):
				}
			}
			if e.IsDir {
				return nil
			}
			res.Files++
			f.c.mu.Lock()
			if idx := f.c.index[key]; idx != nil && ctx.Err() == nil {
				idx[e.Category] = append(idx[e.Category], e)
			}
			f.c.mu.Unlock()
			t := res.Totals[e.Category]
			t.Count++
			t.Bytes += e.Size
			res.Totals[e.Category] = t
			if time.Since(last) > 300*time.Millisecond {
				last = time.Now()
				f.publish(key, res)
			}
			return nil
		})
		if ctx.Err() != nil {
			return // superseded or shutting down
		}
		res.Done = true
		if err != nil {
			res.Error = friendly(err).Error()
			f.c.cfg.Devices.ReportError(dev, err)
		}
		f.publish(key, res)
		f.c.mu.Lock()
		delete(f.c.scans, key)
		f.c.mu.Unlock()
	}()
	return nil
}

func (f *FilesService) publish(key string, r ScanResult) {
	cp := r
	cp.Totals = map[phonefs.Category]CategoryTotal{}
	for k, v := range r.Totals {
		cp.Totals[k] = v
	}
	f.c.mu.Lock()
	f.c.results[key] = cp
	f.c.mu.Unlock()
	f.c.emit(EventScanProgress, cp)
}

func (f *FilesService) busy(dev string) bool {
	for _, j := range f.c.Engine.Jobs() {
		if j.Spec.DeviceID == dev && j.State == transfer.Running {
			return true
		}
	}
	return false
}
