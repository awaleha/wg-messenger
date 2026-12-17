package cli

import (
	"fmt"
	"net"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/daemon"
)

var (
	listenAddr string
	daemonLog  string
)

func init() {
	daemonCmd.Flags().StringVar(&listenAddr, "listen", "", "listen address (default <node.wg_ip>:<node.listen_port>)")
	daemonCmd.Flags().StringVar(&daemonLog, "log", "daemon.log", "log file path (empty or - for stderr only)")
	rootCmd.AddCommand(daemonCmd)
}

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Run the TCP message daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		st, err := openStore(cfg)
		if err != nil {
			return err
		}
		defer st.Close()

		addr := listenAddr
		if addr == "" {
			addr = net.JoinHostPort(cfg.Node.WGIP, strconv.Itoa(cfg.Node.ListenPort))
		}
		if err := daemon.ValidateListenAddr(addr); err != nil {
			return err
		}

		logPath := daemonLog
		if logPath == "-" {
			logPath = ""
		}
		d, err := daemon.New(logPath, st)
		if err != nil {
			return err
		}
		defer d.Close()

		if err := daemon.Run(d, addr, cfg.Node.WGIP); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "daemon stopped")
		return nil
	},
}
