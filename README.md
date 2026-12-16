# wg-messenger

A Go peer-to-peer terminal messenger that communicates over a private WireGuard network.

> **Status: in progress.** This is a guided learning project built in small steps. The Cobra CLI, local TCP transport, JSON message protocol, and TCP daemon are implemented. Peer management, SQLite message history, delivery acknowledgements, offline queueing, WireGuard config generation, diagnostics, tests, and CI are next.

## Why this exists

`wg-messenger` is a small terminal messenger that takes the boring parts of messaging and runs them over a private network:

- WireGuard provides the encrypted tunnel between peers.
- The Go application provides the CLI, daemon, message protocol, storage, retries, diagnostics, and documentation.
- The app deliberately does not implement WireGuard cryptography.

The project is also a deliberate Go and networking exercise: stdlib where practical, small packages, and one feature landed at a time.

## Features

### Built so far

- `wgmsg` CLI built with Cobra: `send`, `daemon`, and `version`
- Local TCP message transport (`--addr` on send, `--listen` on daemon; default `127.0.0.1:7777`)
- JSON message envelope with UUID ID, sender, recipient, type, body, and UTC timestamp
- Long-running TCP daemon that accepts connections in goroutines
- Structured logging with `log/slog` to `daemon.log`
- Graceful shutdown on `SIGINT` / `SIGTERM`
- `Makefile` targets for build, run, test, and formatting

### Planned

- Peer registry and peer management (`peer add`, `list`, `remove`, `status`)
- SQLite-backed message history and `inbox` / `chat` commands
- Delivery acknowledgements and message status
- Offline queue and retry
- Config files and WireGuard key/config generation
- Binding the daemon to a private WireGuard IP
- `doctor` diagnostics
- Local two-node demo
- Tests and GitHub Actions CI

## Demo (current local flow)

Build the binary:

```bash
make build
# or: go build -o bin/wgmsg ./cmd/wgmsg
```

Start the daemon in one terminal:

```bash
./bin/wgmsg daemon --listen 127.0.0.1:7777
```

Send a message from a second terminal:

```bash
./bin/wgmsg send --addr 127.0.0.1:7777 "hello over wireguard"
./bin/wgmsg version
```

The daemon writes received messages to `daemon.log`:

```text
[message] client -> server : hello over wireguard
```

Today the transport is plain TCP on the configured address. In the target setup, the daemon listens on a private WireGuard address (for example `10.44.0.x`) and each peer's traffic travels inside the WireGuard tunnel. Do not expose the listener to the public internet.

## Architecture

```text
  wgmsg send --addr <host>:7777 "hello"
            │
            ▼
   internal/transport
      TCP client
            │  JSON message over TCP
            ▼
   wgmsg daemon --listen <host>:7777
            │
            ▼
   internal/daemon (net.Listen)
            │  goroutine per connection
            ▼
   internal/messages (Decode)
            │
            ▼
       daemon.log

  Target: both peers sit on a private WireGuard network (wg0);
  WireGuard encrypts the tunnel and the Go app carries the messages over it.
```

Repository layout:

```text
cmd/wgmsg/            CLI entrypoint
internal/cli/         Cobra commands: send, daemon, version
internal/daemon/      TCP listener, connection handling, logging, shutdown
internal/messages/    JSON message envelope, encode/decode
internal/transport/   TCP client
```

## Quickstart

Requirements:

- Go 1.26.2+ (see `go.mod`)
- Optional: `make`
- WireGuard for the target private-network setup (not yet wired into the CLI)

```bash
git clone https://github.com/awaleha/wg-messenger.git
cd wg-messenger
make build
./bin/wgmsg daemon --listen 127.0.0.1:7777
```

In another terminal:

```bash
./bin/wgmsg send --addr 127.0.0.1:7777 "hello over wireguard"
```

## Commands

| Command | Status | Description |
|---|---|---|
| `wgmsg send "<message>" [--addr addr]` | Implemented | Send one JSON message to the target TCP address (default `127.0.0.1:7777`) |
| `wgmsg daemon [--listen addr]` | Implemented | Start the TCP listener, log incoming messages, and shut down cleanly on interrupt |
| `wgmsg version` | Implemented | Print the CLI version |
| `wgmsg init` / `wgmsg up` / `wgmsg down` | Planned | Set up identity, bring WireGuard up and down |
| `wgmsg peer add\|list\|remove\|status` | Planned | Manage peers and WireGuard public keys |
| `wgmsg inbox` / `wgmsg chat` | Planned | Read message history and chat with a peer |
| `wgmsg queue` / `wgmsg retry` | Planned | Inspect and retry offline messages |
| `wgmsg wg keygen\|genconf\|show-peer-block` | Planned | Generate WireGuard keys, configs, and peer blocks |
| `wgmsg doctor` | Planned | Diagnose config and network problems |

## Security model

- **Transport security:** WireGuard encrypts traffic between peers. `wg-messenger` does not implement WireGuard cryptography.
- **Current state:** the implemented transport is TCP without application-level authentication or encryption; it is meant to run inside a private WireGuard network, not on a public interface.
- **Unknown senders:** peer allow-listing is planned and not enforced yet.
- **Message integrity and replays:** WireGuard handles transport integrity; app-level message IDs are in place for future duplicate handling and delivery tracking.
- **Local compromise:** out of scope.
- **Lost device:** remove the peer from the WireGuard configuration.

## Development

```bash
make build   # build bin/wgmsg
make run     # go run ./cmd/wgmsg $(ARGS)
make test    # go test ./...
make fmt     # go fmt ./...
```

## Roadmap

- [x] Project setup
- [x] Local TCP send and listen
- [x] Cobra CLI (`send`, `daemon`, `version`)
- [x] JSON message protocol
- [x] TCP daemon with logging and graceful shutdown
- [ ] SQLite message storage
- [ ] Peer registry and peer management
- [ ] ACKs and delivery status
- [ ] Offline queue and retry
- [ ] Config files
- [ ] WireGuard key and config generation
- [ ] Bind the daemon to the WireGuard IP
- [ ] `doctor` diagnostics
- [ ] Two-node local demo
- [ ] Tests
- [ ] GitHub Actions CI
- [ ] Release builds and final documentation

## Links

- Project page: <https://awalehassan.com/work/wg-messenger>
- Author: [Awale Hassan](https://awalehassan.com)
