package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/tridroid/tridroid/internal/app"
	"github.com/tridroid/tridroid/internal/device"
	"github.com/tridroid/tridroid/internal/macos"
	"github.com/tridroid/tridroid/internal/transfer"
)

// SystemService exposes Mac integrations: dialogs, Finder, pasteboard and drag-out.
type SystemService struct {
	core    *app.Core
	devices *device.Manager
	window  *application.WebviewWindow

	nextToken atomic.Uint64
	mu        sync.Mutex
	drags     map[uint64]dragOut
	waiters   map[string][]func(transfer.Snapshot)
	hooked    sync.Once
}

type dragOut struct {
	dev     string
	storage uint32
	paths   []string
}

// ChooseFolder shows a folder picker and returns the chosen path ("" if canceled).
func (s *SystemService) ChooseFolder(title string) (string, error) {
	d := application.Get().Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true)
	if title != "" {
		d.SetTitle(title)
	}
	return d.PromptForSingleSelection()
}

// ChooseFiles shows a picker for files and folders to send to the phone.
func (s *SystemService) ChooseFiles() ([]string, error) {
	return application.Get().Dialog.OpenFile().CanChooseFiles(true).CanChooseDirectories(true).
		SetTitle("Choose files to send to your phone").PromptForMultipleSelection()
}

// Reveal shows a file in Finder.
func (s *SystemService) Reveal(p string) error {
	return exec.Command("/usr/bin/open", "-R", p).Start()
}

// OpenFolder opens a Mac folder in Finder.
func (s *SystemService) OpenFolder(p string) error {
	return exec.Command("/usr/bin/open", p).Start()
}

// PasteboardFiles returns files copied in Finder.
func (s *SystemService) PasteboardFiles() []string {
	files := application.InvokeSyncWithResult(macos.PasteboardFiles)
	if files == nil {
		return []string{}
	}
	return files
}

// StartDragOut begins dragging phone items out of the window. Dropping them in Finder downloads them
// there through the transfer queue.
func (s *SystemService) StartDragOut(dev string, storage uint32, paths []string) (bool, error) {
	fs, ok := s.devices.FS(dev)
	if !ok {
		return false, app.ErrNoDevice
	}
	items := make([]macos.DragItem, 0, len(paths))
	for _, p := range paths {
		e, err := fs.Stat(context.Background(), storage, p)
		if err != nil {
			return false, err
		}
		items = append(items, macos.DragItem{Name: e.Name, IsDir: e.IsDir})
	}
	token := s.nextToken.Add(1)
	s.mu.Lock()
	if s.drags == nil {
		s.drags = map[uint64]dragOut{}
	}
	s.drags[token] = dragOut{dev: dev, storage: storage, paths: paths}
	s.mu.Unlock()
	if s.window == nil {
		return false, errors.New("no window")
	}
	started := application.InvokeSyncWithResult(func() bool {
		return macos.StartDrag(s.window.NativeWindow(), token, items)
	})
	return started, nil
}

// fulfilPromise downloads one dragged item into the folder Finder chose.
func (s *SystemService) fulfilPromise(token uint64, index int, dst string, done func(error)) {
	s.hooked.Do(func() {
		s.core.Engine.OnFinished(func(snap transfer.Snapshot) {
			s.mu.Lock()
			ws := s.waiters[snap.ID]
			delete(s.waiters, snap.ID)
			s.mu.Unlock()
			for _, w := range ws {
				w(snap)
			}
		})
	})
	s.mu.Lock()
	d, ok := s.drags[token]
	s.mu.Unlock()
	if !ok || index < 0 || index >= len(d.paths) {
		done(errors.New("unknown drag"))
		return
	}
	src := d.paths[index]
	spec := transfer.JobSpec{DeviceID: d.dev, StorageID: d.storage, Direction: transfer.Download,
		Sources: []string{src}, DestDir: filepath.Dir(dst), Conflict: transfer.KeepBoth}
	s.mu.Lock()
	if s.waiters == nil {
		s.waiters = map[string][]func(transfer.Snapshot){}
	}
	s.mu.Unlock()
	id, err := app.NewTransferService(s.core).Download(spec)
	if err != nil {
		done(err)
		return
	}
	s.mu.Lock()
	s.waiters[id] = append(s.waiters[id], func(snap transfer.Snapshot) {
		if snap.State == transfer.Completed {
			done(nil)
		} else {
			done(errors.New(snap.Reason))
		}
	})
	s.mu.Unlock()
	// The job may have finished (or failed — failed jobs stay in Jobs) before the waiter was registered.
	finished := s.core.Engine.History()
	for _, j := range s.core.Engine.Jobs() {
		if j.State == transfer.Failed {
			finished = append(finished, j)
		}
	}
	for _, h := range finished {
		if h.ID == id {
			s.mu.Lock()
			ws := s.waiters[id]
			delete(s.waiters, id)
			s.mu.Unlock()
			for _, w := range ws {
				w(h)
			}
		}
	}
}
