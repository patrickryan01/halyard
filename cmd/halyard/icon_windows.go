//go:build windows

package main

import (
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/patrickryan01/halyard/internal/brand"
)

// The window's icon on Windows comes from three places, and each one has to be right or the taskbar, Alt-Tab and the title bar fall back to a
// blank page icon:
//  1. the icon group in the program's resources, under the number 3 (winres.sh), which is the one Wails looks up for the window;
//  2. the big and the small icon sent to the window itself (WM_SETICON), because Wails sends only the small one, and the taskbar and
//     Alt-Tab use the big one;
//  3. the application id, so the taskbar groups the window under the Start menu shortcut (which carries the same id) and uses its icon.
const appIconResource = 3

var (
	shell32                  = windows.NewLazySystemDLL("shell32.dll")
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procSetAppID             = shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procLoadImageW           = user32.NewProc("LoadImageW")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
	procSetClassLongPtrW     = user32.NewProc("SetClassLongPtrW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
)

const (
	wmSetIcon    = 0x0080
	iconSmall    = 0
	iconBig      = 1
	imageIcon    = 1
	lrDefault    = 0x40
	smCxIcon     = 11
	smCyIcon     = 12
	smCxSmIcon   = 49
	smCySmIcon   = 50
	iconAttempts = 40
)

// setAppID gives the process the same application id as the Start menu shortcut. It runs before the window exists.
func setAppID() {
	id, err := windows.UTF16PtrFromString(brand.ID)
	if err != nil {
		return
	}
	_, _, _ = procSetAppID.Call(uintptr(unsafe.Pointer(id)))
}

// class long indexes are negative numbers, so they are variables (a constant cannot convert to uintptr)
var gclpHIcon, gclpHIconSm = -14, -34

func loadIcon(cx, cy int) uintptr {
	h, _, _ := procLoadImageW.Call(windowsInstance(), uintptr(appIconResource), imageIcon, uintptr(cx), uintptr(cy), lrDefault)
	return h
}

func windowsInstance() uintptr {
	h, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	return h
}

func metric(i int) int {
	v, _, _ := procGetSystemMetrics.Call(uintptr(i))
	return int(v)
}

// ownWindows lists the visible top-level windows of this process whose title is the program's name.
func ownWindows() []uintptr {
	var found []uintptr
	pid := uint32(os.Getpid())
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var wpid uint32
		_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid != pid {
			return 1
		}
		if v, _, _ := procIsWindowVisible.Call(hwnd); v == 0 {
			return 1
		}
		n, _, _ := procGetWindowTextLengthW.Call(hwnd)
		if n == 0 {
			return 1
		}
		buf := make([]uint16, n+1)
		_, _, _ = procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
		if windows.UTF16ToString(buf) == brand.Name {
			found = append(found, hwnd)
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return found
}

// applyWindowIcon sends the big and the small icon to the window and sets them on its class, so every place that draws the window's icon
// (title bar, taskbar, Alt-Tab, the thumbnail) gets Halyard's own at the size it asks for. The window may open hidden to the tray, so it
// keeps trying for a while and stops once one window has taken the icons.
func applyWindowIcon() {
	big := loadIcon(metric(smCxIcon), metric(smCyIcon))
	small := loadIcon(metric(smCxSmIcon), metric(smCySmIcon))
	if big == 0 && small == 0 {
		return
	}
	go func() {
		for i := 0; i < iconAttempts; i++ {
			if ws := ownWindows(); len(ws) > 0 {
				for _, w := range ws {
					if big != 0 {
						_, _, _ = procSendMessageW.Call(w, wmSetIcon, iconBig, big)
						_, _, _ = procSetClassLongPtrW.Call(w, uintptr(gclpHIcon), big)
					}
					if small != 0 {
						_, _, _ = procSendMessageW.Call(w, wmSetIcon, iconSmall, small)
						_, _, _ = procSetClassLongPtrW.Call(w, uintptr(gclpHIconSm), small)
					}
				}
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
	}()
}
