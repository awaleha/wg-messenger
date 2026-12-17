package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var inboxLimit int

func init() {
	inboxCmd.Flags().IntVar(&inboxLimit, "limit", 20, "maximum number of messages to show")
	rootCmd.AddCommand(inboxCmd)
}

var inboxCmd = &cobra.Command{
	Use:   "inbox",
	Short: "Show recent inbound messages",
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

		recs, err := st.Inbox(inboxLimit)
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if len(recs) == 0 {
			fmt.Fprintln(out, "inbox is empty")
			return nil
		}
		for _, m := range recs {
			fmt.Fprintf(out, "%s  from %-12s  [%s]  %s\n",
				m.CreatedAt.UTC().Format("2006-01-02 15:04:05"), m.PeerID, m.Status, m.Body)
		}
		return nil
	},
}
