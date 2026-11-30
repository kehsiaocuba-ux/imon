// Package tray is imon's icon in the macOS menu bar (top right of the
// screen): it shows the state (green, amber, red dot) and a menu (open the
// window, check now, start at login, notifications, quit).
//
// It uses Apple's Cocoa framework through cgo (tray_darwin.m), so it is only
// available in macOS builds made on a Mac with cgo (the release workflow);
// elsewhere Available is false and imon runs without it.
package tray

// Item is one line of the menu.
type Item struct {
	ID      int
	Title   string
	Kind    Kind
	Checked bool
}

// Kind of a menu item.
type Kind int

// Kinds of menu items.
const (
	Normal    Kind = iota // a command
	Separator             // a line
	Checkbox              // a command with a check mark
	Label                 // text that cannot be clicked (the state)
)
