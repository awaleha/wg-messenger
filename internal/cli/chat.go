package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/peers"
	"github.com/awaleha/wg-messenger/internal/store"
)

var chatLimit int

func init() {
	chatCmd.Flags().IntVar(&chatLimit, "limit", 50, "maximum number of messages to show")
	rootCmd.AddCommand(chatCmd)
}

var chatCmd = &cobra.Command{
	Use:   "chat <peer>",
	Short: "Show messages exchanged with a peer",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		peerName := args[0]
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		st, err := openStore(cfg)
		if err != nil {
			return err
		}
		defer st.Close()

		if _, err := peers.New(st).Lookup(peerName); err != nil {
			return err
		}
		recs, err := st.Chat(peerName, chatLimit)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if len(recs) == 0 {
			fmt.Fprintf(out, "no messages with %s\n", peerName)
			return nil
		}
		for _, m := range recs {
			who := peerName + " -> me"
			if m.Direction == store.DirectionOutbound {
				who = "me -> " + peerName
			}
			fmt.Fprintf(out, "%s  %-20s  [%s]  %s\n",
				m.CreatedAt.UTC().Format("2006-01-02 15:04:05"), who, m.Status, m.Body)
		}
		return nil
	},
}
