//go:build windows

package win32

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon              = user32.NewProc("DestroyIcon")
	procTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	procGetCursorPos             = user32.NewProc("GetCursorPos")
	procRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	procDestroyMenu              = user32.NewProc("DestroyMenu")
	procSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	procRegCreateKeyExW          = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW           = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW          = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW         = advapi32.NewProc("RegQueryValueExW")
	procRegOpenKeyExW            = advapi32.NewProc("RegOpenKeyExW")
	procRegCloseKey              = advapi32.NewProc("RegCloseKey")
)

// Notification area (tray) constants.
const (
	NIM_ADD    = 0
	NIM_MODIFY = 1
	NIM_DELETE = 2

	NIF_MESSAGE = 0x01
	NIF_ICON    = 0x02
	NIF_TIP     = 0x04
	NIF_INFO    = 0x10

	NIIF_INFO    = 0x1
	NIIF_WARNING = 0x2

	NIN_BALLOONUSERCLICK = 0x0405

	WM_LBUTTONUP       = 0x0202
	WM_LBUTTONDBLCLK   = 0x0203
	WM_RBUTTONUP       = 0x0205
	WM_CONTEXTMENU     = 0x007B
	WM_NULL            = 0x0000
	WM_QUERYENDSESSION = 0x0011
	WM_ENDSESSION      = 0x0016
	WM_POWERBROADCAST  = 0x0218
	WM_VSCROLL         = 0x0115
	SB_ENDSCROLL       = 8

	// lParam of WM_ENDSESSION
	ENDSESSION_CLOSEAPP = 0x00000001 // an installer or update closes the program
	ENDSESSION_LOGOFF   = 0x80000000 // the user signs out

	// wParam of WM_POWERBROADCAST
	PBT_APMSUSPEND         = 0x0004 // the computer goes to sleep
	PBT_APMRESUMESUSPEND   = 0x0007 // it woke up (a user is there)
	PBT_APMRESUMEAUTOMATIC = 0x0012 // it woke up

	TPM_RIGHTBUTTON = 0x0002
	TPM_BOTTOMALIGN = 0x0020
	TPM_RETURNCMD   = 0x0100
	TPM_NONOTIFY    = 0x0080

	SM_CXSMICON = 49
	MF_GRAYED   = 0x0001

	HKEY_CURRENT_USER = 0x80000001
	ASFW_ANY          = ^uintptr(0)
)

// NOTIFYICONDATAW is the description of a notification area icon.
type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

// SetString copies s into a fixed UTF-16 buffer (cut to fit).
func SetString(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

// ShellNotifyIcon adds, changes or removes a notification area icon.
func ShellNotifyIcon(message uint32, data *NOTIFYICONDATAW) bool {
	data.CbSize = uint32(unsafe.Sizeof(*data))
	r, _, _ := procShellNotifyIconW.Call(uintptr(message), uintptr(unsafe.Pointer(data)))
	return r != 0
}

// IconFromDIB creates an icon from the data of one .ico image.
func IconFromDIB(data []byte, size int) uintptr {
	h, _, _ := procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x00030000,
		uintptr(size), uintptr(size), 0)
	return h
}

func DestroyIcon(h uintptr) { procDestroyIcon.Call(h) }

// PopupMenuAtCursor shows menu at the mouse and returns the chosen command (0: none).
func PopupMenuAtCursor(hwnd, menu uintptr) int {
	var p POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	SetForegroundWindow(hwnd) // the menu closes when clicking elsewhere
	r, _, _ := procTrackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_BOTTOMALIGN|TPM_RETURNCMD|TPM_NONOTIFY,
		uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
	PostMessage(hwnd, WM_NULL, 0, 0)
	return int(r)
}

func DestroyMenu(menu uintptr) { procDestroyMenu.Call(menu) }

// SetMenuDefaultItem shows the command id in bold (what a click does).
func SetMenuDefaultItem(menu uintptr, id int) { procSetMenuDefaultItem.Call(menu, uintptr(id), 0) }

// RegisterWindowMessage returns the number of a system-wide message ("TaskbarCreated").
func RegisterWindowMessage(name string) uint32 {
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(Str(name))))
	return uint32(r)
}

func IsWindowVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

// AllowSetForegroundWindow lets the process that owns a window come to the front.
func AllowSetForegroundWindow() { procAllowSetForegroundWindow.Call(ASFW_ANY) }

// --- registry (HKEY_CURRENT_USER strings) ------------------------------------------------

const (
	keyRead  = 0x20019
	keyWrite = 0x20006
	regSZ    = 1
)

// RegSetString writes a string value, creating the key if needed.
func RegSetString(root uintptr, path, name, value string) error {
	var key uintptr
	if r, _, _ := procRegCreateKeyExW.Call(root, uintptr(unsafe.Pointer(Str(path))), 0, 0, 0, keyWrite, 0,
		uintptr(unsafe.Pointer(&key)), 0); r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(key)
	u, _ := syscall.UTF16FromString(value)
	if r, _, _ := procRegSetValueExW.Call(key, uintptr(unsafe.Pointer(Str(name))), 0, regSZ,
		uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2)); r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

// RegDeleteValue removes a value (no error when it does not exist).
func RegDeleteValue(root uintptr, path, name string) error {
	var key uintptr
	if r, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(Str(path))), 0, keyWrite, uintptr(unsafe.Pointer(&key))); r != 0 {
		return nil
	}
	defer procRegCloseKey.Call(key)
	r, _, _ := procRegDeleteValueW.Call(key, uintptr(unsafe.Pointer(Str(name))))
	if r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
		return syscall.Errno(r)
	}
	return nil
}

// RegGetString reads a string value.
func RegGetString(root uintptr, path, name string) (string, error) {
	var key uintptr
	if r, _, _ := procRegOpenKeyExW.Call(root, uintptr(unsafe.Pointer(Str(path))), 0, keyRead, uintptr(unsafe.Pointer(&key))); r != 0 {
		return "", syscall.Errno(r)
	}
	defer procRegCloseKey.Call(key)
	buf := make([]uint16, 1024)
	size := uint32(len(buf) * 2)
	var typ uint32
	if r, _, _ := procRegQueryValueExW.Call(key, uintptr(unsafe.Pointer(Str(name))), 0, uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))); r != 0 {
		return "", syscall.Errno(r)
	}
	if typ != regSZ {
		return "", errors.New("not a string")
	}
	return syscall.UTF16ToString(buf[:size/2]), nil
}
