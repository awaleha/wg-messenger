package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/awaleha/wg-messenger/internal/messages"
	"github.com/awaleha/wg-messenger/internal/peers"
	"github.com/awaleha/wg-messenger/internal/store"
	"github.com/awaleha/wg-messenger/internal/transport"
)

func init() {
	rootCmd.AddCommand(sendCmd)
}

var sendCmd = &cobra.Command{
	Use:   "send <peer> <message>",
	Short: "Send a message to a peer",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		peerName := strings.TrimSpace(args[0])
		body := args[1]
		if strings.TrimSpace(body) == "" {
			return fmt.Errorf("message cannot be empty")
		}

		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		st, err := openStore(cfg)
		if err != nil {
			return err
		}
		defer st.Close()

		svc := peers.New(st)
		peer, err := svc.Lookup(peerName)
		if err != nil {
			return err
		}

		msg := messages.NewTextMessage(cfg.Node.Name, peer.Name, body)
		if err := msg.Validate(); err != nil {
			return err
		}

		if _, err := st.SaveMessage(store.MessageRecord{
			ID:        msg.ID,
			PeerID:    peer.Name,
			Direction: store.DirectionOutbound,
			Body:      msg.Body,
			Status:    store.StatusQueued,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			return fmt.Errorf("save outbound message: %w", err)
		}

		if err := transport.Send(peer.Addr(), msg, transport.DefaultTimeout); err != nil {
			_ = st.UpdateMessageStatus(msg.ID, store.StatusFailed, nil)
			return fmt.Errorf("send to %s (%s): %w", peer.Name, peer.Addr(), err)
		}
		if err := st.UpdateMessageStatus(msg.ID, store.StatusSent, nil); err != nil {
			return fmt.Errorf("update message status: %w", err)
		}
		_ = svc.Touch(peer.Name, time.Now().UTC())

		fmt.Fprintf(cmd.OutOrStdout(), "sent: %s\n", msg.ID)
		return nil
	},
}
