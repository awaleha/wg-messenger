package main

import (
	"fmt"
	"os"

	"github.com/awaleha/wg-messenger/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "wgmsg:", err)
		os.Exit(1)
	}
}
