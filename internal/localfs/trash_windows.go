//go:build windows

package localfs

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperate = shell32.NewProc("SHFileOperationW")
)

type shFileOp struct {
	Hwnd                 windows.Handle
	Func                 uint32
	From, To             *uint16
	Flags                uint16
	AnyOperationsAborted int32
	NameMappings         uintptr
	ProgressTitle        *uint16
}

const (
	foDelete     = 0x3
	fofSilent    = 0x4
	fofNoConfirm = 0x10
	fofAllowUndo = 0x40
	fofNoErrorUI = 0x400
	driveFixed   = 3
)

// trash sends the file to the Recycle Bin. Only a fixed drive has one: a network or removable drive would delete for good, so it is refused.
func trash(p string) error {
	vol := filepath.VolumeName(p)
	if vol == "" || windows.GetDriveType(windows.StringToUTF16Ptr(vol+`\`)) != driveFixed {
		return ErrNoTrash
	}
	from, err := windows.UTF16FromString(p)
	if err != nil {
		return ErrBadName
	}
	from = append(from, 0) // the list ends with a second NUL
	op := shFileOp{Func: foDelete, From: &from[0], Flags: fofAllowUndo | fofNoConfirm | fofSilent | fofNoErrorUI}
	r, _, _ := procSHFileOperate.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 || op.AnyOperationsAborted != 0 {
		return ErrNoTrash
	}
	return nil
}
