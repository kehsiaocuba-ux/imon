//go:build linux || darwin

// Command imon on Chromebooks, Linux and macOS: "imon" opens the imon window
// (shown by the web browser, e.g. Chrome on a Chromebook) and keeps
// monitoring in the background - on macOS with an icon in the menu bar;
// "imon check", "imon report"... are the command line.
package main

import (
	"os"

	"github.com/kehsiaocuba-ux/imon/internal/webui"
)

func main() {
	os.Exit(webui.Main(os.Args[1:]))
}
