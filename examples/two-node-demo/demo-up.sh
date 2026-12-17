#!/usr/bin/env bash
# Bring up a two-node WireGuard demo on one Linux machine using network namespaces.
# alice and bob each get their own namespace, a WireGuard interface, and a wgmsg daemon.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BIN="$ROOT/bin/wgmsg"
RUN="${WGMSG_DEMO_DIR:-/tmp/wg-messenger-demo}"
NS_A="wgmsg-alice"
NS_B="wgmsg-bob"
UNDERLAY_A="192.168.44.2"
UNDERLAY_B="192.168.44.3"
WG_A="10.44.0.2"
WG_B="10.44.0.3"
WG_PORT="51820"

die() { echo "demo-up: $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "must run as root (creates network namespaces); use make demo-up"
command -v ip >/dev/null || die "iproute2 (ip) is required"
command -v wg >/dev/null || die "wireguard-tools (wg) is required"
command -v wg-quick >/dev/null || die "wireguard-tools (wg-quick) is required"
[[ -x "$BIN" ]] || die "build the binary first: make build"

# Start clean if a previous run left state behind.
"$ROOT/examples/two-node-demo/demo-down.sh" >/dev/null 2>&1 || true
rm -rf "$RUN"
mkdir -p "$RUN/alice" "$RUN/bob"

# Each node gets its own HOME so config, keys, database, and logs stay isolated.
HOME="$RUN/alice" "$BIN" init --name alice --ip "$WG_A" --endpoint "$UNDERLAY_B:$WG_PORT" >/dev/null
HOME="$RUN/bob" "$BIN" init --name bob --ip "$WG_B" --endpoint "$UNDERLAY_A:$WG_PORT" >/dev/null

# keygen writes the private key under the node's HOME and prints the public key.
ALICE_PUB=$(HOME="$RUN/alice" "$BIN" wg keygen 2>/dev/null)
BOB_PUB=$(HOME="$RUN/bob" "$BIN" wg keygen 2>/dev/null)

HOME="$RUN/alice" "$BIN" peer add bob --ip "$WG_B" --pubkey "$BOB_PUB" >/dev/null
HOME="$RUN/bob" "$BIN" peer add alice --ip "$WG_A" --pubkey "$ALICE_PUB" >/dev/null

HOME="$RUN/alice" "$BIN" wg genconf >/dev/null
HOME="$RUN/bob" "$BIN" wg genconf >/dev/null

# Underlay: two namespaces joined by a veth pair.
ip netns add "$NS_A"
ip netns add "$NS_B"
ip link add veth-alice type veth peer name veth-bob
ip link set veth-alice netns "$NS_A"
ip link set veth-bob netns "$NS_B"
ip -n "$NS_A" addr add "$UNDERLAY_A/24" dev veth-alice
ip -n "$NS_A" link set veth-alice up
ip -n "$NS_A" link set lo up
ip -n "$NS_B" addr add "$UNDERLAY_B/24" dev veth-bob
ip -n "$NS_B" link set veth-bob up
ip -n "$NS_B" link set lo up

# Bring up each node's WireGuard interface from its generated config.
ip netns exec "$NS_A" env HOME="$RUN/alice" "$BIN" up >/dev/null
ip netns exec "$NS_B" env HOME="$RUN/bob" "$BIN" up >/dev/null

# One daemon per namespace, bound to that node's WireGuard IP.
ip netns exec "$NS_A" env HOME="$RUN/alice" "$BIN" daemon --log "$RUN/alice/daemon.log" >"$RUN/alice/daemon.out" 2>&1 &
echo $! > "$RUN/alice/daemon.pid"
ip netns exec "$NS_B" env HOME="$RUN/bob" "$BIN" daemon --log "$RUN/bob/daemon.log" >"$RUN/bob/daemon.out" 2>&1 &
echo $! > "$RUN/bob/daemon.pid"
sleep 1

echo "demo up:"
echo "  alice: namespace $NS_A, WireGuard $WG_A ($(basename "$RUN/alice") or just alice), underlay $UNDERLAY_A"
echo "  bob:   namespace $NS_B, WireGuard $WG_B, underlay $UNDERLAY_B"
echo "next: make demo-send"
