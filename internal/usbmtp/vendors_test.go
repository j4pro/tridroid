package usbmtp

import "testing"

func TestIsMTPInterface(t *testing.T) {
	cases := []struct {
		class, sub, proto uint8
		name              string
		want              bool
	}{
		{6, 1, 1, "", true},
		{255, 255, 0, "MTP", true},
		{255, 255, 0, "mtp", true},
		{255, 66, 1, "ADB Interface", false},
		{8, 6, 80, "Mass Storage", false},
	}
	for _, c := range cases {
		if got := IsMTPInterface(c.class, c.sub, c.proto, c.name); got != c.want {
			t.Errorf("IsMTPInterface(%d,%d,%d,%q)=%v want %v", c.class, c.sub, c.proto, c.name, got, c.want)
		}
	}
}

func TestIsAndroidVendor(t *testing.T) {
	for _, v := range []uint16{0x18D1, 0x04E8, 0x2717, 0x22B8, 0x2A70} {
		if !IsAndroidVendor(v) {
			t.Errorf("vendor %#04x should be Android", v)
		}
	}
	if IsAndroidVendor(0x05AC) {
		t.Error("Apple is not an Android vendor")
	}
	if len(androidVendors) < 25 {
		t.Errorf("only %d vendors", len(androidVendors))
	}
}

func TestSpeedName(t *testing.T) {
	if speedName(3) != "usb2" || speedName(4) != "usb3" || speedName(5) != "usb3" || speedName(0) != "unknown" || speedName(2) != "usb1" {
		t.Fatal("speed names")
	}
}
