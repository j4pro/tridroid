# Benchmarks

Run with a phone unlocked and in **File transfer** mode:

```
go run ./cmd/tridroid-probe list
go run ./cmd/tridroid-probe -mb 512 -chunk 32 bench
```

| Date | Phone | Android | Port/cable | Push SendObject | Push edit-mode | Pull partial |
|------|-------|---------|------------|-----------------|----------------|--------------|
| 2026-12-31 | — | — | — | not run (no phone attached during development) | — | — |
