.PHONY: test test-go test-ui dev build bindings

test: test-go test-ui

test-go:
	go test ./...

test-ui:
	cd frontend && npx vitest --run

dev:
	wails3 dev -config ./build/config.yml

bindings:
	wails3 generate bindings -clean=true -ts

build:
	wails3 build
