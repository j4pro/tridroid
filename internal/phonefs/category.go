package phonefs

import (
	"path"
	"strings"
)

// Category groups files for the dashboard and icons.
type Category string

const (
	CatImage    Category = "image"
	CatVideo    Category = "video"
	CatAudio    Category = "audio"
	CatDocument Category = "document"
	CatAPK      Category = "apk"
	CatArchive  Category = "archive"
	CatOther    Category = "other"
	CatFolder   Category = "folder"
)

var extCategory = map[string]Category{}

func init() {
	add := func(c Category, exts ...string) {
		for _, e := range exts {
			extCategory[e] = c
		}
	}
	add(CatImage, ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".bmp", ".tif", ".tiff", ".dng", ".raw", ".svg", ".avif")
	add(CatVideo, ".mp4", ".mkv", ".mov", ".avi", ".webm", ".3gp", ".m4v", ".wmv", ".flv", ".ts")
	add(CatAudio, ".mp3", ".m4a", ".aac", ".flac", ".wav", ".ogg", ".opus", ".amr", ".wma", ".mid", ".midi")
	add(CatDocument, ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".odt", ".ods", ".odp", ".txt", ".md", ".rtf", ".csv", ".epub", ".pages", ".numbers", ".key", ".json", ".xml", ".html")
	add(CatAPK, ".apk", ".apks", ".xapk", ".aab")
	add(CatArchive, ".zip", ".rar", ".7z", ".tar", ".gz", ".bz2", ".xz", ".zst", ".tgz")
}

// CategoryOf classifies a file by extension.
func CategoryOf(name string, isDir bool) Category {
	if isDir {
		return CatFolder
	}
	if c, ok := extCategory[strings.ToLower(path.Ext(name))]; ok {
		return c
	}
	return CatOther
}
