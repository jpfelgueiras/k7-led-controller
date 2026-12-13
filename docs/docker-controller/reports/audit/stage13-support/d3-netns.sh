#!/bin/bash
# Disposable-guest-only simulator topology for Stage 13 D3.
# This script must not be copied to or run on k7-controller or Proxmox.
set -euo pipefail

readonly EXPECTED_HOST="k7-controller-validation"
readonly CONT_IF="k7-ctl0"
readonly SIM_IF="k7-sim0"
readonly SIM_NS="k7-sim"
readonly NFT_TABLE="k7_stage13"
readonly MARKER="/run/k7-stage13-net.active"
readonly SIM_IP="198.18.47.2"
readonly CONT_IP="198.18.47.1/30"
CREATED=0

die() {
    echo "ERROR: $*" >&2
    if [[ "$CREATED" == "1" ]]; then cleanup_created || echo "WARNING: cleanup incomplete; revert the disposable VM snapshot" >&2; fi
    exit 1
}
require_disposable() {
    [[ "${K7_STAGE13_DISPOSABLE:-}" == "YES" ]] || die "set K7_STAGE13_DISPOSABLE=YES only after manual isolation/snapshot verification"
    [[ "$(hostname)" == "$EXPECTED_HOST" ]] || die "expected hostname $EXPECTED_HOST, got $(hostname)"
    [[ "$(id -u)" == "0" ]] || die "run as root inside the verified disposable guest"
    local virt
    virt="$(systemd-detect-virt --vm 2>/dev/null || true)"
    [[ "$virt" == "kvm" || "$virt" == "qemu" ]] || die "expected disposable KVM/QEMU VM, detected '$virt'"
}
cleanup_created() {
    if nft list table inet "$NFT_TABLE" >/dev/null 2>&1; then nft delete table inet "$NFT_TABLE"; fi
    if ip netns list | awk '{print $1}' | grep -Fxq "$SIM_NS"; then ip netns del "$SIM_NS"; fi
    if ip link show "$CONT_IF" >/dev/null 2>&1; then ip link del "$CONT_IF"; fi
    if nft list table inet "$NFT_TABLE" >/dev/null 2>&1; then echo "ERROR: nft table remains after cleanup" >&2; return 1; fi
    if ip netns list | awk '{print $1}' | grep -Fxq "$SIM_NS"; then echo "ERROR: simulator namespace remains after cleanup" >&2; return 1; fi
    if ip link show "$CONT_IF" >/dev/null 2>&1; then echo "ERROR: controller veth remains after cleanup" >&2; return 1; fi
    rm -f "$MARKER"
    CREATED=0
}
abort_up() {
    status=$?
    trap - ERR INT TERM
    cleanup_created
    exit "$status"
}
abort_signal() {
    trap - ERR INT TERM
    cleanup_created
    exit 130
}

require_disposable
[[ $# == 1 ]] || die "usage: $0 up|down"

case "$1" in
up)
    [[ ! -e "$MARKER" ]] || die "active marker exists; inspect/revert rather than re-create"
    ! ip link show "$CONT_IF" >/dev/null 2>&1 || die "$CONT_IF already exists"
    ! ip netns list | awk '{print $1}' | grep -Fxq "$SIM_NS" || die "$SIM_NS already exists"
    ! nft list table inet "$NFT_TABLE" >/dev/null 2>&1 || die "nft table $NFT_TABLE already exists"
    umask 077
    printf 'host=%s\ncreated_utc=%s\n' "$EXPECTED_HOST" "$(date -u +%FT%TZ)" > "$MARKER"
    CREATED=1
    trap abort_up ERR
    trap abort_signal INT TERM
    ip netns add "$SIM_NS"
    ip link add "$CONT_IF" type veth peer name "$SIM_IF"
    ip link set "$SIM_IF" netns "$SIM_NS"
    ip addr add "$CONT_IP" dev "$CONT_IF"
    ip link set "$CONT_IF" up
    ip -n "$SIM_NS" addr add "$SIM_IP/30" dev "$SIM_IF"
    ip -n "$SIM_NS" link set lo up
    ip -n "$SIM_NS" link set "$SIM_IF" up
    nft add table inet "$NFT_TABLE"
    nft add chain inet "$NFT_TABLE" output '{ type filter hook output priority -50; policy accept; }'
    nft add rule inet "$NFT_TABLE" output tcp dport 8266 oifname '!=' "$CONT_IF" counter drop
    nft add rule inet "$NFT_TABLE" output tcp dport 8266 ip daddr '!=' "$SIM_IP" counter drop
    ip route get "$SIM_IP" | tee /dev/stderr | grep -F "dev $CONT_IF" | grep -F "src 198.18.47.1" >/dev/null \
        || die "simulator route does not select the dedicated test veth"
    [[ "$(sysctl -n net.ipv4.ip_forward)" == "0" ]] || die "IPv4 forwarding is enabled; stop and revert the disposable VM"
    echo "D3 simulator namespace ready; no default route, bridge, NAT, or forwarding was added."
    ;;
down)
    [[ -f "$MARKER" ]] || die "active marker absent; refusing to remove resources"
    grep -Fxq "host=$EXPECTED_HOST" "$MARKER" || die "marker host mismatch"
    CREATED=1
    cleanup_created
    echo "Removed only the Stage 13 simulator namespace, veth, and nft table."
    ;;
*) die "usage: $0 up|down" ;;
esac
