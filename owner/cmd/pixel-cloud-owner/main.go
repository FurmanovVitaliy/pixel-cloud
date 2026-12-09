// pixel-cloud-owner is the owner's tool: without a command it opens the panel on
// this PC; with one it does the same from the terminal. On the VPS it adds and removes the
// stations' peers.
package main

import (
	"fmt"
	"os"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/app"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/transport/cli"
)

func main() {
	if len(os.Args) > 1 && !isFlag(os.Args[1]) {
		found, err := cli.Dispatch(os.Args[1], os.Stdout, os.Args[2:])
		if !found {
			fmt.Fprintf(os.Stderr, "error: no command %q; the commands: %s\n", os.Args[1], cli.CommandNames())
			os.Exit(2)
		}

		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}

		return
	}

	if err := app.ServePanel(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func isFlag(arg string) bool { return arg != "" && arg[0] == '-' }
