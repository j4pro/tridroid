package phonefs

import "testing"

func TestUniqueName(t *testing.T) {
	set := func(names ...string) func(string) bool {
		m := map[string]bool{}
		for _, n := range names {
			m[n] = true
		}
		return func(s string) bool { return m[s] }
	}
	cases := []struct {
		name   string
		exists func(string) bool
		want   string
	}{
		{"a.jpg", set(), "a.jpg"},
		{"a.jpg", set("a.jpg", "a (1).jpg"), "a (2).jpg"},
		{".bashrc", set(".bashrc"), ".bashrc (1)"},
		{"archive.tar.gz", set("archive.tar.gz"), "archive (1).tar.gz"},
		{"README", set("README"), "README (1)"},
		{"Ünï 📷.heic", set("Ünï 📷.heic"), "Ünï 📷 (1).heic"},
	}
	for _, c := range cases {
		if got := UniqueName(c.name, c.exists); got != c.want {
			t.Errorf("UniqueName(%q)=%q want %q", c.name, got, c.want)
		}
	}
}

func TestCategoryOf(t *testing.T) {
	cases := map[string]Category{
		"IMG.HEIC": CatImage, "x.mkv": CatVideo, "s.opus": CatAudio, "a.pdf": CatDocument,
		"b.apk": CatAPK, "c.7z": CatArchive, "noext": CatOther, "photo.JPG": CatImage, "d.docx": CatDocument,
	}
	for name, want := range cases {
		if got := CategoryOf(name, false); got != want {
			t.Errorf("CategoryOf(%q)=%q want %q", name, got, want)
		}
	}
	if CategoryOf("DCIM", true) != CatFolder {
		t.Error("dir should be folder")
	}
}
