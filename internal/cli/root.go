package cli

import (
	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/config"
	"github.com/awaleha/wg-messenger/internal/store"
)

var configFlag string

var rootCmd = &cobra.Command{
	Use:           "wgmsg",
	Short:         "WireGuard-backed terminal messenger",
	Long:          "wgmsg is a peer-to-peer terminal messenger that sends messages over a private WireGuard network.",
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&configFlag, "config", "", "config file (default ~/.config/wg-messenger/config.yaml; env WGMSG_CONFIG)")
}

// resolvedConfigPath returns the effective config path for this invocation.
func resolvedConfigPath() string {
	if configFlag != "" {
		return config.ExpandPath(configFlag)
	}
	return config.DefaultPath()
}

func loadConfig() (*config.Config, error) {
	return config.Load(resolvedConfigPath())
}

func openStore(cfg *config.Config) (*store.Store, error) {
	return store.Open(cfg.StorePath())
}
