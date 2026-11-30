package monitor

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetTickCount64   = kernel32.NewProc("GetTickCount64")
	procCreateToolhelp32 = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW  = kernel32.NewProc("Process32FirstW")
	procProcess32NextW   = kernel32.NewProc("Process32NextW")
	procCloseHandleAudit = kernel32.NewProc("CloseHandle")
	invalidHandle        = ^uintptr(0)
	th32csSnapProcess    = uintptr(0x2)
)

// wsaeacces: "An attempt was made to access a socket in a way forbidden by its access permissions".
const wsaeacces = syscall.Errno(10013)

// unreachable tells whether errno means there is no route: WSAENETDOWN,
// WSAENETUNREACH or WSAEHOSTUNREACH.
func unreachable(errno syscall.Errno) bool { return errno == 10050 || errno == 10051 || errno == 10065 }

// BootTime is when the computer started.
func BootTime() time.Time {
	ms, _, _ := procGetTickCount64.Call()
	return time.Now().Add(-time.Duration(ms) * time.Millisecond)
}

type processEntry32 struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

// processNames lists the programs running (executable names).
func processNames() []string {
	snap, _, _ := procCreateToolhelp32.Call(th32csSnapProcess, 0)
	if snap == invalidHandle || snap == 0 {
		return nil
	}
	defer procCloseHandleAudit.Call(snap)
	var e processEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []string
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e)))
	for r != 0 {
		out = append(out, syscall.UTF16ToString(e.ExeFile[:]))
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e)))
	}
	return out
}

// localBlock tells whether err is "forbidden by its access permissions":
// a firewall or antivirus on this computer refused the connection.
func localBlock(errno syscall.Errno) bool {
	return errno == wsaeacces || errno == syscall.EACCES || errno == syscall.EPERM
}
