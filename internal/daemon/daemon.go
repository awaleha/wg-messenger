package daemon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/awaleha/wg-messenger/internal/messages"
	"github.com/awaleha/wg-messenger/internal/store"
)

const readTimeout = 10 * time.Second

// Daemon listens for incoming messages, logs them, and stores them.
type Daemon struct {
	logger  *slog.Logger
	logFile *os.File
	store   *store.Store
}

// New creates a daemon. logPath may be empty to log to stderr only.
func New(logPath string, st *store.Store) (*Daemon, error) {
	writers := []io.Writer{os.Stderr}
	var logFile *os.File
	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, fmt.Errorf("open log file: %w", err)
		}
		logFile = f
		writers = append(writers, f)
	}
	logger := slog.New(slog.NewTextHandler(io.MultiWriter(writers...), nil))
	return &Daemon{logger: logger, logFile: logFile, store: st}, nil
}

// Close closes the log file, if any.
func (d *Daemon) Close() error {
	if d.logFile != nil {
		return d.logFile.Close()
	}
	return nil
}

// ValidateListenAddr rejects unspecified hosts (0.0.0.0, ::, empty) and invalid ports.
func ValidateListenAddr(addr string) error {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: expected host:port", addr)
	}
	ip := net.ParseIP(host)
	if host == "" || ip == nil || ip.IsUnspecified() {
		return fmt.Errorf("refusing to listen on %q: bind to a specific WireGuard IP (set node.wg_ip or pass --listen <wg-ip>:<port>)", addr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid listen port %q", portStr)
	}
	return nil
}

// Run starts the daemon, catches SIGINT/SIGTERM, and shuts down cleanly.
// wgIP is the configured WireGuard IP; a mismatch with the listen IP logs a warning.
func Run(d *Daemon, addr, wgIP string) error {
	if err := ValidateListenAddr(addr); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if wgIP != "" && host != wgIP {
		d.logger.Warn("listen IP does not match configured WireGuard IP", "listen_ip", host, "wg_ip", wgIP)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return Serve(ctx, d, addr)
}

// Serve listens on addr until ctx is cancelled or the listener fails.
func Serve(ctx context.Context, d *Daemon, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	return ServeListener(ctx, d, ln)
}

// ServeListener accepts connections from ln until ctx is cancelled or listening fails.
func ServeListener(ctx context.Context, d *Daemon, ln net.Listener) error {
	defer ln.Close()
	d.logger.Info("daemon listening", "addr", ln.Addr().String())

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			d.logger.Info("shutting down daemon")
			ln.Close()
		case <-done:
		}
	}()

	err := ListenLoop(ctx, ln, d)
	close(done)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// ListenLoop accepts connections until the listener closes or fails.
func ListenLoop(ctx context.Context, ln net.Listener, d *Daemon) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go handleConnection(conn, d)
	}
}

func handleConnection(conn net.Conn, d *Daemon) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))

	msg, err := messages.Decode(conn)
	if err != nil {
		// Probe and doctor checks connect and close without sending; keep those quiet.
		if errors.Is(err, io.EOF) {
			d.logger.Debug("connection closed without a message", "remote", conn.RemoteAddr().String())
		} else {
			d.logger.Warn("invalid message", "remote", conn.RemoteAddr().String(), "error", err)
		}
		return
	}

	d.logger.Info("message received", "id", msg.ID, "from", msg.From, "to", msg.To, "body", msg.Body)
	if d.store == nil {
		return
	}
	rec := store.MessageRecord{
		ID:        msg.ID,
		PeerID:    msg.From,
		Direction: store.DirectionInbound,
		Body:      msg.Body,
		Status:    store.StatusReceived,
		CreatedAt: msg.Timestamp,
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	if _, err := d.store.SaveMessage(rec); err != nil {
		d.logger.Error("store inbound message", "id", msg.ID, "error", err)
		return
	}
	if err := d.store.TouchPeer(msg.From, time.Now().UTC()); err != nil {
		d.logger.Error("update peer last seen", "peer", msg.From, "error", err)
	}
}
