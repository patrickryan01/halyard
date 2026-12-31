//go:build windows

package api

import (
	"syscall"
	"unsafe"
)

// platformLocale is the locale name Windows is set to for the person (en-US, es-MX), which has no environment variable of its own.
func platformLocale() string {
	p := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	buf := make([]uint16, 85)
	n, _, _ := p.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
