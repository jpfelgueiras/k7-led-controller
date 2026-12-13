#!/bin/bash
# Runs only the fixed eight-second C-35 helper hold in the verified disposable VM.
# This script must not be copied to or run on k7-controller or Proxmox.
set -euo pipefail
umask 077

readonly EXPECTED_HOST="k7-controller-validation"
readonly HELPER="/opt/k7-stage13/c35-clock-helper"
readonly HELPER_SHA256="7a76aa4e041e3a79cda12e88e073ad8b8728488cf5f2c694a95286c974973d5b"
readonly UNIT="k7-stage13-c35-hold"

die() { echo "ERROR: $*" >&2; exit 1; }
[[ "${K7_STAGE13_DISPOSABLE:-}" == "YES" ]] || die "set K7_STAGE13_DISPOSABLE=YES only after manual isolation/snapshot verification"
[[ "$(hostname)" == "$EXPECTED_HOST" ]] || die "expected hostname $EXPECTED_HOST, got $(hostname)"
[[ "$(systemd-detect-virt --vm 2>/dev/null || true)" == "kvm" || "$(systemd-detect-virt --vm 2>/dev/null || true)" == "qemu" ]] || die "not running inside the disposable KVM/QEMU guest"
[[ "$(id -u)" == "0" ]] || die "run as root inside the verified disposable guest"
[[ $# == 1 && "$1" == /* ]] || die "usage: $0 /absolute/new/evidence/c35-helper.jsonl"
readonly LOG="$1"
[[ ! -e "$LOG" && ! -L "$LOG" ]] || die "evidence path already exists; choose a new path"
[[ -f "$HELPER" && ! -L "$HELPER" ]] || die "helper must be a regular non-symlink file"
[[ "$(stat -c '%u:%g:%a' "$HELPER")" == "0:0:555" ]] || die "helper must be root:root mode 0555"
echo "$HELPER_SHA256  $HELPER" | sha256sum --check --status || die "prepared helper checksum mismatch"
systemctl is-active --quiet "$UNIT" && die "a unit with the fixed name is already active"

# The systemd manager supplies the independent runtime watchdog. At 12s it
# sends SIGTERM; the helper restores and exits nonzero. After 3s systemd may
# SIGKILL, in which case the operator must stop and revert the guest snapshot.
if systemd-run --system --unit="$UNIT" --collect --wait --pipe \
    --property=Type=exec \
    --property=User=10002 --property=Group=10002 \
    --property=CapabilityBoundingSet=CAP_SYS_TIME \
    --property=AmbientCapabilities=CAP_SYS_TIME \
    --property=NoNewPrivileges=yes \
    --property=PrivateNetwork=yes --property=PrivateDevices=yes --property=PrivateTmp=yes \
    --property=ProtectSystem=strict --property=ProtectHome=yes \
    --property=ProtectKernelTunables=yes --property=ProtectKernelModules=yes \
    --property=ProtectControlGroups=yes --property=ProtectProc=invisible \
    --property=RestrictSUIDSGID=yes --property=UMask=0077 \
    --property=RuntimeMaxSec=12s --property=TimeoutStopSec=3s \
    "$HELPER" hold-unsync 8s > "$LOG" 2>&1; then
    echo "helper completed normally; inspect JSONL restore record and service properties before any continuation"
else
    rc=$?
    echo "helper/watchdog failed (exit $rc); preserve $LOG, perform read-only diagnosis only, stop and revert the guest snapshot; do not reinject" >&2
    exit "$rc"
fi

[[ -s "$LOG" ]] || die "empty helper evidence log"
chmod 0600 "$LOG"
echo "Captured helper evidence at $LOG; verify the final restored status and systemd service properties before deciding pass/fail."
