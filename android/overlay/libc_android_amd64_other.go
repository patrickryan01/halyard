//go:build !((android || halyardlegacy) && amd64)

package libc

import "golang.org/x/sys/unix"

func androidSyscall(n, a1, a2, a3 uintptr) (uintptr, uintptr, unix.Errno) {
	return unix.Syscall(n, a1, a2, a3)
}

func androidSyscall6(n, a1, a2, a3, a4, a5, a6 uintptr) (uintptr, uintptr, unix.Errno) {
	return unix.Syscall6(n, a1, a2, a3, a4, a5, a6)
}
