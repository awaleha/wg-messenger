# Two-node WireGuard demo

Run `wg-messenger` between two simulated machines on one Linux host using network namespaces.

## Topology

```text
namespace wgmsg-alice                         namespace wgmsg-bob
┌─────────────────────────────┐               ┌─────────────────────────────┐
│ wg-msg0  10.44.0.2/32       │               │ wg-msg0  10.44.0.3/32       │
│   │ WireGuard tunnel         │               │   │ WireGuard tunnel         │
│   ▼                          │               │   ▼                          │
│ wgmsg daemon 10.44.0.2:7777  │               │ wgmsg daemon 10.44.0.3:7777  │
│                              │               │                              │
│ veth-alice 192.168.44.2/24   │               │ veth-bob 192.168.44.3/24     │
└──────────────┬───────────────┘               └───────────────┬──────────────┘
               └───────────────── veth pair ──────────────────┘
                      WireGuard UDP 51820 travels over the underlay
```

## Prerequisites

- Linux with WireGuard support (kernel 5.6+ or the wireguard module)
- `iproute2` (`ip`) and `wireguard-tools` (`wg`, `wg-quick`)
- root (the scripts create namespaces and interfaces)
- binary built at `bin/wgmsg` (`make build`)

## Run

From the repository root:

```bash
make build
make demo-up
make demo-send
make demo-down
```

Or with sudo directly:

```bash
sudo ./examples/two-node-demo/demo-up.sh
sudo ./examples/two-node-demo/demo-send.sh
sudo ./examples/two-node-demo/demo-down.sh
```

## What each script does

- `demo-up.sh`: initializes isolated node homes under `${WGMSG_DEMO_DIR:-/tmp/wg-messenger-demo}`, generates keys, registers peers, generates WireGuard configs, creates the two namespaces and veth pair, brings up `wg-msg0` in each namespace, and starts one daemon per namespace.
- `demo-send.sh`: sends a message in each direction, prints the receiving node's `inbox`, prints bob's `chat alice`, and shows `wg show wg-msg0` in alice's namespace.
- `demo-down.sh`: kills the daemons, deletes the namespaces, removes a leftover host veth if present, and deletes the run directory.

## Notes

- Nothing here needs a public domain or real network; the underlay is a veth pair and the tunnel is real WireGuard.
- `WGMSG_DEMO_DIR` overrides the run directory if `/tmp/wg-messenger-demo` is not what you want.
- These scripts are for local demonstration and are not executed by CI.
