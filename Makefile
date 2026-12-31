.PHONY: test test-go test-ui dev build bindings libusb release-local check-static icon

test: test-go test-ui

test-go:
	go test ./...

test-ui:
	cd frontend && npx vitest --run

dev:
	wails3 dev -config ./build/config.yml

bindings:
	wails3 generate bindings -clean=true -ts -i

build:
	wails3 build

ARCH ?= $(shell uname -m)
LIBUSB_PC := $(CURDIR)/build/libusb/$(ARCH)/lib/pkgconfig
APP := bin/TriDroid.app

libusb:
	./scripts/libusb-static.sh $(ARCH)

# A self-contained .app linked against a static libusb (nothing to install for users).
release-local: libusb
	PKG_CONFIG_PATH="$(LIBUSB_PC)" wails3 package
	$(MAKE) check-static

check-static:
	@if otool -L $(APP)/Contents/MacOS/TriDroid | grep -q libusb; then \
		echo "error: $(APP) still links a libusb dylib"; otool -L $(APP)/Contents/MacOS/TriDroid; exit 1; \
	else echo "ok: libusb is statically linked"; fi

# Re-render the app icon from build/icon-src (tiles.svg is the artwork; the .icon layers mirror it).
icon:
	swiftc -O build/icon-src/render.swift -o bin/render-icon
	bin/render-icon build/icon-src/tiles.svg build/appicon.png
	cd build && wails3 generate icons -input appicon.png -macfilename darwin/icons.icns \
		-windowsfilename windows/icon.ico -iconcomposerinput appicon.icon -macassetdir darwin
