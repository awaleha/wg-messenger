# wg-messenger

![CI](https://github.com/awaleha/wg-messenger/actions/workflows/ci.yml/badge.svg)

A Go peer-to-peer terminal messenger that communicates over a private WireGuard network.

> **Status: v0.2.0 (minimum viable repo).** Node config, SQLite message history, peer registry, WireGuard key and config generation, binding the daemon to the WireGuard IP, `doctor` diagnostics, a two-node network-namespace demo, tests, CI, and docs are implemented. Delivery acknowledgements and the offline retry queue are next on the roadmap.

## Why this exists

`wg-messenger` is a small terminal messenger that takes the boring parts of messaging and runs them over a private network:

- WireGuard provides the encrypted tunnel between peers.
- The Go application provides the CLI, daemon, message protocol, storage, diagnostics, and documentation.
- The app deliberately does not implement WireGuard cryptography; it generates keys and configs for system WireGuard tooling and runs on top of the WireGuard interface.

It is also a deliberate Go and networking exercise: stdlib where practical, small packages, and one feature at a time.

## Features

- `wgmsg` CLI built with Cobra: `init`, `daemon`, `send`, `inbox`, `chat`, `peer add|list|remove|status`, `wg keygen|genconf|show-peer-block`, `up`, `down`, `doctor`, `version`
- YAML node configuration at `~/.config/wg-messenger/config.yaml` (0600), with `--config` / `WGMSG_CONFIG` overrides
- SQLite message history and peer registry (`modernc.org/sqlite`, pure Go, no cgo), versioned migrations
- JSON message envelope with UUID ID, from, to, type, body, UTC `sent_at`; empty bodies and missing fields rejected
- TCP daemon: binds a specific WireGuard IP, refuses `0.0.0.0`, warns when the listen IP differs from the configured WireGuard IP, stores inbound messages, structured `log/slog` logging, clean shutdown on SIGINT/SIGTERM
- WireGuard helpers: key generation (X25519, `wg`-compatible base64 keys; private key written 0600), deterministic `wg-quick` config generation from local config plus peer registry, safe `[Peer]` blocks (public key only)
- `doctor`: checks config, SQLite database, WireGuard config, interface, interface IP, daemon port, and peer reachability; prints fixes and exits non-zero when a critical check fails
- Two-node local demo using Linux network namespaces: `make demo-up`, `make demo-send`, `make demo-down`
- Unit and integration tests that need no WireGuard, plus GitHub Actions CI (format, vet, `-race` tests, build)

## Architecture

```text
  wgmsg send <peer> "hello"
            │
            ▼
   internal/cli ──► peer lookup (SQLite) ──► internal/transport (TCP client)
                                                    │  JSON message over TCP
                                                    ▼
   wgmsg daemon ──► net.Listen on node.wg_ip:listen_port
            │  goroutine per connection
            ▼
   internal/messages (Decode + Validate)
            ├─► internal/store (SQLite: inbound, status=received)
            └─► slog log (stderr + daemon.log)

  Everything between peers travels inside the WireGuard tunnel.
  WireGuard encrypts the tunnel; wgmsg carries messages over the WireGuard IPs.
```

Packages:

```text
cmd/wgmsg/            CLI entrypoint
internal/cli/         Cobra commands
internal/daemon/      TCP listener, connection handling, logging, shutdown
internal/messages/    JSON message envelope, validation, encode/decode
internal/transport/   TCP client send + reachability probe
internal/store/       SQLite store, migrations, messages, peers
internal/peers/       peer validation and service layer
internal/config/      YAML config, defaults, validation, path expansion
internal/wireguard/   key generation, config rendering, peer blocks
internal/doctor/      diagnostics checks
examples/two-node-demo/  network-namespace demo scripts
docs/                 architecture, WireGuard model, threat model, demo
```

See [docs/architecture.md](docs/architecture.md) for details.

## Quickstart

Requirements: Go 1.26.2+ (see `go.mod`) for building; `wireguard-tools` and root only for the WireGuard interface and the two-node demo.

```bash
git clone https://github.com/awaleha/wg-messenger.git
cd wg-messenger
make build

# 1. Create this node's config (paths, interface, ports have defaults)
./bin/wgmsg init --name alice --ip 10.44.0.2

# 2. Generate a WireGuard key pair (private key -> file, public key -> stdout)
./bin/wgmsg wg keygen

# 3. Register a peer (its WireGuard IP and public key)
./bin/wgmsg peer add bob --ip 10.44.0.3 --pubkey <bob-public-key>

# 4. Render the WireGuard config and bring the interface up (needs root)
./bin/wgmsg wg genconf
./bin/wgmsg up

# 5. Run the daemon (binds 10.44.0.2:7777 from the config)
./bin/wgmsg daemon

# 6. In another terminal
./bin/wgmsg send bob "hello over wireguard"
./bin/wgmsg inbox
./bin/wgmsg chat bob
./bin/wgmsg doctor
```

The quickest end-to-end check is the two-node demo, which builds the whole topology on one machine:

```bash
make build
make demo-up
make demo-send
make demo-down
```

See [docs/demo.md](docs/demo.md).

## Commands

| Command | Description |
|---|---|
| `wgmsg init --name <name> --ip <wg-ip> [--interface wg-msg0] [--listen-port 7777] [--endpoint host:port] [--force]` | Create the node config; refuses to overwrite without `--force` |
| `wgmsg wg keygen [--force]` | Generate a WireGuard key pair; writes the private key (0600) and prints the public key |
| `wgmsg wg show-peer-block [peer]` | Print a safe `[Peer]` block for this node (or a named peer); never prints the private key |
| `wgmsg wg genconf` | Render the WireGuard config from local config and the peer registry |
| `wgmsg up` / `wgmsg down` | Run `wg-quick up` / `wg-quick down` on the generated config |
| `wgmsg peer add <name> --ip <ip> [--port 7777] [--pubkey <key>]` | Add a peer (validates name, IP, port, key) |
| `wgmsg peer list` | List peers |
| `wgmsg peer remove <name>` | Remove a peer |
| `wgmsg peer status <name>` | Show peer details and probe reachability |
| `wgmsg daemon [--listen addr] [--log path]` | Run the TCP daemon; refuses unspecified bind addresses; warns on WireGuard IP mismatch |
| `wgmsg send <peer> <message>` | Look up the peer and send one JSON message to `<peer wg_ip>:<port>` |
| `wgmsg inbox [--limit 20]` | Show recent inbound messages |
| `wgmsg chat <peer> [--limit 50]` | Show messages with a peer in both directions |
| `wgmsg doctor` | Diagnose config, database, WireGuard, daemon, and peers |
| `wgmsg version` | Print the CLI version |

`--config <path>` is a global flag; `WGMSG_CONFIG` sets the default path.

## Configuration

`wgmsg init` writes `~/.config/wg-messenger/config.yaml` (directory 0700, file 0600):

```yaml
node:
  name: alice
  wg_interface: wg-msg0
  wg_ip: 10.44.0.2
  listen_port: 7777
store:
  path: ~/.local/share/wg-messenger/messages.db
wireguard:
  config_path: ~/.config/wg-messenger/wg-msg0.conf
  private_key_path: ~/.config/wg-messenger/private.key
  listen_port: 51820
  keepalive: 25
```

Optional `wireguard.endpoint` overrides the peer endpoint used by `wg genconf` (default: each peer's `wg_ip:51820`); optional `wireguard.allowed_ips` overrides the per-peer `/32` AllowedIPs. Missing fields get defaults on load.

## Security model

- **Transport security:** WireGuard encrypts and authenticates traffic between peers. `wg-messenger` does not implement WireGuard cryptography; key generation derives X25519 public keys, and config generation is delegated to system `wg-quick`.
- **Current state:** the messenger transport is plain TCP carrying JSON; it is meant to run only inside the private WireGuard network and on a specific WireGuard IP. The daemon refuses `0.0.0.0` and warns when the listen IP does not match `node.wg_ip`.
- **Unknown senders:** the daemon stores messages from any sender that reaches the listener. The network-level allow-list is WireGuard's peer list. App-level sender allow-listing is not enforced yet.
- **Message integrity and replays:** WireGuard protects transport integrity and replay; message IDs plus SQLite primary-key dedupe prevent duplicate storage.
- **Local compromise:** out of scope. The store and logs are not encrypted at rest.
- **Lost device:** remove the peer from the WireGuard configuration.

Full table in [docs/threat-model.md](docs/threat-model.md).

## Development

```bash
make build   # build bin/wgmsg
make test    # go test ./...
make race    # go test -race ./...
make vet     # go vet ./...
make fmt     # go fmt ./...
make demo-up / make demo-send / make demo-down
```

Tests use temporary directories and databases, loopback listeners, and injected fakes; they never touch real config directories or require WireGuard.

## Roadmap

- [x] Project setup
- [x] TCP transport and JSON message protocol
- [x] Cobra CLI (`init`, `send`, `daemon`, `inbox`, `chat`, `peer`, `wg`, `up`, `down`, `doctor`, `version`)
- [x] SQLite message storage and peer registry
- [x] Config files
- [x] WireGuard key and config generation
- [x] Daemon bound to the WireGuard IP
- [x] `doctor` diagnostics
- [x] Two-node network-namespace demo
- [x] Tests and GitHub Actions CI
- [x] Documentation (README, architecture, WireGuard model, threat model, demo)
- [ ] Delivery acknowledgements and offline queue/retry
- [ ] Release polish (LICENSE, CHANGELOG, SECURITY, CONTRIBUTING, release builds)
- [ ] Deeper networking labs: WireGuard internals, TUN/netlink, NAT traversal

## Documentation

- [docs/architecture.md](docs/architecture.md)
- [docs/wireguard-model.md](docs/wireguard-model.md)
- [docs/threat-model.md](docs/threat-model.md)
- [docs/demo.md](docs/demo.md)
- [examples/two-node-demo/README.md](examples/two-node-demo/README.md)

## Links

- Project page: <https://awalehassan.com/work/wg-messenger>
- Author: [Awale Hassan](https://awalehassan.com)
