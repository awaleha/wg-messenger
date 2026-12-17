# Architecture

`wg-messenger` is a small Go application with one long-running process (the daemon) and one-shot CLI commands that share a SQLite database and the same YAML config file.

## Components

| Package | Responsibility |
|---|---|
| `cmd/wgmsg` | Entrypoint; delegates to `internal/cli` and prints errors once. |
| `internal/cli` | Cobra commands and flags. Loads config and opens the store; holds no protocol logic. |
| `internal/config` | YAML config, defaults, validation (name, IP, ports, interface, endpoint, CIDR), `~` expansion, 0600 writes. |
| `internal/messages` | JSON envelope (`id`, `from`, `to`, `type`, `body`, `sent_at`), `NewTextMessage`, `Validate`, newline-delimited `Encode`/`Decode`. |
| `internal/transport` | `Send` (TCP dial with timeout, write one JSON message, close) and `Probe` (connect-and-close reachability check). |
| `internal/daemon` | TCP listener, goroutine per connection, validation, inbound persistence, `slog` logging, graceful shutdown. |
| `internal/store` | SQLite access (`modernc.org/sqlite`), `PRAGMA user_version` migrations, message and peer queries. |
| `internal/peers` | Peer model, validation (unique name, IP, port, public key), CRUD service over the store. |
| `internal/wireguard` | X25519 key generation/derivation, deterministic config rendering, safe peer blocks, 0600 file writes. |
| `internal/doctor` | Ordered diagnostic checks with fix hints and exit-code policy. |

## Message flow

Outbound (`wgmsg send <peer> <body>`):

1. Load config, open the store.
2. Look up the peer by name; unknown peers are an error.
3. Build a `messages.Message` with UUID, `from = node.name`, `to = peer.name`, UTC timestamp; validate it.
4. Insert an outbound row with status `queued`.
5. Dial `<peer.wg_ip>:<peer.port>` with a 5s timeout and write the JSON line.
6. On failure mark the row `failed` and return the error. On success mark it `sent` and update the peer's `last_seen_at`.
7. Print `sent: <id>`.

Inbound (`wgmsg daemon`):

1. Listen on `node.wg_ip:node.listen_port` (or `--listen`). Unspecified addresses such as `0.0.0.0` are refused; a listen IP that differs from `node.wg_ip` logs a warning.
2. Accept in a loop, one goroutine per connection, 10s read deadline.
3. Decode and validate one message. Malformed input or a bare connect-and-close logs and closes that connection; the listener keeps running.
4. Store inbound rows with `peer_id = msg.From`, status `received`, deduplicated by message ID.
5. Touch the matching peer row if the sender is registered.

Every message is logged to stderr and to the log file (default `daemon.log`) through `slog`.

## Storage

SQLite database at `store.path` (default `~/.local/share/wg-messenger/messages.db`). Migrations are applied on open and tracked with `PRAGMA user_version`.

```sql
CREATE TABLE messages (
  id TEXT PRIMARY KEY,
  peer_id TEXT,
  direction TEXT NOT NULL,      -- inbound | outbound
  body TEXT NOT NULL,
  status TEXT NOT NULL,         -- queued | sent | delivered | failed | received
  created_at DATETIME NOT NULL, -- fixed-width UTC text
  delivered_at DATETIME
);

CREATE TABLE peers (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE,
  public_key TEXT,
  wg_ip TEXT NOT NULL,
  port INTEGER NOT NULL DEFAULT 7777,
  created_at DATETIME NOT NULL,
  last_seen_at DATETIME
);
```

`peer_id` is the other party's name: the sender on inbound rows, the recipient on outbound rows. Duplicate message IDs are ignored by `ON CONFLICT(id) DO NOTHING`.

## Config

See the example in the README. Defaults are applied on load, so a minimal file with only `node.name` and `node.wg_ip` is valid. Paths beginning with `~` expand to the user's home directory.

## WireGuard boundary

`internal/wireguard` derives public keys from private keys with `crypto/ecdh` (X25519) and renders `wg-quick` INI text; it does not perform encryption, handshakes, or interface management itself. `wgmsg up`/`down` shell out to `wg-quick`. The daemon binds to the WireGuard IP, so the messenger only listens on the private interface address.

## Error handling and conventions

- Library functions return wrapped errors; only `main` exits non-zero for command errors.
- `doctor` uses an injectable `Env` for filesystem and network lookups so its logic is testable.
- `daemon.ServeListener` accepts a set of lifetimes via `context.Context`; `Run` wires signals to it.
- File permissions: config and key material 0600 in 0700 directories; the log file is 0644.

## Testing

- `internal/messages`: validation, encode/decode round trip, malformed JSON.
- `internal/store`: migrations idempotence, dedupe, inbox/chat ordering, status updates, peer CRUD.
- `internal/peers`: add/lookup/list/remove, duplicate rejection, validation.
- `internal/config`: write/load, permissions, overwrite protection, defaults, validation.
- `internal/transport`: send to loopback listener, unreachable peer, timeout bound, probe.
- `internal/wireguard`: RFC 7748 key vector, clamping, deterministic rendering, peer blocks never expose the private key, permissions.
- `internal/daemon`: listen address validation, inbound persistence, malformed connection does not stop the listener, clean shutdown.
- `internal/doctor`: missing config, all-green with fakes, critical failures, non-critical peer warning.

None of the tests require WireGuard or root.
