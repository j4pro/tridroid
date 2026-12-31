//go:build !darwin

package usbmtp

// ReleaseClaimers is a no-op outside macOS.
func ReleaseClaimers() error { return nil }

// ExclusiveOwner is unknown outside macOS.
func ExclusiveOwner(string) string { return "" }

// IsSystemClaimer is always false outside macOS.
func IsSystemClaimer(string) bool { return false }
