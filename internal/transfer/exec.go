package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/tridroid/tridroid/internal/mtp"
	"github.com/tridroid/tridroid/internal/phonefs"
)

// partSuffix marks incomplete files on both sides.
const partSuffix = ".tridroid-part"

var (
	errSizeMismatch = errors.New("size mismatch: the file changed or the phone reported a wrong size")
	errSourceGone   = errors.New("the source file no longer exists")
)

// Device is what the engine needs from a connected phone (implemented by *phonefs.FS).
type Device interface {
	Remote
	Session() *mtp.Session
	MkdirAll(ctx context.Context, storage uint32, p string) (phonefs.Entry, error)
	Invalidate(storage uint32, dir string)
}

// downloadStep moves up to budget bytes of item it from the phone. fresh reports whether the item's
// remote handle was already validated in the current connection.
func downloadStep(ctx context.Context, dev Device, spec JobSpec, it *Item, budget int64, fresh bool, tag string) (bool, error) {
	if it.IsDir {
		return true, os.MkdirAll(it.Dst, 0o755)
	}
	if !fresh {
		st, err := dev.Stat(ctx, spec.StorageID, it.Src)
		if errors.Is(err, phonefs.ErrNotFound) {
			return false, errSourceGone
		}
		if err != nil {
			return false, err
		}
		if st.Size != it.Size {
			it.Done = 0
		}
		it.Handle, it.Size, it.Modified = st.Handle, st.Size, st.Modified
	}
	part := localPart(it.Dst, tag)
	if err := os.MkdirAll(filepath.Dir(it.Dst), 0o755); err != nil {
		return false, err
	}
	// Never extend a missing or short part file with zeros: resume from what is really on disk.
	if st, err := os.Stat(part); err != nil {
		it.Done = 0
	} else if st.Size() < it.Done {
		it.Done = st.Size()
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return false, err
	}
	if err := f.Truncate(it.Done); err != nil {
		f.Close()
		return false, err
	}
	if _, err := f.Seek(it.Done, io.SeekStart); err != nil {
		f.Close()
		return false, err
	}
	if want := min(budget, it.Size-it.Done); want > 0 {
		n, err := dev.Session().ReadPartial(ctx, it.Handle, uint64(it.Done), uint32(want), f)
		it.Done += n
		if err != nil {
			f.Close()
			return false, err
		}
		if n < want {
			f.Close()
			os.Remove(part)
			it.Done = 0
			return false, errSizeMismatch
		}
	}
	if it.Done < it.Size {
		return false, f.Close()
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return false, err
	}
	if err := f.Close(); err != nil {
		return false, err
	}
	if st, err := os.Stat(part); err != nil || st.Size() != it.Size {
		os.Remove(part)
		it.Done = 0
		return false, errSizeMismatch
	}
	if _, err := os.Lstat(it.Dst); err == nil {
		if spec.Conflict == Replace {
			if err := os.Remove(it.Dst); err != nil {
				return false, err
			}
		} else {
			dir := filepath.Dir(it.Dst)
			taken := localNames(dir)
			it.Dst = filepath.Join(dir, phonefs.UniqueName(filepath.Base(it.Dst), taken.has))
		}
	}
	if err := os.Rename(part, it.Dst); err != nil {
		return false, err
	}
	if !it.Modified.IsZero() {
		_ = os.Chtimes(it.Dst, it.Modified, it.Modified)
	}
	return true, nil
}

// uploadStep moves up to budget bytes of item it to the phone. Files up to chunkSize (or every file
// when the phone lacks Android's edit extension) go in one SendObject; larger files are written in
// chunks to "<name>.tridroid-part" and renamed when complete, so pauses and reconnects resume exactly.
func uploadStep(ctx context.Context, dev Device, spec JobSpec, it *Item, budget, chunkSize int64, fresh bool) (bool, error) {
	if it.IsDir {
		_, err := dev.MkdirAll(ctx, spec.StorageID, it.Dst)
		return err == nil, err
	}
	dir := path.Dir(it.Dst)
	parent, err := dev.MkdirAll(ctx, spec.StorageID, dir)
	if err != nil {
		return false, err
	}
	s := dev.Session()
	f, err := os.Open(it.Src)
	if errors.Is(err, os.ErrNotExist) {
		return false, errSourceGone
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	if st.Size() != it.Size {
		it.Size, it.Done = st.Size(), 0
	}
	edit := s.Supports(mtp.OpBeginEditObject) && s.Supports(mtp.OpSendPartialObject) && s.Supports(mtp.OpEndEditObject)
	if it.Size <= chunkSize || !edit {
		return uploadWhole(ctx, dev, spec, it, parent, f, fresh)
	}

	tmpName := path.Base(it.Dst) + partSuffix
	needTrunc := false
	if it.Handle != 0 && !fresh {
		e, err := dev.Stat(ctx, spec.StorageID, path.Join(dir, tmpName))
		if err != nil {
			it.Handle, it.Done = 0, 0
		} else {
			it.Handle = e.Handle
			rs, err := s.ObjectSize(ctx, it.Handle)
			if err != nil {
				return false, err
			}
			if int64(rs) < it.Done {
				it.Done = int64(rs)
			}
			needTrunc = int64(rs) > it.Done
		}
	}
	if it.Handle == 0 {
		h, err := s.SendObjectInfo(ctx, spec.StorageID, parent.Handle,
			mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: tmpName, Modified: it.Modified}, 0)
		if err != nil {
			return false, err
		}
		if err := s.SendObject(ctx, io.LimitReader(f, 0), 0); err != nil {
			return false, err
		}
		it.Handle, it.Done = h, 0
		dev.Invalidate(spec.StorageID, dir)
	}
	n := min(budget, it.Size-it.Done)
	if _, err := f.Seek(it.Done, io.SeekStart); err != nil {
		return false, err
	}
	if err := s.BeginEdit(ctx, it.Handle); err != nil {
		return false, err
	}
	if needTrunc {
		if err := s.Truncate(ctx, it.Handle, uint64(it.Done)); err != nil {
			_ = s.EndEdit(ctx, it.Handle)
			return false, err
		}
	}
	if err := s.SendPartial(ctx, it.Handle, uint64(it.Done), io.LimitReader(f, n), uint32(n)); err != nil {
		if !errors.Is(err, mtp.ErrDisconnected) {
			_ = s.EndEdit(ctx, it.Handle)
		}
		return false, err
	}
	if err := s.EndEdit(ctx, it.Handle); err != nil {
		return false, err
	}
	it.Done += n
	if it.Done < it.Size {
		return false, nil
	}
	rs, err := s.ObjectSize(ctx, it.Handle)
	if err != nil {
		return false, err
	}
	if int64(rs) != it.Size {
		return false, errSizeMismatch
	}
	final := path.Base(it.Dst)
	if existing, err := dev.Stat(ctx, spec.StorageID, it.Dst); err == nil && existing.Handle != it.Handle {
		if spec.Conflict == Replace && !existing.IsDir {
			if err := s.Delete(ctx, existing.Handle); err != nil {
				return false, err
			}
		} else {
			es, _ := dev.List(ctx, spec.StorageID, dir)
			taken := nameSet{}
			for _, e := range es {
				taken.add(e.Name)
			}
			final = phonefs.UniqueName(final, taken.has)
			it.Dst = path.Join(dir, final)
		}
	}
	if err := s.SetName(ctx, it.Handle, final); err != nil {
		return false, err
	}
	dev.Invalidate(spec.StorageID, dir)
	return true, nil
}

func uploadWhole(ctx context.Context, dev Device, spec JobSpec, it *Item, parent phonefs.Entry, f *os.File, fresh bool) (bool, error) {
	s := dev.Session()
	dir := path.Dir(it.Dst)
	if it.Handle != 0 { // an earlier interrupted attempt
		// Only a handle from this connection is ours to delete; after a reconnect the number may
		// belong to another object (and Android has already discarded the incomplete one).
		if fresh {
			_ = s.Delete(ctx, it.Handle)
		}
		it.Handle, it.Done = 0, 0
	}
	name := path.Base(it.Dst)
	if existing, err := dev.Stat(ctx, spec.StorageID, it.Dst); err == nil {
		if spec.Conflict == Replace && !existing.IsDir {
			if err := s.Delete(ctx, existing.Handle); err != nil {
				return false, err
			}
		} else {
			es, _ := dev.List(ctx, spec.StorageID, dir)
			taken := nameSet{}
			for _, e := range es {
				taken.add(e.Name)
			}
			name = phonefs.UniqueName(name, taken.has)
			it.Dst = path.Join(dir, name)
		}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	h, err := s.SendObjectInfo(ctx, spec.StorageID, parent.Handle,
		mtp.ObjectInfo{Format: mtp.FormatUndefined, Filename: name, Modified: it.Modified}, uint64(it.Size))
	if err != nil {
		return false, err
	}
	it.Handle = h
	if err := s.SendObject(ctx, f, it.Size); err != nil {
		if !errors.Is(err, mtp.ErrDisconnected) {
			_ = s.Delete(ctx, h)
			it.Handle = 0
		}
		return false, err
	}
	it.Done = it.Size
	dev.Invalidate(spec.StorageID, dir)
	return true, nil
}

// cleanupItem removes the partial result of an unfinished item after a cancel. fresh reports whether
// it.Handle was obtained in the current connection; otherwise the temp file is found by name.
func cleanupItem(ctx context.Context, dev Device, spec JobSpec, it Item, fresh bool, tag string) {
	if it.IsDir || it.State == Completed {
		return
	}
	if spec.Direction == Download {
		_ = os.Remove(localPart(it.Dst, tag))
		return
	}
	if dev == nil || it.Handle == 0 {
		return
	}
	h := it.Handle
	if !fresh {
		e, err := dev.Stat(ctx, spec.StorageID, it.Dst+partSuffix)
		if err != nil || e.IsDir {
			return // nothing of ours left (whole-file uploads are discarded by the phone)
		}
		h = e.Handle
	}
	_ = dev.Session().Delete(ctx, h)
	dev.Invalidate(spec.StorageID, path.Dir(it.Dst))
}

// localPart is the in-progress file for a download. The job tag keeps two jobs that target the same
// name from sharing (and corrupting) one part file.
func localPart(dst, tag string) string {
	if tag == "" {
		return dst + partSuffix
	}
	return dst + "." + tag + partSuffix
}

func describe(err error) string {
	switch {
	case errors.Is(err, errSizeMismatch), errors.Is(err, errSourceGone):
		return err.Error()
	case errors.Is(err, os.ErrPermission):
		return "permission denied: " + err.Error()
	}
	var re *mtp.ResponseError
	if errors.As(err, &re) {
		switch re.Code {
		case mtp.RespStoreNotAvailable:
			return "the phone's storage is not available (is it locked?)"
		case mtp.RespAccessDenied:
			return "the phone refused access"
		case 0x200C: // StoreFull
			return "the phone is full"
		}
	}
	return fmt.Sprint(err)
}
