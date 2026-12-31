//go:build darwin

package usbmtp

import (
	"os/exec"
)

// claimers are macOS processes known to grab MTP/PTP devices as soon as they are plugged in.
var claimers = []string{"ptpcamerad", "PTPCamera", "Android File Transfer Agent"}

// ReleaseClaimers asks macOS daemons that hold the phone to let go. They are user-level agents that
// launchd restarts on demand; killing them only frees the USB interface. "No matching processes" is ignored.
func ReleaseClaimers() error {
	for _, name := range claimers {
		_ = exec.Command("/usr/bin/killall", name).Run()
	}
	return nil
}
