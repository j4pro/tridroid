package settings

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestSettings_DefaultsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(dir, "/Users/test")
	if err != nil {
		t.Fatal(err)
	}
	if s.Theme != "system" || s.Conflict != "keepBoth" || s.MaxActive != 3 || s.ChunkMiB != 32 || !s.ReleaseClaimers || !s.Notify {
		t.Fatalf("defaults %+v", s)
	}
	if s.DownloadDir != filepath.Join("/Users/test", "Downloads", "TriDroid") {
		t.Fatalf("download dir %q", s.DownloadDir)
	}
	s.Theme = "dark"
	s.Favorites = []Favorite{{Dev: "SER", Storage: 65537, Path: "/DCIM/Camera", Name: "Camera"}}
	if err := Save(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "/Users/test")
	if err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestSettings_Clamp(t *testing.T) {
	s := Defaults("/h")
	s.MaxActive, s.ChunkMiB, s.Theme, s.Conflict = 99, 1, "neon", "explode"
	c := s.Clamped()
	if c.MaxActive != 8 || c.ChunkMiB != 4 || c.Theme != "system" || c.Conflict != "keepBoth" {
		t.Fatalf("clamped %+v", c)
	}
	s.MaxActive, s.ChunkMiB = 0, 1000
	if c := s.Clamped(); c.MaxActive != 1 || c.ChunkMiB != 128 {
		t.Fatalf("clamped %+v", c)
	}
}
