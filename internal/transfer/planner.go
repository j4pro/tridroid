package transfer

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tridroid/tridroid/internal/phonefs"
)

// junk files never uploaded to the phone.
var junk = map[string]bool{".DS_Store": true, ".localized": true, "Icon\r": true}

// nameSet tracks names in a destination folder, case-insensitively.
type nameSet map[string]bool

func (n nameSet) has(name string) bool { return n[strings.ToLower(name)] }
func (n nameSet) add(name string)      { n[strings.ToLower(name)] = true }

// resolve applies the conflict policy to a top-level name. It returns the name to use, whether the item
// should be skipped, and whether it collided.
func resolve(name string, taken nameSet, policy Conflict) (string, bool) {
	if !taken.has(name) {
		return name, false
	}
	switch policy {
	case Replace:
		return name, false
	case Skip:
		return name, true
	default:
		return phonefs.UniqueName(name, taken.has), false
	}
}

func localNames(dir string) nameSet {
	set := nameSet{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return set
	}
	for _, e := range ents {
		set.add(e.Name())
	}
	return set
}

// PlanDownload expands phone sources into items under spec.DestDir on the Mac.
//
// The conflict policy applies to top-level names. A folder whose name already exists is renamed under
// keepBoth; under replace or skip it is merged, and each existing file inside follows the same policy.
func PlanDownload(ctx context.Context, r Remote, spec JobSpec) ([]Item, error) {
	var items []Item
	top := localNames(spec.DestDir)
	for _, src := range spec.Sources {
		root, err := r.Stat(ctx, spec.StorageID, src)
		if err != nil {
			return nil, err
		}
		name, skip := resolve(root.Name, top, spec.Conflict)
		top.add(name)
		if skip && !root.IsDir {
			items = append(items, Item{Src: root.Path, Dst: filepath.Join(spec.DestDir, name), Size: root.Size, Handle: root.Handle, Skipped: true, State: Completed, Modified: root.Modified})
			continue
		}
		dstRoot := filepath.Join(spec.DestDir, name)
		merged := name == root.Name && dirExists(dstRoot)
		dirNames := map[string]nameSet{}
		err = r.Walk(ctx, spec.StorageID, root.Path, func(e phonefs.Entry) error {
			rel := strings.TrimPrefix(strings.TrimPrefix(e.Path, root.Path), "/")
			dst := dstRoot
			if rel != "" {
				dst = filepath.Join(dstRoot, filepath.FromSlash(rel))
			}
			it := Item{Src: e.Path, Dst: dst, Size: e.Size, IsDir: e.IsDir, Handle: e.Handle, State: Queued, Modified: e.Modified}
			if merged && rel != "" {
				parent := filepath.Dir(dst)
				set, ok := dirNames[parent]
				if !ok {
					set = localNames(parent)
					dirNames[parent] = set
				}
				if set.has(e.Name) && !e.IsDir {
					n, skipFile := resolve(e.Name, set, spec.Conflict)
					it.Dst = filepath.Join(parent, n)
					if skipFile {
						it.Skipped, it.State = true, Completed
					}
				}
				set.add(filepath.Base(it.Dst))
			}
			items = append(items, it)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// PlanUpload expands Mac sources into items under spec.DestDir on the phone.
func PlanUpload(ctx context.Context, r Remote, spec JobSpec) ([]Item, error) {
	destDir := path.Clean("/" + spec.DestDir)
	remoteNames := func(dir string) nameSet {
		set := nameSet{}
		es, err := r.List(ctx, spec.StorageID, dir)
		if err != nil {
			return set
		}
		for _, e := range es {
			set.add(e.Name)
		}
		return set
	}
	top := remoteNames(destDir)
	var items []Item
	for _, src := range spec.Sources {
		st, err := os.Lstat(src)
		if err != nil {
			return nil, err
		}
		base := filepath.Base(src)
		name, skip := resolve(base, top, spec.Conflict)
		top.add(name)
		dstRoot := path.Join(destDir, name)
		if !st.IsDir() {
			if !st.Mode().IsRegular() {
				continue
			}
			items = append(items, Item{Src: src, Dst: dstRoot, Size: st.Size(), Skipped: skip, State: stateFor(skip), Modified: st.ModTime()})
			continue
		}
		merged := name == base && top.has(name)
		var mergedNames map[string]nameSet
		if merged {
			mergedNames = map[string]nameSet{}
		}
		err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if junk[d.Name()] {
				return nil
			}
			if !d.IsDir() && !d.Type().IsRegular() {
				return nil // symlinks, sockets, …
			}
			rel, _ := filepath.Rel(src, p)
			dst := dstRoot
			if rel != "." {
				dst = path.Join(dstRoot, filepath.ToSlash(rel))
			}
			it := Item{Src: p, Dst: dst, IsDir: d.IsDir(), State: Queued}
			if !d.IsDir() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				it.Size, it.Modified = info.Size(), info.ModTime()
			}
			if merged && rel != "." && !d.IsDir() {
				parent := path.Dir(dst)
				set, ok := mergedNames[parent]
				if !ok {
					set = remoteNames(parent)
					mergedNames[parent] = set
				}
				if set.has(d.Name()) {
					n, skipFile := resolve(d.Name(), set, spec.Conflict)
					it.Dst = path.Join(parent, n)
					it.Skipped, it.State = skipFile, stateFor(skipFile)
				}
				set.add(path.Base(it.Dst))
			}
			items = append(items, it)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func stateFor(skip bool) State {
	if skip {
		return Completed
	}
	return Queued
}
