//go:build windows

package win32

import (
	"testing"
	"unsafe"
)

func TestNotifyIconDataLayout(t *testing.T) {
	var d NOTIFYICONDATAW
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(d) != 976 {
		t.Fatalf("NOTIFYICONDATAW is %d bytes, Windows expects 976", unsafe.Sizeof(d))
	}
	if off := unsafe.Offsetof(d.HBalloonIcon); unsafe.Sizeof(uintptr(0)) == 8 && off != 968 {
		t.Fatal("hBalloonIcon at", off)
	}
}

func TestRegistryStrings(t *testing.T) {
	const path = `Software\imon-test`
	if err := RegSetString(HKEY_CURRENT_USER, path, "v", `"C:\imon\imon.exe" --background`); err != nil {
		t.Fatal(err)
	}
	if v, err := RegGetString(HKEY_CURRENT_USER, path, "v"); err != nil || v != `"C:\imon\imon.exe" --background` {
		t.Fatal(v, err)
	}
	if err := RegDeleteValue(HKEY_CURRENT_USER, path, "v"); err != nil {
		t.Fatal(err)
	}
	if _, err := RegGetString(HKEY_CURRENT_USER, path, "v"); err == nil {
		t.Fatal("not deleted")
	}
	if err := RegDeleteValue(HKEY_CURRENT_USER, path, "v"); err != nil {
		t.Fatal("deleting a missing value:", err)
	}
}
