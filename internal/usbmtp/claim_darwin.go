//go:build darwin

package usbmtp

import (
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// claimers are macOS processes known to grab MTP/PTP devices as soon as they are plugged in.
var claimers = []string{"ptpcamerad", "PTPCamera", "Android File Transfer Agent"}

// releaseGrace is how long a claimer gets to quit politely before it is killed.
const releaseGrace = 400 * time.Millisecond

type procControl struct {
	running func(name string) bool
	signal  func(name, sig string)
	sleep   func(time.Duration)
}

var system = procControl{
	running: func(name string) bool { return exec.Command("/usr/bin/pgrep", "-x", name).Run() == nil },
	signal:  func(name, sig string) { _ = exec.Command("/usr/bin/killall", "-"+sig, name).Run() },
	sleep:   time.Sleep,
}

// release asks each running claimer to quit and kills the ones that ignore it (macOS 27's
// ptpcamerad ignores SIGTERM). They are per-user agents that launchd restarts on demand; quitting
// them only frees the phone's USB interface.
func (p procControl) release(names []string, grace time.Duration) {
	var stubborn []string
	for _, n := range names {
		if p.running(n) {
			p.signal(n, "TERM")
			stubborn = append(stubborn, n)
		}
	}
	const step = 50 * time.Millisecond
	for waited := time.Duration(0); len(stubborn) > 0 && waited < grace; waited += step {
		p.sleep(step)
		still := stubborn[:0]
		for _, n := range stubborn {
			if p.running(n) {
				still = append(still, n)
			}
		}
		stubborn = still
	}
	for _, n := range stubborn {
		p.signal(n, "KILL")
	}
}

// ReleaseClaimers makes macOS daemons that hold the phone let go.
func ReleaseClaimers() error {
	system.release(claimers, releaseGrace)
	return nil
}

var ownerRe = regexp.MustCompile(`"UsbExclusiveOwner" = "pid \d+, (.+)"`)

// ExclusiveOwner names the process holding the phone with this serial number, or "" if none/unknown.
func ExclusiveOwner(serial string) string {
	if serial == "" {
		return ""
	}
	out, err := exec.Command("/usr/sbin/ioreg", "-l", "-w0", "-r", "-c", "IOUSBHostDevice").Output()
	if err != nil {
		return ""
	}
	return exclusiveOwnerIn(string(out), serial)
}

// exclusiveOwnerIn scans ioreg output device by device (a device starts at a "+-o" line of the
// shallowest depth) and returns the exclusive owner inside the one with this serial.
func exclusiveOwnerIn(out, serial string) string {
	devIndent := -1
	inDevice, match := false, false
	owner := ""
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "+-o "); i >= 0 && strings.Contains(line, "IOUSBHostDevice") {
			if devIndent < 0 || i <= devIndent {
				if match && owner != "" {
					return owner
				}
				devIndent, inDevice, match, owner = i, true, false, ""
				continue
			}
		}
		if !inDevice {
			continue
		}
		if strings.Contains(line, `"USB Serial Number" = "`+serial+`"`) {
			match = true
		}
		if m := ownerRe.FindStringSubmatch(line); m != nil && owner == "" {
			owner = m[1]
		}
	}
	if match {
		return owner
	}
	return ""
}

// IsSystemClaimer reports whether name is one of the macOS daemons TriDroid releases itself.
func IsSystemClaimer(name string) bool {
	for _, c := range claimers {
		if strings.EqualFold(c, name) {
			return true
		}
	}
	return false
}
