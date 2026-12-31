// Package transfer runs the queue of downloads and uploads between the Mac and phones.
package transfer

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"time"

	"github.com/tridroid/tridroid/internal/phonefs"
)

// Direction of a job.
type Direction string

const (
	Download Direction = "download" // phone → Mac
	Upload   Direction = "upload"   // Mac → phone
)

// State of a job or item.
type State string

const (
	Queued    State = "queued"
	Running   State = "running"
	Paused    State = "paused"
	Completed State = "completed"
	Failed    State = "failed"
	Canceled  State = "canceled"
)

// Conflict policy when a destination name exists.
type Conflict string

const (
	KeepBoth Conflict = "keepBoth"
	Replace  Conflict = "replace"
	Skip     Conflict = "skip"
)

// JobSpec is what the UI asks for.
type JobSpec struct {
	DeviceID  string    `json:"deviceId"`
	StorageID uint32    `json:"storageId"`
	Direction Direction `json:"direction"`
	Sources   []string  `json:"sources"`
	DestDir   string    `json:"destDir"`
	Conflict  Conflict  `json:"conflict"`
}

// Item is one file or folder of a job.
type Item struct {
	Src      string    `json:"src"`
	Dst      string    `json:"dst"`
	Size     int64     `json:"size"`
	Done     int64     `json:"done"`
	IsDir    bool      `json:"isDir"`
	State    State     `json:"state"`
	Handle   uint32    `json:"handle"` // remote handle: the source for downloads, the created object for uploads
	Skipped  bool      `json:"skipped"`
	Modified time.Time `json:"modified"`
}

// Job is a queued transfer.
type Job struct {
	ID         string     `json:"id"`
	Spec       JobSpec    `json:"spec"`
	Title      string     `json:"title"`
	State      State      `json:"state"`
	Reason     string     `json:"reason"`
	Items      []Item     `json:"items"`
	Cursor     int        `json:"cursor"`
	BytesTotal int64      `json:"bytesTotal"`
	BytesDone  int64      `json:"bytesDone"`
	FilesTotal int        `json:"filesTotal"`
	FilesDone  int        `json:"filesDone"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Snapshot is a job as the UI sees it (items omitted).
type Snapshot struct {
	ID         string     `json:"id"`
	Spec       JobSpec    `json:"spec"`
	Title      string     `json:"title"`
	State      State      `json:"state"`
	Reason     string     `json:"reason"`
	BytesTotal int64      `json:"bytesTotal"`
	BytesDone  int64      `json:"bytesDone"`
	FilesTotal int        `json:"filesTotal"`
	FilesDone  int        `json:"filesDone"`
	CreatedAt  time.Time  `json:"createdAt"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	SpeedBps   float64    `json:"speedBps"`
	ETASeconds int64      `json:"etaSeconds"`
	Current    string     `json:"current"`
	// Files lists what a finished job moved; only History snapshots carry it.
	Files []FileRecord `json:"files,omitempty"`
}

// FileRecord is one file of a finished transfer.
type FileRecord struct {
	Name    string `json:"name"`
	Path    string `json:"path"` // where it ended up: a Mac path for downloads, a phone path for uploads
	Size    int64  `json:"size"`
	State   State  `json:"state"`
	Skipped bool   `json:"skipped"`
}

// maxHistoryFiles caps the per-job file list kept in history.
const maxHistoryFiles = 5000

// Remote is the read side of a phone filesystem used for planning.
type Remote interface {
	Stat(ctx context.Context, storage uint32, p string) (phonefs.Entry, error)
	List(ctx context.Context, storage uint32, dir string) ([]phonefs.Entry, error)
	Walk(ctx context.Context, storage uint32, root string, fn func(phonefs.Entry) error) error
}

// Title names a job after its first source.
func Title(sources []string) string {
	if len(sources) == 0 {
		return "Transfer"
	}
	name := path.Base(filepath.ToSlash(sources[0]))
	if len(sources) == 1 {
		return name
	}
	return fmt.Sprintf("%s and %d more", name, len(sources)-1)
}

// recount recomputes the totals from items.
func (j *Job) recount() {
	j.BytesTotal, j.BytesDone, j.FilesTotal, j.FilesDone = 0, 0, 0, 0
	for _, it := range j.Items {
		if it.IsDir || it.Skipped {
			continue
		}
		j.FilesTotal++
		j.BytesTotal += it.Size
		j.BytesDone += it.Done
		if it.State == Completed {
			j.FilesDone++
		}
	}
}
