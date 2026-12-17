package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/config"
)

var (
	initName       string
	initIP         string
	initInterface  string
	initListenPort int
	initEndpoint   string
	initForce      bool
)

func init() {
	initCmd.Flags().StringVar(&initName, "name", "", "node name")
	initCmd.Flags().StringVar(&initIP, "ip", "", "WireGuard IP address (for example 10.44.0.2)")
	initCmd.Flags().StringVar(&initInterface, "interface", config.DefaultInterface, "WireGuard interface name")
	initCmd.Flags().IntVar(&initListenPort, "listen-port", config.DefaultListenPort, "messenger daemon TCP port")
	initCmd.Flags().StringVar(&initEndpoint, "endpoint", "", "WireGuard endpoint for generated peer blocks (host:port)")
	initCmd.Flags().BoolVar(&initForce, "force", false, "overwrite an existing config file")
	_ = initCmd.MarkFlagRequired("name")
	_ = initCmd.MarkFlagRequired("ip")
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a node configuration",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := config.Default(initName, initIP)
		cfg.Node.WGInterface = initInterface
		cfg.Node.ListenPort = initListenPort
		cfg.WireGuard.Endpoint = initEndpoint

		path := resolvedConfigPath()
		if err := config.Write(path, cfg, initForce); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "wrote config: %s\n", path)
		fmt.Fprintf(cmd.OutOrStdout(), "node %s (%s) on %s\n", cfg.Node.Name, cfg.Node.WGIP, cfg.Node.WGInterface)
		return nil
	},
}
