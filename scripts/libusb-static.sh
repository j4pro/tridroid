#!/usr/bin/env bash
# Builds libusb as a static library so release builds of TriDroid need nothing installed.
#
#   scripts/libusb-static.sh [arm64|x86_64]    (default: this Mac's architecture)
#
# Output: build/libusb/<arch>/{lib/libusb-1.0.a, include/libusb-1.0/libusb.h, lib/pkgconfig/libusb-1.0.pc}
# Use it with:
#   export PKG_CONFIG_PATH="$PWD/build/libusb/<arch>/lib/pkgconfig"
#   export CGO_LDFLAGS="-framework IOKit -framework CoreFoundation -framework Security"
set -euo pipefail

VERSION=1.0.30
SHA256=fea36f34f9156400209595e300840767ab1a385ede1dc7ee893015aea9c6dbaf
ARCH="${1:-$(uname -m)}"
case "$ARCH" in
  arm64) HOST=aarch64-apple-darwin ;;
  x86_64|amd64) ARCH=x86_64; HOST=x86_64-apple-darwin ;;
  *) echo "unsupported architecture: $ARCH" >&2; exit 1 ;;
esac
MIN_MACOS=12.0

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PREFIX="$ROOT/build/libusb/$ARCH"
WORK="$ROOT/build/libusb/src"
TARBALL="$WORK/libusb-$VERSION.tar.bz2"

if [[ -f "$PREFIX/lib/libusb-1.0.a" ]]; then
  echo "libusb $VERSION ($ARCH) already built in $PREFIX"
  exit 0
fi

mkdir -p "$WORK"
if [[ ! -f "$TARBALL" ]]; then
  curl -fsSL -o "$TARBALL" "https://github.com/libusb/libusb/releases/download/v$VERSION/libusb-$VERSION.tar.bz2"
fi
echo "$SHA256  $TARBALL" | shasum -a 256 -c -

SRC="$WORK/libusb-$VERSION-$ARCH"
rm -rf "$SRC"
mkdir -p "$SRC"
tar -xjf "$TARBALL" -C "$SRC" --strip-components 1

cd "$SRC"
export CFLAGS="-arch $ARCH -mmacosx-version-min=$MIN_MACOS -O2"
export LDFLAGS="-arch $ARCH -mmacosx-version-min=$MIN_MACOS"
./configure --prefix="$PREFIX" --host="$HOST" --enable-static --disable-shared --disable-dependency-tracking --quiet
make -j"$(sysctl -n hw.ncpu)" --quiet
make install --quiet

# Keep only the static archive so the linker cannot pick a dylib.
rm -f "$PREFIX"/lib/*.dylib "$PREFIX"/lib/*.la
echo "built $PREFIX/lib/libusb-1.0.a"
lipo -info "$PREFIX/lib/libusb-1.0.a"
