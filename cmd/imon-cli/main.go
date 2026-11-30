// Command imon-cli is the command line of imon: one-shot checks, monitoring
// in a terminal, reports (text, JSON, PDF) and speed tests. It shares the
// data folder with the imon app.
package main

import (
	"os"

	"github.com/kehsiaocuba-ux/imon/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
