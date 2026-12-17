package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/config"
	"github.com/awaleha/wg-messenger/internal/doctor"
)

func init() {
	rootCmd.AddCommand(doctorCmd)
}

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Diagnose config, WireGuard, and connectivity problems",
	Run: func(cmd *cobra.Command, args []string) {
		cfgPath := resolvedConfigPath()
		cfg, err := config.Load(cfgPath)
		checks := doctor.Run(cfgPath, cfg, err, doctor.DefaultEnv())
		fmt.Fprint(cmd.OutOrStdout(), doctor.Format(checks))
		if code := doctor.ExitCode(checks); code != 0 {
			os.Exit(code)
		}
	},
}
