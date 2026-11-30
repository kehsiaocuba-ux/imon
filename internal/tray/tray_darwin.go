//go:build darwin && cgo

package tray

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=12.0
#cgo LDFLAGS: -framework Cocoa -mmacosx-version-min=12.0
#include <stdlib.h>
void imonTrayInit(const void *png, int len);
void imonTrayAddItem(int id, const char *title, int kind, int checked);
void imonTraySetStatus(const char *label, const char *tooltip, const void *png, int len);
void imonTraySetChecked(int id, int checked);
void imonTrayRun(void);
void imonTrayQuit(void);
*/
import "C"

import (
	"runtime"
	"sync"
	"unsafe"
)

// Available: the menu bar icon works in this build.
const Available = true

func init() {
	// Cocoa must run on the main thread: keep the main goroutine on it.
	runtime.LockOSThread()
}

var (
	mu      sync.Mutex
	onClick func(id int)
)

//export imonTrayClicked
func imonTrayClicked(id C.int) {
	mu.Lock()
	fn := onClick
	mu.Unlock()
	if fn != nil {
		go fn(int(id)) // never block the menu
	}
}

// Run shows the icon and its menu and runs the macOS event loop until Quit.
// It must be called from the main goroutine (the main thread).
func Run(icon []byte, items []Item, clicked func(id int)) {
	mu.Lock()
	onClick = clicked
	mu.Unlock()
	C.imonTrayInit(unsafe.Pointer(&icon[0]), C.int(len(icon)))
	for _, it := range items {
		title := C.CString(it.Title)
		checked := 0
		if it.Checked {
			checked = 1
		}
		C.imonTrayAddItem(C.int(it.ID), title, C.int(it.Kind), C.int(checked))
		C.free(unsafe.Pointer(title))
	}
	C.imonTrayRun()
}

// SetStatus changes the state line of the menu, the tooltip and the icon.
func SetStatus(label, tooltip string, icon []byte) {
	l, t := C.CString(label), C.CString(tooltip)
	defer C.free(unsafe.Pointer(l))
	defer C.free(unsafe.Pointer(t))
	var p unsafe.Pointer
	if len(icon) > 0 {
		p = unsafe.Pointer(&icon[0])
	}
	C.imonTraySetStatus(l, t, p, C.int(len(icon)))
}

// SetChecked shows or hides the check mark of a menu item.
func SetChecked(id int, checked bool) {
	c := 0
	if checked {
		c = 1
	}
	C.imonTraySetChecked(C.int(id), C.int(c))
}

// Quit ends Run.
func Quit() { C.imonTrayQuit() }
