# Threat model

`wg-messenger` assumes it runs inside a private WireGuard network and does not implement its own cryptography. This table states what is protected by what, and what the current MVP does not enforce.

| Topic | Current model |
|---|---|
| Transport security | WireGuard encrypts and authenticates all traffic between peers (UDP, Curve25519, ChaCha20-Poly1305, BLAKE2s). The app's TCP/JSON transport is unencrypted on its own and is only safe inside the tunnel or on loopback. |
| Unknown senders | The network-level allow-list is WireGuard's peer list: a host without the right key cannot complete a handshake. At the app layer the MVP daemon accepts and stores messages from any sender that reaches its listener; it does not yet reject senders missing from the peer registry. |
| Message tampering | Handled by the WireGuard transport: packets are authenticated end to end, so modified ciphertext is dropped. There is no separate app-level signature. |
| Local compromise | Out of scope. The private key is stored in a 0600 file inside a 0700 directory, the config is 0600, and the SQLite database and log files are not encrypted at rest. Anyone with read access to the user's files has the key and history. |
| Lost device | Remove the peer's entry from the WireGuard configuration of every other node (and remove the device from any peer registry/control plane). The messenger has no remote wipe or revocation. |
| Replay / duplicates | WireGuard's transport rejects replayed packets. At the app layer, each message carries a UUID ID and SQLite enforces `PRIMARY KEY (id)` with `ON CONFLICT DO NOTHING`, so a re-sent message is stored once. The receiver does not expunge old IDs; dedupe lasts as long as the database row exists. |

## Exposure choices in the code

- `wgmsg daemon` refuses to bind `0.0.0.0`, `::`, or an empty host. It must be given a specific WireGuard IP (`node.wg_ip` by default).
- If `--listen` names an IP other than `node.wg_ip`, the daemon logs a warning and continues (useful for local testing on `127.0.0.1`).
- `wgmsg wg show-peer-block` prints only the public key and AllowedIPs; private keys never appear in peer blocks, logs, or config output.
- `wgmsg wg keygen` refuses to overwrite an existing private key without `--force`.
- Peer public keys, IPs, ports, and names are validated before insertion.
- `doctor` treats config, database, WireGuard config, interface, interface IP, and daemon reachability as critical (non-zero exit when they fail); an unreachable peer is a warning.

## Known gaps (MVP)

- No app-level sender allow-listing: unknown senders are stored. Planned as a follow-up.
- No delivery acknowledgements or offline queue yet: `send` reports `sent` once the TCP write succeeds, not once the receiver stored it.
- No at-rest encryption for messages, config, or logs.
- Message bodies are written to the daemon log.
- No rate limiting or message size limit; `handleConnection` reads one JSON message per connection with a 10 second read deadline.
- No key rotation flow; keys are generated once per node and rotated by hand (`wgmsg wg keygen --force` and re-sharing peer blocks).
