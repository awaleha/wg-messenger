package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/awaleha/wg-messenger/internal/messages"
)

type Daemon struct {
	logger  *slog.Logger
	logFile *os.File
}

func NewDaemon() (*Daemon, error) {
	f, err := os.OpenFile("daemon.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0664)
	if err != nil {
		return nil, err
	}

	logger := slog.New(slog.NewTextHandler(f, nil))
	logger.Info("Starting daemon log")

	return &Daemon{
		logger:  logger,
		logFile: f,
	}, nil
}

func Run(d *Daemon, addr string) error {
	defer d.logFile.Close() // runs last: after handlers are drained

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	d.logger.Info("<daemon> listening on socket -> ", "addr", addr)

	runDone := make(chan struct{})
	defer close(runDone)

	go func() {
		select {
		case <-ctx.Done():
			d.logger.Info("shutting down daemon...")
			ln.Close()
		case <-runDone:
		}
	}()

	var wg sync.WaitGroup
	defer wg.Wait() // runs before close(runDone) and logFile.Close

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}

		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			handleConnection(c, d)
		}(conn)
	}
}

func handleConnection(conn net.Conn, d *Daemon) {
	defer conn.Close()
	// read from the client
	msg, err := messages.Decode(conn)
	if err != nil {
		fmt.Fprintln(d.logFile, "Error reading from user: "+err.Error())
		return
	}

	fmt.Fprintln(d.logFile, "[message]", msg.From, "->", msg.To, ":", msg.Body)
}
