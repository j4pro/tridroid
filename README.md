<p align="center">
  <img src="docs/images/banner.svg" alt="TriDroid — fast Android and Mac file transfer over USB" width="100%" />
</p>

<h2 align="center">A fast, native-feeling Mac app for moving files between your Android phone and your Mac — over a plain USB cable, with nothing to install on the phone.</h2>

<p align="center">
  <img alt="macOS 12+" src="https://img.shields.io/badge/macOS-12%2B-000000?style=for-the-badge&logo=apple&logoColor=white" />
  <img alt="Apple silicon and Intel" src="https://img.shields.io/badge/Apple_silicon_·_Intel-arm64_·_x86__64-555555?style=for-the-badge&logo=apple&logoColor=white" />
  <img alt="Android MTP" src="https://img.shields.io/badge/Android-MTP_over_USB-3DDC84?style=for-the-badge&logo=android&logoColor=white" />
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" />
  <img alt="Wails v3" src="https://img.shields.io/badge/Wails-v3.1-DF0000?style=for-the-badge" />
  <img alt="SolidJS 1.9" src="https://img.shields.io/badge/SolidJS-1.9-2C4F7C?style=for-the-badge&logo=solid&logoColor=white" />
  <img alt="libusb, statically linked" src="https://img.shields.io/badge/libusb-1.0.30_static-6E6E6E?style=for-the-badge" />
  <a href="LICENSE"><img alt="MIT licence" src="https://img.shields.io/badge/License-MIT-B4F05A?style=for-the-badge" /></a>
</p>

<p align="center">
  <a href="https://github.com/j4pro/tridroid/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/j4pro/tridroid/ci.yml?branch=main&style=flat-square&label=CI" /></a>
  <a href="https://github.com/j4pro/tridroid/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/j4pro/tridroid?style=flat-square&color=8B7CF6" /></a>
  <a href="https://www.conventionalcommits.org"><img alt="Conventional Commits" src="https://img.shields.io/badge/commits-conventional-FE5196?style=flat-square&logo=conventionalcommits&logoColor=white" /></a>
</p>

<h3 align="center">
  <a href="#%EF%B8%8F-download">Download</a> · <a href="#-features">Features</a> · <a href="#-screenshots">Screenshots</a> · <a href="#-speed">Speed</a> · <a href="#-architecture">Architecture</a> · <a href="#%EF%B8%8F-development">Development</a> · <a href="#-faq">FAQ</a>
</h3>

<br />

<img src="docs/images/home.png" alt="TriDroid's home screen: a connected OPPO phone with file counts by type, storage use and recent transfers" width="100%" />

---

## ✨ Features

<table>
<tr>
<td width="50%" valign="top">

### 🔌 Plug in and go

No companion app, no USB debugging, no developer settings. TriDroid speaks **MTP** — the same "File transfer" mode Android already has — with its own fast implementation in Go. Plug in, unlock, pick *File transfer*, and the phone appears. If something is in the way, the app says exactly what: *locked*, *charging only*, or *“OpenMTP” is using the phone*.

</td>
<td width="50%" valign="top">

### 🗂️ A real file manager for your phone

Browse folders in **list or grid view** with thumbnails, sort by name, size, kind or date, and search as you type. Rename inline, create folders, delete with confirmation, **Quick Look** with <kbd>Space</kbd>, and open files in their Mac app. Big folders stay smooth thanks to a virtualised list.

</td>
</tr>
<tr>
<td valign="top">

### 🖱️ Drag, drop, copy, paste

- **Drop Finder files** onto any phone folder to upload them;
- **drag phone files out** to Finder to download them;
- <kbd>⌘C</kbd> in Finder, <kbd>⌘V</kbd> in TriDroid uploads;
- <kbd>⌘X</kbd> / <kbd>⌘V</kbd> moves files around on the phone.

Name clashes get a clear choice: **Keep both**, **Replace** or **Skip**.

</td>
<td valign="top">

### ⏯️ A transfer queue you can trust

Every transfer shows **progress, speed and time left**. Pause, resume, cancel, retry and drag to reorder. Several transfers run at once, a **floating panel** pops up while they do, and big files resume **from the exact byte** after a pause, an unplug or even an app restart.

</td>
</tr>
<tr>
<td valign="top">

### 📊 Your phone at a glance

The home screen counts **photos, videos, music, documents, apps and archives** and how much space each takes. Click a card to see **every file of that kind from every folder**, newest first — no digging through `DCIM`, `Pictures` and `WhatsApp/Media` one by one.

</td>
<td valign="top">

### 🧾 History that lists every file

Finished transfers stay in **History** with each file, its size and where it went. One click shows a download in Finder or an upload in its phone folder. Optional notifications tell you when a long transfer is done.

</td>
</tr>
<tr>
<td valign="top">

### ⚡ Built for speed

Downloads use Android's 64-bit partial reads in **32 MiB chunks**; big uploads stream through Android's edit extension. Folders list in one round trip, and phones that refuse that get a per-property fallback instead of one request per file. On a USB 2.0 phone TriDroid runs **at the bus limit** (~40 MB/s).

</td>
<td valign="top">

### 🛡️ Careful with your data

Partial files are written to `.tridroid-part` and only renamed when complete, so you never get a half file with the real name. Handles from an old connection are never reused after a replug, *Replace* never touches a folder, and a silent phone times out instead of freezing the app.

</td>
</tr>
</table>

## 📸 Screenshots

<table>
<tr>
<td width="50%"><img src="docs/images/browse.png" alt="Browsing the phone's internal storage in list view" /><p align="center"><sub><b>Browse</b>: folders, sizes, kinds and dates, with upload and download a click away</sub></p></td>
<td width="50%"><img src="docs/images/music.png" alt="Every audio file on the phone in one list" /><p align="center"><sub><b>By type</b>: every audio file on the phone, from every folder, newest first</sub></p></td>
</tr>
<tr>
<td width="50%"><img src="docs/images/history.png" alt="Transfer history listing each file" /><p align="center"><sub><b>History</b>: every file of every transfer, and where it ended up</sub></p></td>
<td width="50%"><img src="docs/images/home-dark.png" alt="The home screen in dark mode" /><p align="center"><sub><b>Dark mode</b>: follows macOS, or pick Light or Dark yourself</sub></p></td>
</tr>
<tr>
<td width="50%"><img src="docs/images/connect.png" alt="Step-by-step connection help" /><p align="center"><sub><b>Connect</b>: plug in, unlock, choose “File transfer” — the app walks you through it</sub></p></td>
<td width="50%"><img src="docs/images/settings.png" alt="Settings" /><p align="center"><sub><b>Settings</b>: download folder, clash policy, parallel transfers and chunk size</sub></p></td>
</tr>
</table>

## ⬇️ Download

Grab the installer for your Mac from the **[latest release](https://github.com/j4pro/tridroid/releases/latest)**, open it and drag **TriDroid** into **Applications**:

| Your Mac | Download |
| --- | --- |
| **Apple silicon** — M1, M2, M3, M4 and later | `TriDroid-X.Y.Z-macos-arm64.dmg` |
| **Intel** | `TriDroid-X.Y.Z-macos-x86_64.dmg` |

Not sure which? Apple menu → **About This Mac**: *Chip: Apple M…* is Apple silicon, *Processor: Intel* is Intel. A `.zip` of each and `SHA256SUMS.txt` are attached too. libusb is built in, so there is nothing else to install.

> [!NOTE]
> Builds without a Developer ID signature are blocked the first time you open them. Right-click **TriDroid.app → Open**, or allow it under **System Settings → Privacy & Security**. From the terminal: `xattr -dr com.apple.quarantine /Applications/TriDroid.app`.

## 🚀 Quick start

1. **Plug in** your Android phone with a USB cable. A USB 3 cable and port can be up to 10× faster — if your phone supports USB 3.
2. **Unlock** it. Android hides its files while the screen is locked.
3. Pull down the notifications, tap the **USB** one (*Charging via USB*) and choose **File transfer** — on some phones it's called *File transfer / Android Auto*.

That's it: the phone appears in the sidebar. TriDroid briefly quits macOS's camera service (`ptpcamerad`, used by Photos and Image Capture), which grabs Android phones the moment they connect. You can turn that off in **Settings → Speed**.

### ⌨️ Keyboard

| Keys | In Browse |
| --- | --- |
| <kbd>↑</kbd> <kbd>↓</kbd> <kbd>←</kbd> <kbd>→</kbd>, <kbd>⇧</kbd> to extend | Move the selection |
| <kbd>Return</kbd> / <kbd>⌘↓</kbd> | Open a folder (Return renames a file) |
| <kbd>⌘↑</kbd> / <kbd>⌫</kbd>, <kbd>⌘[</kbd> <kbd>⌘]</kbd> | Enclosing folder, back, forward |
| <kbd>Space</kbd> | Quick Look |
| <kbd>F2</kbd> | Rename |
| <kbd>⌘C</kbd> <kbd>⌘X</kbd> <kbd>⌘V</kbd> | Copy, cut, paste (Finder files upload) |
| <kbd>⌘⌫</kbd> | Delete (asks first — it can't be undone) |
| <kbd>⌘⇧N</kbd> · <kbd>⌘A</kbd> · <kbd>⌘F</kbd> · <kbd>⌘R</kbd> | New folder · select all · search · refresh |

## 📈 Speed

Measured with the bundled probe (`go run ./cmd/tridroid-probe -mb 128 bench`) on an OPPO CPH2701:

| Link | Upload (whole file) | Upload (chunked edit mode) | Download (64-bit partial reads) |
| --- | --- | --- | --- |
| USB 2.0 | **37.7 MB/s** | **37.9 MB/s** | **42.8 MB/s** |

USB 2.0 tops out around 40 MB/s in practice, so that is the bus limit. More phones and USB 3 numbers are welcome in [`docs/benchmarks.md`](docs/benchmarks.md), which also lists the device quirks TriDroid works around.

## 🧱 Architecture

```mermaid
flowchart LR
  subgraph UI["frontend/ (SolidJS)"]
    V["views<br/>Home · Browse · By type · Transfers · Settings"] --> S["stores<br/>devices · browser · selection · transfers"]
  end
  S -- "generated bindings<br/>+ events" --> APP["internal/app<br/>Files · Transfers · Devices · Settings services"]
  APP --> ENG["internal/transfer<br/>planner · chunked engine · history"]
  APP --> DEV["internal/device<br/>hot-plug manager"]
  ENG --> FS["internal/phonefs<br/>paths over MTP handles"]
  DEV --> FS
  FS --> MTP["internal/mtp<br/>PTP/MTP protocol + Android extensions"]
  MTP --> USB["internal/usbmtp<br/>libusb transport"]
  USB --> P(["📱 Android phone"])
  MAC["internal/macos<br/>drag-out promises · pasteboard"] -.-> APP
```

| Path | What lives there |
| --- | --- |
| `main.go`, `system.go`, `thumbs.go` | Window, native file drop, drag-out to Finder, the `/thumb` endpoint |
| `internal/app` | Services the UI calls and the events it listens to |
| `internal/transfer` | Queue, planner (conflicts, folders), chunked executor, speed/ETA, persistence |
| `internal/device` | Finds phones, claims them, tracks *ready / locked / charging only / busy* |
| `internal/phonefs` | A path-based filesystem on top of MTP object handles, with a listing cache |
| `internal/mtp` | The protocol: containers, datasets, sessions, Android's partial-object and edit extensions |
| `internal/usbmtp` | libusb (gousb) transport, discovery and releasing macOS's camera service |
| `internal/macos` | Cocoa bits: file-promise drag-out and reading Finder's pasteboard |
| `cmd/tridroid-probe` | Command-line `list`, `ls` and `bench` for testing phones |
| `frontend/` | The SolidJS app: views, stores, components and design tokens |

## 🛠️ Development

**You need:** macOS 12+, Go 1.26+, Node 22+, the Xcode command-line tools and the Wails CLI.

```bash
git clone https://github.com/j4pro/tridroid.git
cd tridroid
brew install libusb pkg-config
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
(cd frontend && npm install)

make dev            # run with hot reload
make test           # Go (race detector) and UI tests
make build          # bin/TriDroid, linked to Homebrew's libusb
make release-local  # bin/TriDroid.app with libusb linked statically
make bindings       # regenerate TypeScript bindings after changing a Go service
make icon           # re-render the app icon from build/icon-src
```

Most of the app is tested without a phone: `internal/mtp/mtptest` is an in-memory fake phone that supports partial reads, edit mode, prop lists, a locked screen, unplugging mid-transfer and the quirks real phones have.

<details>
<summary><b>Testing with a real phone</b></summary>
<br />

Quit TriDroid first — only one app can hold the phone.

```bash
go run ./cmd/tridroid-probe list               # phones TriDroid can see
go run ./cmd/tridroid-probe ls /DCIM/Camera    # a folder, as TriDroid lists it
go run ./cmd/tridroid-probe -mb 512 bench      # upload/download speed (cleans up after itself)
```

To open the app on a particular screen (handy for screenshots and debugging):

```bash
TRIDROID_START='?view=category&cat=audio&storage=65537' ./bin/TriDroid.app/Contents/MacOS/TriDroid
```

</details>

## 🏷️ Releases

Releases are automatic ([`release.yml`](.github/workflows/release.yml)). On every push to `main`:

1. the [Conventional Commits](https://www.conventionalcommits.org) since the last `v*` tag pick the next [semantic version](https://semver.org): `fix:`/`perf:` → patch, `feat:` → minor, `feat!:` / `BREAKING CHANGE` → major. Pushes with only `docs:`, `chore:`, `ci:`… release nothing; the very first release is the version in `build/config.yml` (`1.0.0`);
2. TriDroid is built **natively on both kinds of Mac** — Apple silicon (`macos-latest`, for M1 and later) and Intel (`macos-15-intel`) — with the version stamped in, the tests run, and libusb compiled from a checksum-pinned source and linked statically;
3. if the `MACOS_CERT_P12` / `MACOS_CERT_PASSWORD` secrets exist the app is signed with a Developer ID, and with `AC_API_KEY`, `AC_API_KEY_ID` and `AC_API_ISSUER` it is notarised and stapled — those secrets only ever reach the signing steps;
4. a GitHub release `vX.Y.Z` is published with grouped notes, a **`.dmg` and a `.zip` for each chip** and `SHA256SUMS.txt`.

Every push and pull request also runs [`ci.yml`](.github/workflows/ci.yml) on both chips: `go vet`, the Go tests with the race detector, the UI tests, the versioning tests and a full packaged build (downloadable from the run for 7 days).

```bash
scripts/version.sh next     # what the next release would be
scripts/version.sh notes    # its release notes
make release-local package  # build this Mac's .dmg and .zip into dist/
```

## ❓ FAQ

<details>
<summary><b>Why no Wi-Fi or Bluetooth?</b></summary>
<br />

Version 1 deliberately needs nothing installed on the phone. Without a companion app, Android only offers file access over USB (MTP), and Bluetooth file transfer tops out at a few hundred KB/s. Wi-Fi may come later as an opt-in.

</details>

<details>
<summary><b>Why can't I copy files within the phone?</b></summary>
<br />

MTP has no server-side copy that Android implements. TriDroid supports **moving** on the phone (<kbd>⌘X</kbd> then <kbd>⌘V</kbd>) and copying between the phone and your Mac.

</details>

<details>
<summary><b>It says “USB 2.0” on every port of my Mac.</b></summary>
<br />

The speed is negotiated with the phone. Many phones only have a USB 2.0 port; TriDroid reads the phone's USB descriptor and only suggests a faster cable when the phone could actually use one. *System Information → USB* shows the same *Link Speed*.

</details>

<details>
<summary><b>It says another app is using the phone.</b></summary>
<br />

TriDroid names the app holding it when macOS tells it. Quit that app (Android File Transfer, OpenMTP, Image Capture…) and click **Try again**. If macOS's own camera service won't let go, unplug the phone and plug it back in.

</details>

## 🤝 Contributing

Bug reports, phone quirks, benchmarks and pull requests are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md). Write commit messages as [Conventional Commits](https://www.conventionalcommits.org) (`feat:`, `fix:`, `perf:` …), add a failing test before the fix, and run `make test` before opening a PR. For larger changes, please open an [issue](https://github.com/j4pro/tridroid/issues) first.

## 📄 License

Released under the [MIT License](LICENSE). © 2026 Junaid Javed.

TriDroid bundles [libusb](https://libusb.info) (LGPL-2.1, linked statically in release builds), and uses [Wails](https://wails.io), [SolidJS](https://www.solidjs.com), [gousb](https://github.com/google/gousb) and [Lucide](https://lucide.dev) icons.

## 👋 Author

<table>
<tr>
<td>
<b>Junaid Javed</b>: design & development<br />
<a href="https://github.com/j4pro"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-j4pro-181717?logo=github&logoColor=white" /></a>
<a href="mailto:jj123dev@gmail.com"><img alt="Email" src="https://img.shields.io/badge/Email-jj123dev%40gmail.com-EA4335?logo=gmail&logoColor=white" /></a>
</td>
</tr>
</table>

<div align="center">
<sub>If TriDroid saves you a trip through Android File Transfer, a ⭐ on the repo is the nicest thank-you.</sub>
</div>
