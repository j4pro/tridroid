# TriDroid

Fast, open-source Android ⇄ Mac file transfer over USB. No phone app, no USB debugging: plug in,
unlock, and choose **File transfer**.

TriDroid is a native macOS app (Wails v3 + SolidJS) with its own MTP implementation in Go. It talks
to the phone directly over USB using large chunked reads and writes, so it is not limited by the
small-packet behaviour of older Android transfer tools.

## Features

- **Browse the phone** in list or grid view, with thumbnails, sorting, search and a category filter
  (photos, videos, music, documents, apps, archives).
- **Drag and drop both ways.** Drop Finder files onto a folder to upload; drag phone files out to
  Finder to download.
- **Copy and paste.** ⌘C in Finder then ⌘V in TriDroid uploads; ⌘X/⌘V moves files on the phone.
- **Manage files:** rename, delete, create folders, Quick Look (Space), open with the default app,
  and favourites in the sidebar.
- **Transfer queue** with progress bars, speed and time left, pause/resume, cancel, retry, and
  drag-to-reorder. It runs several transfers at once and resumes partly-finished files after a pause.
- **Home dashboard** shows storage use, what is on the phone by category, recent transfers and quick
  actions.
- **Clear setup help:** "unlock your phone", "set USB to File transfer", and a USB 2 warning when a
  faster cable would help.
- Light and dark themes, plus notifications when transfers finish.

## Phone setup

1. Connect the phone with a USB cable. A **USB 3** (SuperSpeed) cable and port can be up to 10× faster.
2. **Unlock** the phone. Android hides its files while the screen is locked.
3. Pull down the notification shade, tap the USB notification and choose **File transfer**.

TriDroid briefly quits macOS's camera helpers (`ptpcamerad`, Image Capture), because they grab Android
phones the moment they appear. You can switch this off in Settings.

## Build from source

Requirements: macOS 12+, Go 1.26+, Node 22+, Xcode command-line tools, and the Wails CLI.

```sh
git clone https://github.com/j4pro/tridroid.git
cd tridroid
brew install libusb pkg-config
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
cd frontend && npm install && cd ..

make dev            # run with hot reload
make test           # Go and UI tests
make build          # bin/TriDroid (links Homebrew's libusb)
make release-local  # bin/TriDroid.app with libusb linked statically; nothing to install
```

## Architecture

```
frontend/ (SolidJS)          stores · views · components; talks to Go through generated bindings
main.go, system.go           window, native file drop, drag-out promises, thumbnails endpoint
internal/app                 services exposed to the UI (files, transfers, devices, settings)
internal/transfer            queue, planner (conflicts, folders), chunked executor, rate/ETA, persistence
internal/device              hot-plug manager: claim, session, locked/charging-only/busy states
internal/phonefs             path-based filesystem over MTP object handles, with a listing cache
internal/mtp                 MTP/PTP protocol: containers, datasets, session ops, Android extensions
internal/usbmtp              libusb (gousb) transport and device discovery
internal/macos               Cocoa bits: file-promise drag-out, pasteboard
cmd/tridroid-probe           command-line device lister and throughput benchmark
```

Speed comes from four choices:

- Downloads use Android's `GetPartialObject64` in large chunks (32 MiB by default).
- Uploads stream big files through Android's edit-object extension in chunks, so they can pause and
  resume.
- A whole folder is listed in one `GetObjectPropList` round trip.
- USB transfers use large buffers instead of packet-sized ones.

## FAQ

**Why no Wi-Fi or Bluetooth?** Version 1 deliberately needs nothing installed on the phone. Over Wi-Fi
or Bluetooth that means MTP isn't available, and moving files fast would need a companion app.
Bluetooth file transfer tops out at a few hundred KB/s. Wi-Fi may come later as an opt-in.

**Why can't I copy files within the phone?** MTP has no server-side copy that Android implements, so
TriDroid supports *moving* (⌘X, ⌘V) on the phone, and copying between the phone and the Mac.

**It says "in use by another app".** Quit Android File Transfer, Image Capture, Photos or OpenMTP, then
click *Try again*.

## Author

TriDroid is made by **Junaid Javed** — [github.com/j4pro/tridroid](https://github.com/j4pro/tridroid).
Bug reports and pull requests are welcome on [GitHub Issues](https://github.com/j4pro/tridroid/issues).

## Licence

MIT © 2026 Junaid Javed. See [LICENSE](LICENSE).
