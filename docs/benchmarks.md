# Benchmarks

Run with a phone unlocked and in **File transfer** mode (quit TriDroid first, since only one app can hold the phone):

```
go run ./cmd/tridroid-probe list
go run ./cmd/tridroid-probe ls /DCIM
go run ./cmd/tridroid-probe -mb 512 -chunk 32 bench
```

The bench writes `tridroid-bench*.bin` to the phone's root and deletes them afterwards.

| Date | Phone | Port/cable | Push SendObject | Push edit-mode (32 MiB) | Pull GetPartialObject64 (32 MiB) |
|------|-------|------------|-----------------|-------------------------|----------------------------------|
| 2026-12-31 | OPPO CPH2701 (ColorOS) | USB 2.0 link | 37.7 MB/s | 37.9 MB/s | 42.8 MB/s |

USB 2.0 tops out around 40 MB/s in practice, so these runs are at the bus limit. A USB 3 link is the next big step.

## Device quirks seen

- **OPPO CPH2701:** a depth-1 `GetObjectPropList` reply includes the folder itself as well as its
  children. phonefs drops it (see `TestList_IgnoresFolderEchoedInItsOwnPropList`).
- **OPPO CPH2701:** in photo folders, the all-properties form of `GetObjectPropList` fails with
  0xA801, but single-property requests work. phonefs then asks one property at a time: 6 round
  trips per folder instead of one per file (see `TestList_FallsBackToPerPropertyPropLists`).
