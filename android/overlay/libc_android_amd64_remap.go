//go:build (android || halyardlegacy) && amd64

package libc

import "golang.org/x/sys/unix"

// Android's seccomp filter on x86_64 kills an app that makes a legacy system call (open, stat, lstat, access, unlink and the rest of the calls
// that have an "at" form), which is what the C library ported to Go makes. This sends each of them through its "at" form, which the filter
// allows. arm64 and arm have no legacy calls, so this file is only built for x86_64.

const atFDCWD = ^uintptr(99) // -100

func androidSyscall(n, a1, a2, a3 uintptr) (uintptr, uintptr, unix.Errno) {
	return androidSyscall6(n, a1, a2, a3, 0, 0, 0)
}

func androidSyscall6(n, a1, a2, a3, a4, a5, a6 uintptr) (uintptr, uintptr, unix.Errno) {
	switch n {
	case unix.SYS_OPEN:
		return unix.Syscall6(unix.SYS_OPENAT, atFDCWD, a1, a2, a3, 0, 0)
	case unix.SYS_STAT:
		return unix.Syscall6(unix.SYS_NEWFSTATAT, atFDCWD, a1, a2, 0, 0, 0)
	case unix.SYS_LSTAT:
		return unix.Syscall6(unix.SYS_NEWFSTATAT, atFDCWD, a1, a2, 0x100, 0, 0) // AT_SYMLINK_NOFOLLOW
	case unix.SYS_ACCESS:
		return unix.Syscall6(unix.SYS_FACCESSAT, atFDCWD, a1, a2, 0, 0, 0)
	case unix.SYS_MKDIR:
		return unix.Syscall6(unix.SYS_MKDIRAT, atFDCWD, a1, a2, 0, 0, 0)
	case unix.SYS_RMDIR:
		return unix.Syscall6(unix.SYS_UNLINKAT, atFDCWD, a1, 0x200, 0, 0, 0) // AT_REMOVEDIR
	case unix.SYS_UNLINK:
		return unix.Syscall6(unix.SYS_UNLINKAT, atFDCWD, a1, 0, 0, 0, 0)
	case unix.SYS_RENAME:
		return unix.Syscall6(unix.SYS_RENAMEAT, atFDCWD, a1, atFDCWD, a2, 0, 0)
	case unix.SYS_READLINK:
		return unix.Syscall6(unix.SYS_READLINKAT, atFDCWD, a1, a2, a3, 0, 0)
	case unix.SYS_CHMOD:
		return unix.Syscall6(unix.SYS_FCHMODAT, atFDCWD, a1, a2, 0, 0, 0)
	case unix.SYS_DUP2:
		return unix.Syscall6(unix.SYS_DUP3, a1, a2, 0, 0, 0, 0)
	case unix.SYS_PIPE:
		return unix.Syscall6(unix.SYS_PIPE2, a1, 0, 0, 0, 0, 0)
	}
	return unix.Syscall6(n, a1, a2, a3, a4, a5, a6)
}
