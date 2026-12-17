#!/usr/bin/env bash
# Send messages in both directions between the two demo namespaces.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BIN="$ROOT/bin/wgmsg"
RUN="${WGMSG_DEMO_DIR:-/tmp/wg-messenger-demo}"
NS_A="wgmsg-alice"
NS_B="wgmsg-bob"

die() { echo "demo-send: $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "must run as root; use make demo-send"
[[ -d "/run/netns/$NS_A" && -d "/run/netns/$NS_B" ]] || die "demo is not up; run make demo-up first"

echo "== bob -> alice =="
ip netns exec "$NS_B" env HOME="$RUN/bob" "$BIN" send alice "hello from bob over wireguard"
sleep 0.3
ip netns exec "$NS_A" env HOME="$RUN/alice" "$BIN" inbox

echo "== alice -> bob =="
ip netns exec "$NS_A" env HOME="$RUN/alice" "$BIN" send bob "hello from alice over wireguard"
sleep 0.3
ip netns exec "$NS_B" env HOME="$RUN/bob" "$BIN" inbox

echo "== alice -> bob chat view =="
ip netns exec "$NS_B" env HOME="$RUN/bob" "$BIN" chat alice

echo "== wireguard handshake (alice) =="
ip netns exec "$NS_A" wg show wg-msg0
