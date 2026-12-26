//go:build windows

package defaultapp

import (
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	clsidAppAssocReg = windows.GUID{Data1: 0x591209C7, Data2: 0x767B, Data3: 0x42B2, Data4: [8]byte{0x9F, 0xBA, 0x44, 0xEE, 0x46, 0x15, 0xF2, 0xC7}}
	iidAppAssocReg   = windows.GUID{Data1: 0x4E530B0A, Data2: 0xE611, Data3: 0x4C77, Data4: [8]byte{0xA3, 0xAC, 0x90, 0x31, 0xD0, 0x22, 0x28, 0x1B}}
	ole32            = windows.NewLazySystemDLL("ole32.dll")
	procCoCreate     = ole32.NewProc("CoCreateInstance")
	procCoTaskFree   = ole32.NewProc("CoTaskMemFree")
)

// effectiveDefaults asks Windows which program opens each file ending, through IApplicationAssociationRegistration::QueryCurrentDefault
// with AT_FILEEXTENSION and AL_EFFECTIVE (Microsoft Learn, "Windows app defaults platform": apps can query which app is the default for
// a given type). It returns the ProgID per ending, in the order asked; an ending Windows has no answer for is "".
func effectiveDefaults(exts []string) []string {
	out := make([]string, len(exts))
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	var obj unsafe.Pointer
	const clsctxInproc = 0x1
	hr, _, _ := procCoCreate.Call(uintptr(unsafe.Pointer(&clsidAppAssocReg)), 0, clsctxInproc, uintptr(unsafe.Pointer(&iidAppAssocReg)), uintptr(unsafe.Pointer(&obj)))
	if hr != 0 || obj == nil {
		return out
	}
	vtbl := *(**[8]uintptr)(obj)
	defer syscall.SyscallN(vtbl[2], uintptr(obj)) // IUnknown::Release
	const atFileExtension, alEffective = 0, 1
	for i, e := range exts {
		q, err := windows.UTF16PtrFromString("." + e)
		if err != nil {
			continue
		}
		var p *uint16
		// vtable slot 3 is QueryCurrentDefault, the first method after IUnknown
		r, _, _ := syscall.SyscallN(vtbl[3], uintptr(obj), uintptr(unsafe.Pointer(q)), atFileExtension, alEffective, uintptr(unsafe.Pointer(&p)))
		if r == 0 && p != nil {
			out[i] = windows.UTF16PtrToString(p)
			procCoTaskFree.Call(uintptr(unsafe.Pointer(p)))
		}
	}
	return out
}
