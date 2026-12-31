//go:build darwin

// Package macos holds the small native pieces Wails does not provide: dragging phone files out to
// Finder as file promises and reading files copied in Finder.
package macos

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=12.0
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#include <stdlib.h>
#include "macos.h"
*/
import "C"

import (
	"strings"
	"sync"
	"unsafe"
)

// DragItem is one file or folder being dragged out.
type DragItem struct {
	Name  string
	IsDir bool
}

// PromiseHandler is called (on a background thread) when Finder wants item index of drag token written
// to dst. It must call done exactly once, with nil on success.
type PromiseHandler func(token uint64, index int, dst string, done func(error))

var (
	mu      sync.Mutex
	handler PromiseHandler
)

// SetPromiseHandler installs the function that fulfils file promises.
func SetPromiseHandler(h PromiseHandler) {
	mu.Lock()
	handler = h
	mu.Unlock()
}

// StartDrag begins a native drag from window (an NSWindow pointer). Call it on the main thread while the
// mouse button is down.
func StartDrag(window unsafe.Pointer, token uint64, items []DragItem) bool {
	n := len(items)
	if n == 0 || window == nil {
		return false
	}
	names := C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof(uintptr(0))))
	dirs := C.malloc(C.size_t(n))
	defer C.free(names)
	defer C.free(dirs)
	nameSlice := unsafe.Slice((**C.char)(names), n)
	dirSlice := unsafe.Slice((*C.bool)(dirs), n)
	for i, it := range items {
		nameSlice[i] = C.CString(it.Name)
		dirSlice[i] = C.bool(it.IsDir)
	}
	defer func() {
		for i := range items {
			C.free(unsafe.Pointer(nameSlice[i]))
		}
	}()
	return bool(C.tdStartDrag(window, C.ulonglong(token), (**C.char)(names), (*C.bool)(dirs), C.int(n)))
}

//export goPromiseWrite
func goPromiseWrite(token C.ulonglong, index C.int, dst *C.char, promiseID C.longlong) {
	mu.Lock()
	h := handler
	mu.Unlock()
	path := C.GoString(dst)
	pid := int64(promiseID)
	var once sync.Once
	done := func(err error) {
		once.Do(func() {
			if err == nil {
				C.tdPromiseDone(C.longlong(pid), nil)
				return
			}
			msg := C.CString(err.Error())
			C.tdPromiseDone(C.longlong(pid), msg)
			C.free(unsafe.Pointer(msg))
		})
	}
	if h == nil {
		done(errNoHandler)
		return
	}
	go h(uint64(token), int(index), path, done)
}

// PasteboardFiles returns the file paths currently copied in Finder.
func PasteboardFiles() []string {
	c := C.tdPasteboardFiles()
	if c == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(c))
	s := C.GoString(c)
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
