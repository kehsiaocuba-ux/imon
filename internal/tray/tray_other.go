//go:build !darwin || !cgo

package tray

// Available: the menu bar icon needs a macOS build made with cgo.
const Available = false

// Run is not available in this build.
func Run(icon []byte, items []Item, clicked func(id int)) {}

// SetStatus is not available in this build.
func SetStatus(label, tooltip string, icon []byte) {}

// SetChecked is not available in this build.
func SetChecked(id int, checked bool) {}

// Quit is not available in this build.
func Quit() {}
