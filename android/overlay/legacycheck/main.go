// Command legacycheck runs a program under the seccomp rule Android applies on x86_64: the legacy system calls (open, stat, lstat, access, unlink, rename and friends)
// kill the process. Build the phone core test with CGO_ENABLED=0 and run it here:  legacycheck ./mobile.test -test.run TestCore -test.v
//go:build linux && amd64

package main

import (
	"os"
	"syscall"
	"unsafe"
)

type sockFilter struct {
	Code uint16
	Jt   uint8
	Jf   uint8
	K    uint32
}
type sockFprog struct {
	Len    uint16
	Filter *sockFilter
}

func main() {
	f := []sockFilter{{0x20, 0, 0, 0}}
	for _, nr := range []uint32{2, 4, 6, 21, 22, 33, 82, 83, 84, 86, 87, 88, 89, 90, 92, 94} {
		f = append(f, sockFilter{0x15, 0, 1, nr}, sockFilter{0x06, 0, 0, 0x00030000}) // jeq nr -> trap, else next
	}
	f = append(f, sockFilter{0x06, 0, 0, 0x7fff0000})
	p := sockFprog{Len: uint16(len(f)), Filter: &f[0]}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, 38, 1, 0, 0, 0, 0); e != 0 {
		panic(e)
	}
	if _, _, e := syscall.RawSyscall(317, 1, 0, uintptr(unsafe.Pointer(&p))); e != 0 {
		panic(e)
	}
	panic(syscall.Exec(os.Args[1], os.Args[1:], os.Environ()))
}
