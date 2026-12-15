//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

const (
	stdOutputHandle uintptr = 0xFFFFFFF5 // STD_OUTPUT_HANDLE (-11)
	stdErrorHandle  uintptr = 0xFFFFFFF4 // STD_ERROR_HANDLE (-12)
	utf8CodePage    uintptr = 65001
)

func initConsole() func() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleOutputCP := kernel32.NewProc("GetConsoleOutputCP")
	procGetStdHandle := kernel32.NewProc("GetStdHandle")
	procGetConsoleMode := kernel32.NewProc("GetConsoleMode")
	procSetConsoleOutputCP := kernel32.NewProc("SetConsoleOutputCP")

	for _, proc := range []*syscall.LazyProc{
		procGetConsoleOutputCP,
		procGetStdHandle,
		procGetConsoleMode,
		procSetConsoleOutputCP,
	} {
		if proc.Find() != nil {
			return func() {}
		}
	}

	isConsole := func(stdHandle uintptr) bool {
		h, _, _ := procGetStdHandle.Call(stdHandle)
		if h == 0 || h == ^uintptr(0) {
			return false
		}
		var mode uint32
		r1, _, _ := procGetConsoleMode.Call(h, uintptr(unsafe.Pointer(&mode)))
		return r1 != 0
	}

	if !isConsole(stdOutputHandle) && !isConsole(stdErrorHandle) {
		return func() {}
	}

	origCP, _, _ := procGetConsoleOutputCP.Call()
	if origCP == 0 {
		return func() {}
	}
	if origCP == utf8CodePage {
		return func() {}
	}

	r1, _, _ := procSetConsoleOutputCP.Call(utf8CodePage)
	if r1 == 0 {
		return func() {}
	}
	return func() {
		_, _, _ = procSetConsoleOutputCP.Call(origCP)
	}
}
