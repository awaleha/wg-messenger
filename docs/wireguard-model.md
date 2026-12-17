# WireGuard model

`wg-messenger` uses WireGuard as its private network layer. This document explains the model the code assumes: what WireGuard provides, what the app provides, and where the boundary sits.

## What WireGuard provides

- An encrypted, authenticated UDP tunnel between peers, implemented by the kernel (or wireguard-go) using Curve25519, ChaCha20-Poly1305, BLAKE2s, and the Noise protocol.
- A virtual network interface (for example `wg-msg0`) with an IP address. Applications bind and connect to addresses on that interface exactly as they would on any other network interface.
- Peer configuration keyed by public keys: each peer has a public key, an allowed set of source IPs (`AllowedIPs`), an optional endpoint (`host:port`), and keepalive behaviour.
- Cryptokey routing: a peer's `AllowedIPs` acts as both a routing table entry and an ingress filter. Outbound packets to a matching IP are encrypted to that peer's public key; inbound packets are accepted only if the decrypted source IP matches the peer's `AllowedIPs`.

## What wg-messenger provides

- Key generation: `wgmsg wg keygen` creates a 32-byte Curve25519 private key with `crypto/rand`, clamps it the way WireGuard expects, derives the public key with `crypto/ecdh`, writes the private key to `wireguard.private_key_path` with mode 0600, and prints the public key. Keys are standard base64 `wg`-compatible keys.
- Config generation: `wgmsg wg genconf` renders a `wg-quick`-compatible config from local config plus the peer registry. Output is deterministic: peers are sorted by name (then IP), peers without a public key are skipped.
- Peer blocks: `wgmsg wg show-peer-block [peer]` prints a `[Peer]` block with the public key and `/32` (or `/128`) AllowedIPs. It never prints the private key.
- Interface lifecycle: `wgmsg up` and `wgmsg down` run `wg-quick up|down <config_path>`.
- Messaging on top: the daemon binds `node.wg_ip:listen_port`, and `wgmsg send` connects to `<peer.wg_ip>:<peer.port>`. Both addresses are WireGuard addresses.

The app does not implement WireGuard encryption, the Noise handshake, or packet transport. Those belong to WireGuard.

## Generated config shape

`wgmsg wg genconf` writes:

```ini
[Interface]
PrivateKey = <this node's private key>
Address = 10.44.0.2/32
ListenPort = 51820

[Peer]
# bob
PublicKey = <bob public key>
AllowedIPs = 10.44.0.3/32
Endpoint = 10.44.0.3:51820
PersistentKeepalive = 25
```

Field sources:

| Field | Source |
|---|---|
| `PrivateKey` | local private key file |
| `Address` | `node.wg_ip` as a host prefix (`/32` IPv4, `/128` IPv6) |
| `ListenPort` | `wireguard.listen_port` (default 51820) |
| `PublicKey` | peer registry entry `public_key` |
| `AllowedIPs` | `wireguard.allowed_ips` when set, else `<peer.wg_ip>/32` (or `/128`) |
| `Endpoint` | `wireguard.endpoint` when set (for example a server or the other namespace's underlay IP), else `<peer.wg_ip>:<wireguard.listen_port>` |
| `PersistentKeepalive` | `wireguard.keepalive` (default 25) |

`wireguard.endpoint` exists because an endpoint must be reachable *before* the tunnel is up. In the two-node demo it is set to the other node's underlay veth address. In a client/server topology it is the server's public address while peers still use `10.44.0.x` inside the tunnel.

## Two-node demo mapping

The demo (`examples/two-node-demo/`) builds two network namespaces connected by a veth pair:

- Underlay addresses: alice `192.168.44.2/24`, bob `192.168.44.3/24` on the veth pair.
- WireGuard addresses: alice `10.44.0.2`, bob `10.44.0.3` on `wg-msg0`.
- Alice's generated config has bob's underlay as its endpoint, and bob's has alice's.
- Each daemon binds its own WireGuard address (`10.44.0.2:7777`, `10.44.0.3:7777`).
- `wgmsg send alice ...` from bob connects to `10.44.0.2:7777`, which is routed through `wg-msg0`, encrypted as UDP to the endpoint, and decrypted inside alice's namespace.

## Where to go deeper

This document covers the configuration-level model the app relies on. For the protocol-level view (handshake messages, key rotation, cookies, packet formats, and WireGuard's AllowedIPs lookup) see the pending WireGuard internals milestone in the project plan and the primary sources:

- WireGuard protocol: <https://www.wireguard.com/protocol/>
- Donenfeld, "WireGuard: Next Generation Kernel Network Tunnel": <https://www.wireguard.com/papers/wireguard.pdf>
- wireguard-go: <https://git.zx2c4.com/wireguard-go/>
