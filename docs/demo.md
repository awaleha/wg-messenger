# Demo

There are two ways to try `wg-messenger`: a quick single-host TCP flow that needs no WireGuard, and the full two-node WireGuard demo on one Linux machine using network namespaces.

## Single-host TCP flow (no WireGuard)

This exercises the CLI, store, peer registry, and daemon over loopback. It does not create a WireGuard interface, so `doctor` will report the interface checks as failed while the daemon and peer checks pass.

```bash
make build
export HOME=$(mktemp -d)          # keep config, keys, and database out of your real home

./bin/wgmsg init --name alice --ip 127.0.0.1 --listen-port 17777
PUB=$(./bin/wgmsg wg keygen 2>/dev/null)
./bin/wgmsg peer add bob --ip 127.0.0.1 --port 17777 --pubkey "$PUB"
./bin/wgmsg wg genconf
cat "$HOME/.config/wg-messenger/wg-msg0.conf"

./bin/wgmsg daemon --listen 127.0.0.1:17777 &
sleep 0.5
./bin/wgmsg send bob "hello local"
./bin/wgmsg chat bob
./bin/wgmsg inbox
./bin/wgmsg peer status bob
./bin/wgmsg doctor        # interface checks fail: no wg-msg0 here
kill %1
```

`chat bob` shows the outbound message and the stored inbound copy. `inbox` may print `inbox is empty` if it runs before the daemon finishes storing the inbound row.

## Two-node WireGuard demo

Prerequisites:

- Linux with WireGuard support (kernel module or built-in; Linux 5.6+ has it)
- `iproute2` (`ip`) and `wireguard-tools` (`wg`, `wg-quick`)
- root, because the demo creates network namespaces and WireGuard interfaces
- the binary built with `make build`

```bash
make build
make demo-up
make demo-send
make demo-down
```

What `demo-up.sh` does:

1. Creates isolated node homes under `/tmp/wg-messenger-demo/{alice,bob}` (override with `WGMSG_DEMO_DIR`).
2. Runs `wgmsg init` for each node: alice `10.44.0.2`, bob `10.44.0.3`, endpoints set to the other node's underlay address.
3. Generates a key pair per node and registers each node's public key in the other's peer registry.
4. Renders each node's `wg-quick` config with `wgmsg wg genconf`.
5. Creates namespaces `wgmsg-alice` and `wgmsg-bob` joined by a veth pair with underlay addresses `192.168.44.2/24` and `192.168.44.3/24`.
6. Brings up `wg-msg0` inside each namespace with `wgmsg up` (which runs `wg-quick up`).
7. Starts `wgmsg daemon` inside each namespace, bound to that node's WireGuard IP.

What `demo-send.sh` does:

1. From bob's namespace, `wgmsg send alice "hello from bob over wireguard"` connects to `10.44.0.2:7777` through bob's `wg-msg0` tunnel.
2. Prints alice's `inbox`, proving the message stored on alice's side.
3. Sends the reverse direction and prints bob's `inbox` and `chat alice`.
4. Runs `wg show wg-msg0` in alice's namespace to show the peer and handshake.

`demo-down.sh` kills both daemons, deletes both namespaces (which removes the veth pair and WireGuard interfaces), and deletes `/tmp/wg-messenger-demo`. It is safe to run when nothing is up.

## Troubleshooting

- `must run as root` — the scripts create namespaces; run them through `make`, which uses `sudo`.
- `wireguard-tools (wg) is required` — install the `wireguard-tools` package.
- `wg-quick up ... failed` — check that the kernel supports WireGuard (`modprobe wireguard` on older kernels) and that you are root.
- `ip netns exec` cannot find the namespace — run `make demo-down` then `make demo-up` to reset.
- Peers show as unreachable in `wgmsg doctor` — make sure the daemons are running and the WireGuard interface is up in that namespace (`ip netns exec wgmsg-alice wg show`).
- The demo scripts are not run in CI; CI runs the unit and loopback integration tests only.
