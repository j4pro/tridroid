# Contributing to TriDroid

Thanks for helping! A few things keep the project healthy.

## Workflow

1. Fork, create a branch, and keep changes focused.
2. Write a failing test first, then the code that makes it pass.
   - `internal/mtp/mtptest` has an in-memory fake phone. It supports partial reads, edit mode,
     prop lists, locked state and unplugging. Almost everything above USB can be tested without
     hardware.
   - UI stores and components are tested with Vitest and `@solidjs/testing-library`.
3. Run `make test` (it runs `go test ./...` and the UI tests) and `go vet ./...` before opening a PR.
4. After changing an exported Go service method, regenerate the bindings with `make bindings` and
   commit them.

## Hardware testing

Phones differ a lot in how they implement MTP. If you have one, please run:

```sh
go run ./cmd/tridroid-probe list
go run ./cmd/tridroid-probe -mb 512 -chunk 32 bench
```

Then add a row to `docs/benchmarks.md` with the phone, Android version, cable and port.

## Style

- Go: `gofmt` and `go vet` clean, small packages, errors wrapped with context.
- UI copy: short and concrete. Tell people what to do ("Unlock your phone to continue"), not what
  went wrong internally.
- macOS only for now. Keep platform code behind `_darwin.go` files.
