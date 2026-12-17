package cli

import (
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/peers"
	"github.com/awaleha/wg-messenger/internal/transport"
)

var (
	peerAddIP     string
	peerAddPort   int
	peerAddPubKey string
)

func init() {
	peerAddCmd.Flags().StringVar(&peerAddIP, "ip", "", "peer WireGuard IP address")
	peerAddCmd.Flags().IntVar(&peerAddPort, "port", 7777, "peer messenger daemon port")
	peerAddCmd.Flags().StringVar(&peerAddPubKey, "pubkey", "", "peer WireGuard public key")
	_ = peerAddCmd.MarkFlagRequired("ip")
	peerCmd.AddCommand(peerAddCmd, peerListCmd, peerRemoveCmd, peerStatusCmd)
	rootCmd.AddCommand(peerCmd)
}

var peerCmd = &cobra.Command{
	Use:   "peer",
	Short: "Manage peers",
}

var peerAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a peer",
	Args:  cobra.ExactArgs(1),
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

		p, err := peers.New(st).Add(args[0], peerAddIP, peerAddPort, peerAddPubKey)
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "added peer %s (%s)\n", p.Name, p.Addr())
		return nil
	},
}

var peerListCmd = &cobra.Command{
	Use:   "list",
	Short: "List peers",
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

		list, err := peers.New(st).List()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if len(list) == 0 {
			fmt.Fprintln(out, "no peers")
			return nil
		}
		w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tIP\tPORT\tPUBLIC KEY\tLAST SEEN")
		for _, p := range list {
			pub := p.PublicKey
			if pub == "" {
				pub = "-"
			}
			seen := "-"
			if p.LastSeenAt != nil {
				seen = p.LastSeenAt.UTC().Format(time.RFC3339)
			}
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", p.Name, p.WGIP, p.Port, pub, seen)
		}
		return w.Flush()
	},
}

var peerRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a peer",
	Args:  cobra.ExactArgs(1),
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

		if err := peers.New(st).Remove(args[0]); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "removed peer %s\n", args[0])
		return nil
	},
}

var peerStatusCmd = &cobra.Command{
	Use:   "status <name>",
	Short: "Show a peer's details and reachability",
	Args:  cobra.ExactArgs(1),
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

		p, err := peers.New(st).Lookup(args[0])
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		pub := p.PublicKey
		if pub == "" {
			pub = "(none)"
		}
		seen := "(never)"
		if p.LastSeenAt != nil {
			seen = p.LastSeenAt.UTC().Format(time.RFC3339)
		}
		reachable := "yes"
		if err := transport.Probe(p.Addr(), time.Second); err != nil {
			reachable = "no (" + err.Error() + ")"
		}
		fmt.Fprintf(out, "name: %s\n", p.Name)
		fmt.Fprintf(out, "address: %s\n", p.Addr())
		fmt.Fprintf(out, "wg_ip: %s\n", p.WGIP)
		fmt.Fprintf(out, "port: %d\n", p.Port)
		fmt.Fprintf(out, "public_key: %s\n", pub)
		fmt.Fprintf(out, "created_at: %s\n", p.CreatedAt.UTC().Format(time.RFC3339))
		fmt.Fprintf(out, "last_seen_at: %s\n", seen)
		fmt.Fprintf(out, "reachable: %s\n", reachable)
		return nil
	},
}
