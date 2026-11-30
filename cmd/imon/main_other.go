//go:build !windows && !linux && !darwin

// Command imon: the desktop window is available on Windows and (in the web
// browser) on Linux and Chromebooks; on other systems
// this program is the command line (same as imon-cli).
package main

import (
	"os"

	"github.com/kehsiaocuba-ux/imon/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
