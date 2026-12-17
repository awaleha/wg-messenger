package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/config"
	"github.com/awaleha/wg-messenger/internal/peers"
	"github.com/awaleha/wg-messenger/internal/wireguard"
)

var wgKeygenForce bool

func init() {
	wgKeygenCmd.Flags().BoolVar(&wgKeygenForce, "force", false, "overwrite an existing private key")
	wgCmd.AddCommand(wgKeygenCmd, wgGenconfCmd, wgShowPeerBlockCmd)
	rootCmd.AddCommand(wgCmd, upCmd, downCmd)
}

var wgCmd = &cobra.Command{
	Use:   "wg",
	Short: "WireGuard key and config helpers",
}

var wgKeygenCmd = &cobra.Command{
	Use:   "keygen",
	Short: "Generate a WireGuard key pair (writes the private key, prints the public key)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		keyPath := cfg.PrivateKeyPath()
		if _, err := os.Stat(keyPath); err == nil && !wgKeygenForce {
			return fmt.Errorf("private key already exists at %s (use --force to overwrite)", keyPath)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat private key: %w", err)
		}

		priv, err := wireguard.GeneratePrivateKey()
		if err != nil {
			return err
		}
		pub, err := wireguard.PublicKey(priv)
		if err != nil {
			return err
		}
		if err := wireguard.WritePrivateKey(keyPath, priv); err != nil {
			return err
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "wrote private key to", keyPath)
		fmt.Fprintln(cmd.OutOrStdout(), wireguard.EncodeKey(pub))
		return nil
	},
}

var wgShowPeerBlockCmd = &cobra.Command{
	Use:   "show-peer-block [peer]",
	Short: "Print a safe [Peer] block (public key only)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}

		name, publicKey, ip := cfg.Node.Name, "", cfg.Node.WGIP
		if len(args) == 1 {
			st, err := openStore(cfg)
			if err != nil {
				return err
			}
			defer st.Close()
			p, err := peers.New(st).Lookup(args[0])
			if err != nil {
				return err
			}
			if p.PublicKey == "" {
				return fmt.Errorf("peer %s has no public key; add one with `wgmsg peer add %s --ip %s --pubkey <key>`", p.Name, p.Name, p.WGIP)
			}
			name, publicKey, ip = p.Name, p.PublicKey, p.WGIP
		} else {
			priv, err := wireguard.ReadPrivateKey(cfg.PrivateKeyPath())
			if err != nil {
				return err
			}
			pub, err := wireguard.PublicKey(priv)
			if err != nil {
				return err
			}
			publicKey = wireguard.EncodeKey(pub)
		}

		block, err := wireguard.PeerBlock(name, publicKey, ip)
		if err != nil {
			return err
		}
		fmt.Fprint(cmd.OutOrStdout(), block)
		return nil
	},
}

var wgGenconfCmd = &cobra.Command{
	Use:   "genconf",
	Short: "Generate the WireGuard config from local config and the peer registry",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		priv, err := wireguard.ReadPrivateKey(cfg.PrivateKeyPath())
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
		var specs []wireguard.PeerSpec
		for _, p := range list {
			if p.PublicKey == "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: skipping peer %s: no public key (re-add it with --pubkey)\n", p.Name)
				continue
			}
			specs = append(specs, wireguard.PeerSpec{Name: p.Name, PublicKey: p.PublicKey, WGIP: p.WGIP})
		}

		content, err := wireguard.Render(wireguard.RenderInput{
			PrivateKey: wireguard.EncodeKey(priv),
			Address:    cfg.Node.WGIP,
			ListenPort: cfg.WireGuard.ListenPort,
			Endpoint:   cfg.WireGuard.Endpoint,
			AllowedIPs: cfg.WireGuard.AllowedIPs,
			Keepalive:  cfg.WireGuard.Keepalive,
			Peers:      specs,
		})
		if err != nil {
			return err
		}
		outPath := cfg.WGConfigPath()
		if err := wireguard.WriteConfig(outPath, content); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "wrote WireGuard config:", outPath)
		return nil
	},
}

func runWgQuick(action string, cfg *config.Config) error {
	path := cfg.WGConfigPath()
	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("no WireGuard config at %s; run `wgmsg wg keygen` and `wgmsg wg genconf` first", path)
	}
	bin, err := exec.LookPath("wg-quick")
	if err != nil {
		return errors.New("wg-quick not found in PATH (install wireguard-tools)")
	}
	c := exec.Command(bin, action, path)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	c.Stdin = os.Stdin
	if err := c.Run(); err != nil {
		return fmt.Errorf("wg-quick %s %s: %w", action, path, err)
	}
	return nil
}

var upCmd = &cobra.Command{
	Use:   "up",
	Short: "Bring the WireGuard interface up (runs wg-quick up)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		return runWgQuick("up", cfg)
	},
}

var downCmd = &cobra.Command{
	Use:   "down",
	Short: "Bring the WireGuard interface down (runs wg-quick down)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		return runWgQuick("down", cfg)
	},
}
