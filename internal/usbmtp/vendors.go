// Package usbmtp finds Android phones on USB and implements mtp.Transport with libusb.
package usbmtp

import "strings"

// androidVendors are USB vendor IDs of Android phone makers. It is only used to recognise a phone that
// is plugged in without an MTP interface ("Charging only" mode); MTP detection itself is by interface.
var androidVendors = map[uint16]string{
	0x18D1: "Google", 0x04E8: "Samsung", 0x2717: "Xiaomi", 0x22B8: "Motorola", 0x2A70: "OnePlus",
	0x12D1: "Huawei", 0x0BB4: "HTC", 0x1004: "LG", 0x0FCE: "Sony", 0x054C: "Sony",
	0x19D2: "ZTE", 0x17EF: "Lenovo", 0x2A45: "Meizu", 0x22D9: "OPPO", 0x2D95: "vivo",
	0x0B05: "ASUS", 0x1EBF: "Coolpad", 0x0E8D: "MediaTek", 0x05C6: "Qualcomm", 0x1BBB: "TCL/Alcatel",
	0x2AE5: "Fairphone", 0x0502: "Acer", 0x413C: "Dell", 0x0409: "NEC", 0x04DD: "Sharp",
	0x109B: "Hisense", 0x2207: "Rockchip", 0x1F3A: "Allwinner", 0x0414: "Gigabyte", 0x0E79: "Archos",
	0x2340: "Teleepoch", 0x2116: "KT Tech", 0x0482: "Kyocera", 0x10A9: "Pantech", 0x2257: "OTGV",
	0x1D4D: "Pegatron", 0x0471: "Philips", 0x091E: "Garmin-Asus", 0x24E3: "K-Touch", 0x2080: "Nook",
}

// IsAndroidVendor reports whether vid belongs to a known Android phone maker.
func IsAndroidVendor(vid uint16) bool {
	_, ok := androidVendors[vid]
	return ok
}

// IsMTPInterface reports whether an interface speaks MTP: the still-image class (6/1/1) or a
// vendor-specific interface whose string descriptor names it MTP, as Android uses.
func IsMTPInterface(class, subclass, protocol uint8, name string) bool {
	if class == 6 && subclass == 1 && protocol == 1 {
		return true
	}
	return class == 255 && strings.Contains(strings.ToUpper(name), "MTP")
}

// speedName maps libusb speed codes to a short label.
func speedName(libusbSpeed int) string {
	switch {
	case libusbSpeed >= 4:
		return "usb3"
	case libusbSpeed == 3:
		return "usb2"
	case libusbSpeed == 1 || libusbSpeed == 2:
		return "usb1"
	}
	return "unknown"
}
