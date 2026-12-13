#!/usr/bin/env bash
# Bounded guest-local D3 link outage. Run only in verified disposable VM 114.
set -euo pipefail

readonly EXPECTED_HOST=k7-controller-validation
readonly SIM_NS=k7-sim
readonly SIM_IF=k7-sim0
readonly MARKER=/run/k7-stage13-net.active
readonly LOG_DIR=/var/log/k7-stage13

die() { echo "ERROR: $*" >&2; exit 1; }
[[ ${K7_STAGE13_DISPOSABLE:-} == YES ]] || die "missing disposable-VM guard"
[[ $# == 1 ]] || die "usage: $0 HH:MM (Europe/Lisbon local boundary)"
[[ $1 =~ ^([01][0-9]|2[0-3]):[0-5][0-9]$ ]] || die "boundary must be a valid HH:MM time"
[[ $(hostname) == "$EXPECTED_HOST" ]] || die "wrong guest"
[[ $(id -u) == 0 ]] || die "run as root inside the disposable guest"
[[ -f "$MARKER" ]] || die "D3 network marker absent"
ip netns list | awk '{print $1}' | grep -Fxq "$SIM_NS" || die "D3 simulator namespace absent"
ip -n "$SIM_NS" link show "$SIM_IF" >/dev/null 2>&1 || die "simulator veth absent"
ip -n "$SIM_NS" route show default | grep -q . && die "simulator namespace has a default route"
[[ $(sysctl -n net.ipv4.ip_forward) == 0 ]] || die "IPv4 forwarding enabled"
[[ -d "$LOG_DIR" ]] || die "persistent log directory absent"

export TZ=Europe/Lisbon
readonly TARGET_BOUNDARY=$1
target=$(date -d "today $TARGET_BOUNDARY:00" +%s)
now=$(date +%s)
(( target > now )) || die "target boundary has passed; choose a fresh authorized run window"
(( target - now <= 300 )) || die "start this runner within five minutes of the target boundary"
start=$((target - 30))
umask 077
log="$LOG_DIR/d3-outage-$(date -u +%Y%m%dT%H%M%SZ).log"
set -o noclobber
touch "$log"
chmod 0600 "$log"
set +o noclobber
outage_open=0
record() {
    printf '%s\t%s\t%s\n' "$(date -u +%FT%T.%NZ)" "$(date +%FT%T.%N%:z)" "$1" | tee -a "$log"
}
restore_link() {
    if (( outage_open == 1 )); then
        ip -n "$SIM_NS" link set "$SIM_IF" up || true
        outage_open=0
        record "abort_restore_link_up" || true
    fi
}
trap restore_link EXIT
trap 'restore_link; exit 130' INT TERM HUP
record "waiting_for_local_${TARGET_BOUNDARY}_boundary"
while (( $(date +%s) < start )); do sleep 0.1; done
record "link_down_begin"
outage_open=1
ip -n "$SIM_NS" link set "$SIM_IF" down
record "link_down_complete"
sleep 60
record "link_up_begin"
ip -n "$SIM_NS" link set "$SIM_IF" up
outage_open=0
record "link_up_complete"
trap - EXIT INT TERM HUP
record "planned_60_second_outage_complete"
