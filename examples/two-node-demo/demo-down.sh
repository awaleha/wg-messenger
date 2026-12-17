#!/usr/bin/env bash
# Tear down demo daemons and namespaces. Safe to run when nothing is up.
set -uo pipefail

RUN="${WGMSG_DEMO_DIR:-/tmp/wg-messenger-demo}"
NS_A="wgmsg-alice"
NS_B="wgmsg-bob"

# Stop daemons started by demo-up.sh.
for f in "$RUN/alice/daemon.pid" "$RUN/bob/daemon.pid"; do
  if [[ -f "$f" ]]; then
    pid=$(cat "$f")
    kill "$pid" 2>/dev/null || true
    rm -f "$f"
  fi
done

# Remove namespaces (this also removes interfaces inside them).
for ns in "$NS_A" "$NS_B"; do
  if [[ -d "/run/netns/$ns" ]]; then
    ip netns pids "$ns" 2>/dev/null | xargs -r kill 2>/dev/null || true
    ip netns del "$ns" 2>/dev/null || true
  fi
done

# Clean up a host-side veth left by a partial setup.
ip link del veth-alice 2>/dev/null || true

rm -rf "$RUN"
echo "demo down: namespaces and processes cleaned up"
