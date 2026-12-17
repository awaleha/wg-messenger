package transport

import (
	"fmt"
	"net"
	"time"

	"github.com/awaleha/wg-messenger/internal/messages"
)

// DefaultTimeout bounds dialing, writing, and probing a peer.
const DefaultTimeout = 5 * time.Second

// Send dials addr and writes one JSON message to the connection.
func Send(addr string, msg messages.Message, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return fmt.Errorf("set deadline: %w", err)
	}
	if err := messages.Encode(conn, msg); err != nil {
		return fmt.Errorf("send message to %s: %w", addr, err)
	}
	return nil
}

// Probe checks whether a TCP listener accepts connections at addr.
func Probe(addr string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = time.Second
	}
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	return conn.Close()
}
