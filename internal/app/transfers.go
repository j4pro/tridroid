package app

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/tridroid/tridroid/internal/transfer"
)

// TransferService queues and controls transfers.
type TransferService struct{ c *Core }

// NewTransferService binds the service to a core.
func NewTransferService(c *Core) *TransferService { return &TransferService{c: c} }

func (t *TransferService) defaults(spec transfer.JobSpec, dir transfer.Direction) transfer.JobSpec {
	spec.Direction = dir
	st := t.c.Settings()
	if spec.Conflict == "" {
		spec.Conflict = transfer.Conflict(st.Conflict)
	}
	if dir == transfer.Download && spec.DestDir == "" {
		spec.DestDir = st.DownloadDir
	}
	if dir == transfer.Upload && spec.DestDir == "" {
		spec.DestDir = "/"
	}
	return spec
}

// Download copies phone items to a Mac folder (the default download folder when DestDir is empty).
func (t *TransferService) Download(spec transfer.JobSpec) (string, error) {
	spec = t.defaults(spec, transfer.Download)
	id, err := t.c.Engine.Enqueue(context.Background(), spec)
	return id, t.c.report(spec.DeviceID, err)
}

// Upload copies Mac files and folders to a phone folder.
func (t *TransferService) Upload(spec transfer.JobSpec) (string, error) {
	spec = t.defaults(spec, transfer.Upload)
	id, err := t.c.Engine.Enqueue(context.Background(), spec)
	return id, t.c.report(spec.DeviceID, err)
}

// Conflicts lists the source names that already exist in the destination folder.
func (t *TransferService) Conflicts(spec transfer.JobSpec) ([]string, error) {
	existing := map[string]bool{}
	switch spec.Direction {
	case transfer.Download:
		spec = t.defaults(spec, transfer.Download)
		ents, _ := os.ReadDir(spec.DestDir)
		for _, e := range ents {
			existing[strings.ToLower(e.Name())] = true
		}
	default:
		spec = t.defaults(spec, transfer.Upload)
		fs, err := t.c.fs(spec.DeviceID)
		if err != nil {
			return nil, err
		}
		es, err := fs.List(context.Background(), spec.StorageID, spec.DestDir)
		if err != nil {
			return []string{}, nil // destination does not exist yet
		}
		for _, e := range es {
			existing[strings.ToLower(e.Name)] = true
		}
	}
	out := []string{}
	for _, s := range spec.Sources {
		name := path.Base(filepath.ToSlash(s))
		if existing[strings.ToLower(name)] {
			out = append(out, name)
		}
	}
	return out, nil
}

func (t *TransferService) Pause(id string) error             { return t.c.Engine.Pause(id) }
func (t *TransferService) Resume(id string) error            { return t.c.Engine.Resume(id) }
func (t *TransferService) Cancel(id string) error            { return t.c.Engine.Cancel(id) }
func (t *TransferService) Retry(id string) error             { return t.c.Engine.Retry(id) }
func (t *TransferService) MoveTo(id string, index int) error { return t.c.Engine.MoveTo(id, index) }
func (t *TransferService) PauseAll()                         { t.c.Engine.PauseAll() }
func (t *TransferService) ResumeAll()                        { t.c.Engine.ResumeAll() }
func (t *TransferService) Jobs() []transfer.Snapshot         { return t.c.Engine.Jobs() }
func (t *TransferService) History() []transfer.Snapshot      { return t.c.Engine.History() }
func (t *TransferService) ClearHistory() error               { return t.c.Engine.ClearHistory() }
