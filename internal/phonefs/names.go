package phonefs

import (
	"fmt"
	"strings"
)

var doubleExts = []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"}

// splitExt splits a file name into base and extension. Dotfiles without another dot have no extension.
func splitExt(name string) (string, string) {
	lower := strings.ToLower(name)
	for _, de := range doubleExts {
		if strings.HasSuffix(lower, de) && len(name) > len(de) {
			return name[:len(name)-len(de)], name[len(name)-len(de):]
		}
	}
	i := strings.LastIndex(name, ".")
	if i <= 0 {
		return name, ""
	}
	return name[:i], name[i:]
}

// UniqueName returns name, or "base (n).ext" with the smallest n ≥ 1 for which exists is false.
func UniqueName(name string, exists func(string) bool) string {
	if !exists(name) {
		return name
	}
	base, ext := splitExt(name)
	for n := 1; ; n++ {
		c := fmt.Sprintf("%s (%d)%s", base, n, ext)
		if !exists(c) {
			return c
		}
	}
}
