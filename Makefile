.PHONY: test test-go test-ui dev build bindings libusb release-local check-static icon package version-test

test: test-go test-ui version-test

# The Go binary embeds frontend/dist, so it must exist before vet/test on a fresh checkout.
frontend/dist/index.html:
	cd frontend && npm run build

test-go: frontend/dist/index.html
	go test -race ./...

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

VERSION ?= $(shell scripts/version.sh next 2>/dev/null || echo dev)
DIST := dist/TriDroid-$(VERSION)-macos-$(ARCH)

# Turn the built (and, in CI, signed) bin/TriDroid.app into a .dmg and a .zip for this Mac's chip.
package:
	@lipo -archs $(APP)/Contents/MacOS/TriDroid | grep -qx $(ARCH) || { echo "error: $(APP) is not built for $(ARCH)"; exit 1; }
	mkdir -p dist
	wails3 task darwin:create:dmg
	mv bin/TriDroid.dmg $(DIST).dmg
	ditto -c -k --keepParent $(APP) $(DIST).zip
	@ls -la $(DIST).dmg $(DIST).zip

version-test:
	scripts/version_test.sh
