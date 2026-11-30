package service

import (
	"syscall"
	"testing"
)

func TestLowerPriorityWindows(t *testing.T) {
	LowerPriority()
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	process, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	class, _, _ := kernel32.NewProc("GetPriorityClass").Call(process)
	if class != belowNormalPriorityClass {
		t.Fatalf("priority class %#x", class)
	}
}
