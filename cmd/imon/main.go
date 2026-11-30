//go:build windows

// Command imon is the imon desktop application for Windows: it monitors your
// internet connection and websites and shows the results in its window.
package main

import (
	"os"

	"github.com/kehsiaocuba-ux/imon/internal/gui"
)

func main() {
	os.Exit(gui.Run())
}
