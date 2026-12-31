package usbmtp

import (
	"testing"
	"time"
)

// macOS 27's ptpcamerad ignores SIGTERM, so a plain killall "succeeds" while the daemon keeps the phone.
func TestRelease_EscalatesToKillWhenTermIsIgnored(t *testing.T) {
	alive := map[string]bool{"ptpcamerad": true, "PTPCamera": false}
	var sent []string
	p := procControl{
		running: func(n string) bool { return alive[n] },
		signal: func(n, sig string) {
			sent = append(sent, n+":"+sig)
			if sig == "KILL" {
				alive[n] = false // TERM is ignored, KILL is not
			}
		},
		sleep: func(time.Duration) {},
	}
	p.release([]string{"ptpcamerad", "PTPCamera"}, 300*time.Millisecond)
	if alive["ptpcamerad"] {
		t.Fatal("ptpcamerad still running")
	}
	want := []string{"ptpcamerad:TERM", "ptpcamerad:KILL"}
	if len(sent) != len(want) || sent[0] != want[0] || sent[1] != want[1] {
		t.Fatalf("signals %v, want %v (and nothing for processes that aren't running)", sent, want)
	}
}

func TestRelease_NoKillWhenTermWorks(t *testing.T) {
	alive := true
	var sent []string
	p := procControl{
		running: func(string) bool { return alive },
		signal:  func(n, sig string) { sent = append(sent, sig); alive = false },
		sleep:   func(time.Duration) {},
	}
	p.release([]string{"PTPCamera"}, 300*time.Millisecond)
	if len(sent) != 1 || sent[0] != "TERM" {
		t.Fatalf("signals %v", sent)
	}
}

const ioregSample = `+-o Root  <class IORegistryEntry, id 0x100000100, retain 26>
  +-o CPH2701@01100000  <class IOUSBHostDevice, id 0x10007fc39, registered, matched, active, busy 0 (43 ms), retain 30>
    | {
    |   "USB Serial Number" = "SKFU7XRKQCYTQSMF"
    |   "USB Product Name" = "CPH2701"
    | }
    +-o AppleUSBHostCompositeDevice  <class AppleUSBHostCompositeDevice>
    +-o MTP@0  <class IOUSBHostInterface>
      | {
      |   "bInterfaceClass" = 6
      |   "UsbExclusiveOwner" = "pid 4242, OpenMTP Helper"
      | }
  +-o Other@02100000  <class IOUSBHostDevice>
    | {
    |   "USB Serial Number" = "OTHER"
    | }
    +-o X@0  <class IOUSBHostInterface>
      | {
      |   "UsbExclusiveOwner" = "pid 1, launchd"
      | }
`

func TestExclusiveOwner_FindsTheProcessHoldingThisPhone(t *testing.T) {
	if got := exclusiveOwnerIn(ioregSample, "SKFU7XRKQCYTQSMF"); got != "OpenMTP Helper" {
		t.Fatalf("owner %q", got)
	}
	if got := exclusiveOwnerIn(ioregSample, "NOPE"); got != "" {
		t.Fatalf("owner for unknown phone %q", got)
	}
}

func TestIsClaimConflict(t *testing.T) {
	for msg, want := range map[string]bool{
		"failed to claim interface 0 on vid=22d9: libusb: bad access [code -3]":                                    true,
		"failed to claim interface 0: libusb: device or resource busy [code -6]":                                   true,
		"failed to claim config 1 of device vid=22d9: libusb: no device (it may have been disconnected) [code -4]": false,
	} {
		if got := isClaimConflict(errString(msg)); got != want {
			t.Errorf("%q: got %v", msg, got)
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }
