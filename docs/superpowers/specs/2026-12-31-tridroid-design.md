# TriDroid — Design

**Date:** 2026-12-31 · **Status:** approved (user opted out of further questions; remaining calls are the builder's, marked *[call]*)

## Intent

TriDroid is an open-source macOS app for moving files between a Mac and an Android phone, in both directions,
as fast as the phone allows. It replaces Android File Transfer / OpenMTP / MacDroid with a modern file-manager UI:
browse the phone, drag and drop, copy/paste, rename, delete, and a transfer queue with progress, pause/resume
and many jobs at once. **Speed is the primary goal.**

## Decided by the user

- Desktop app for macOS, built with **Wails v3** (v3.1.0) and **SolidJS** for the UI. Open source.
- **Nothing installed on the phone, no USB debugging.** Transport is **USB MTP** ("File transfer" mode) only.
- Wi-Fi, Bluetooth, companion app, ADB: **not in v1** (non-goals).
- Feature scope (as played back and accepted):
  - Connect: auto-detect, reclaim from `ptpcamerad`, prompt to unlock / choose "File transfer", per-storage
    (internal, SD) used/free space, USB 2.0 cable warning.
  - Browse: list + grid, thumbnails, sort, breadcrumbs, search in current folder, Quick Look preview, favourites,
    home dashboard with category totals (Photos, Videos, Music, Documents, APKs, Archives) from a background scan.
  - File ops: drag/drop to and from Finder, ⌘C/⌘V, rename, delete (permanent → always confirm), new folder,
    move within phone.
  - Transfers: per-file + overall progress, speed, ETA, pause/resume/cancel/retry, many queued jobs, reorder,
    resume after unplug, conflict choice (skip / replace / keep both), size verification, history, macOS
    notification when a job finishes.
  - Speed engine: large USB bulk transfers with several in flight, Android 64-bit partial-object ops (resume, >4 GB),
    small-file batching, enumerating ahead so there is no idle time between files.
- UI taste: clean, airy card dashboard with sidebar and right-hand storage/transfer panel (like the reference),
  but **not** its colours or layout.

## Goals / non-goals / anti-goals

- **Goal:** saturate what the phone's MTP stack can deliver (target ≥ 35 MB/s sustained on USB 3 for large files;
  near-zero gap between small files).
- **Goal:** never lose or corrupt data; interrupted transfers resume from where they stopped.
- **Non-goals (v1):** wireless, Bluetooth, companion app, ADB, Finder volume mount, Windows/Linux builds, iOS.
- **Anti-goals:** a UI that blocks while a transfer runs; silent overwrites; partial files left looking complete;
  requiring the user to install Homebrew/libusb.

## Constraints

- MTP allows one operation at a time per device. "Concurrent transfers" are therefore jobs whose chunks are
  interleaved on one wire; different phones run truly in parallel.
- macOS has no MTP support; `ptpcamerad` (and Google's "Android File Transfer Agent") grab the device on plug-in.
- MTP delete has no trash.
- Android's MTP service reports zero storages while the phone is locked.

## Approaches considered (MTP layer)

1. **Go MTP engine on libusb via `github.com/google/gousb` (chosen *[call]*).** One language with the Wails backend,
   protocol fully under our control (chunking, pipelining, Android extensions), testable against an in-memory
   fake device. libusb is linked statically in release builds so users install nothing.
2. Rust `mtp-rs` sidecar process: mature-ish, no libusb, but adds a second toolchain and an IPC hop for every byte.
3. Raw IOKit `IOUSBHost` via cgo/Objective-C: no libusb at all, but much more native code and harder to test.

## Architecture *[call]*

```
SolidJS UI ──(Wails v3 bindings + events)──► app services (Go)
                                               ├─ device.Manager   (poll USB, open sessions, states)
                                               ├─ phonefs.FS       (path API over MTP handles, caching)
                                               ├─ transfer.Engine  (queue, chunk scheduler, persistence)
                                               ├─ thumbs           (GetThumb → LRU → asset route)
                                               └─ macos (cgo)      (drag-out file promises, pasteboard, Quick Look)
                                         mtp.Session ── mtp.Transport ── usbmtp (gousb/libusb)
```

- **Chunked everything.** Downloads use `GetPartialObject64` (0x95C1) in 32 MiB chunks; uploads use Android's
  edit extension (`BeginEditObject` 0x95C4, `SendPartialObject` 0x95C2, `TruncateObject` 0x95C3, `EndEditObject`
  0x95C5) after creating an empty object. Pause takes effect at a chunk boundary, browsing interleaves between
  chunks, and resume is exact. If the device lacks the extension, uploads fall back to a single `SendObject`
  (pausable only between files).
- **Fast listing.** `GetObjectPropList` (depth 1) lists a folder in one round-trip; falls back to
  `GetObjectHandles` + `GetObjectInfo`.
- **Bulk I/O.** gousb `NewStream` with 4 × 1 MiB transfers in flight on both endpoints.
- **Persistence.** Queue and history in `~/Library/Application Support/TriDroid/` (JSON). Partial downloads go to
  `<name>.tridroid-part` and are renamed on completion. Jobs are bound to the phone's USB serial and resume when it
  reconnects.
- **Defaults *[call]*:** 3 active jobs per device, conflict policy "keep both", downloads to `~/Downloads/TriDroid`.

## Visual direction *[call]*

Own palette: ink-graphite sidebar, warm off-white canvas, **electric-lime accent (#B4F05A) on graphite** for
primary actions and progress, with soft violet (#8B7CF6) and amber (#F5A524) for category accents. Light and dark
themes. SF Pro (system font), Lucide icons, 14–16 px radius cards, generous whitespace. Layout: left sidebar
(device + storages, Browse, Favourites, Transfers, Settings), centre content, right panel (storage gauge +
live transfers).

## Left to the builder

Exact component styling, the Android vendor-ID list, chunk-size tuning after measuring on hardware, release
signing/notarisation details.
