package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// Version is the CLI version; override at build time with
// -ldflags "-X github.com/awaleha/wg-messenger/internal/cli.Version=vX.Y.Z".
var Version = "v0.2.0"

func init() {
	rootCmd.AddCommand(versionCmd)
}

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the wgmsg version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(cmd.OutOrStdout(), "wgmsg "+Version)
	},
}
