package app

import "github.com/tridroid/tridroid/internal/phonefs"

// Event names sent to the UI.
const (
	EventDevicesChanged   = "devices:changed"
	EventTransfersChanged = "transfers:changed"
	EventFilesChanged     = "files:changed"
	EventScanProgress     = "scan:progress"
	EventHistoryChanged   = "history:changed"
)

// FilesChanged tells the UI to reload a folder.
type FilesChanged struct {
	Dev     string `json:"dev"`
	Storage uint32 `json:"storage"`
	Dir     string `json:"dir"`
}

// CategoryTotal is the count and size of one category.
type CategoryTotal struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

// ScanResult reports progress of a storage scan.
type ScanResult struct {
	Dev     string                             `json:"dev"`
	Storage uint32                             `json:"storage"`
	Done    bool                               `json:"done"`
	Files   int                                `json:"files"`
	Totals  map[phonefs.Category]CategoryTotal `json:"totals"`
	Error   string                             `json:"error,omitempty"`
}
