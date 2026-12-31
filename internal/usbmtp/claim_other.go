//go:build !darwin

package usbmtp

// ReleaseClaimers is a no-op outside macOS.
func ReleaseClaimers() error { return nil }
