#!/usr/bin/env python3
"""One-shot, read-only K7 state query; sends only upstream READ_ALL (0x1008)."""
import argparse
import ipaddress
import json
import os
import socket
import sys
import time
from datetime import datetime, timezone

REQUEST = bytes.fromhex("aa a5 10 08 bb")
RESPONSE = b"\xab\xaa"
CHANNELS = 6
ROWS = 24
MAX_NAME = 11
MAX_ECHO = 32
MAX_FRAME = 4 + CHANNELS + 1 + ROWS * 8 + 1 + MAX_NAME + 1
MAX_READ = MAX_ECHO + MAX_FRAME
CHANNEL_NAMES = ["white", "royal_blue", "green", "uv", "cyan", "red"]


def get_state_frame(stream):
    last_start = min(MAX_ECHO, len(stream) - 2)
    for start in range(max(0, last_start + 1)):
        if stream[start : start + 2] != RESPONSE:
            continue
        header_end = start + 4 + CHANNELS + 1
        if len(stream) < header_end:
            continue
        row_count = stream[start + 4 + CHANNELS]
        if row_count > ROWS:
            continue
        name_pos = header_end + row_count * 8 + 1
        for name_len in range(MAX_NAME + 1):
            terminator = name_pos + name_len
            if terminator >= len(stream):
                break
            if stream[terminator] == 0xBB:
                return stream[start : terminator + 1]
    return None


def decode_state(frame, raw_stream):
    if len(frame) < 4 + CHANNELS + 1 + 1 + 1 or len(frame) > MAX_FRAME:
        raise ValueError(f"state frame length out of bounds: {len(frame)}")
    if frame[:2] != RESPONSE or frame[-1] != 0xBB:
        raise ValueError("bad state frame marker or terminator")
    pos = 4
    manual = list(frame[pos : pos + CHANNELS])
    pos += CHANNELS
    if any(v > 100 for v in manual):
        raise ValueError("manual channel value out of supported range")
    count = frame[pos]
    pos += 1
    if count != ROWS:
        raise ValueError(f"lamp returned {count} of {ROWS} rows; refusing partial backup")
    schedule = []
    previous_minute = -1
    for index in range(count):
        row = frame[pos : pos + 8]
        if len(row) != 8:
            raise ValueError("truncated schedule row")
        hour, minute = row[0], row[1]
        minute_of_day = hour * 60 + minute
        channels = list(row[2:])
        if hour > 23 or minute > 59 or minute_of_day <= previous_minute:
            raise ValueError(f"invalid or unsorted time at schedule row {index}")
        if any(v > 100 for v in channels):
            raise ValueError(f"schedule channel out of range at row {index}")
        previous_minute = minute_of_day
        schedule.append(
            {
                "minute_of_day": minute_of_day,
                "time": f"{hour:02d}:{minute:02d}",
                "channels": dict(zip(CHANNEL_NAMES, channels)),
            }
        )
        pos += 8
    auto_mode = frame[pos] != 0
    pos += 1
    name = frame[pos:-1].split(b"\0", 1)[0].decode("ascii", errors="strict")
    normalized = name.lower().replace(" ", "").replace("-", "").replace("_", "")
    if "k7pro" in normalized:
        family = "K7 Pro (generic; V4 not established by this protocol response)"
    elif "k7mini" in normalized:
        family = "K7 Mini"
    else:
        raise ValueError(f"unrecognized lamp name {name!r}")
    return {
        "observed_at_utc": datetime.now(timezone.utc).isoformat(),
        "read_only": True,
        "request_command": "0x1008",
        "request_frame_hex": REQUEST.hex(),
        "raw_response_stream_hex": raw_stream.hex(),
        "model_name": name,
        "model_family": family,
        "manual_channels": dict(zip(CHANNEL_NAMES, manual)),
        "auto_mode": auto_mode,
        "schedule_rows": schedule,
        "write_acknowledgement": "not applicable; no write command sent",
    }


def parse_ip(value, label):
    try:
        address = ipaddress.ip_address(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError(f"{label} must be an IPv4 literal") from exc
    if address.version != 4 or any(
        [address.is_unspecified, address.is_loopback, address.is_multicast, address.is_link_local, address == ipaddress.IPv4Address("255.255.255.255")]
    ):
        raise argparse.ArgumentTypeError(f"{label} must be a specific unicast IPv4 address")
    return str(address)


def write_backup(path, payload):
    flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL
    if hasattr(os, "O_NOFOLLOW"):
        flags |= os.O_NOFOLLOW
    fd = os.open(path, flags, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as output:
        json.dump(payload, output, indent=2, sort_keys=True)
        output.write("\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--host", required=True, type=lambda s: parse_ip(s, "host"))
    parser.add_argument("--port", type=int, default=8266)
    parser.add_argument("--bind-ip", type=lambda s: parse_ip(s, "bind-ip"))
    parser.add_argument("--timeout", type=float, default=5.0)
    parser.add_argument("--output", help="optional new JSON backup file (created mode 0600, never overwritten)")
    args = parser.parse_args()
    if not 1 <= args.port <= 65535:
        parser.error("port must be 1..65535")
    if not 1.0 <= args.timeout <= 5.0:
        parser.error("timeout must be 1..5 seconds")

    source = (args.bind_ip, 0) if args.bind_ip else None
    deadline = time.monotonic() + args.timeout
    stream = bytearray()
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as conn:
        conn.settimeout(args.timeout)
        if source:
            conn.bind(source)
        conn.connect((args.host, args.port))
        conn.sendall(REQUEST)
        while len(stream) < MAX_READ:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise TimeoutError("overall response deadline expired")
            conn.settimeout(remaining)
            chunk = conn.recv(min(64, MAX_READ - len(stream)))
            if not chunk:
                raise RuntimeError("lamp closed before a complete state frame")
            stream.extend(chunk)
            frame = get_state_frame(stream)
            if frame is not None:
                payload = decode_state(frame, bytes(stream))
                if args.output:
                    write_backup(args.output, payload)
                    payload["backup_file"] = args.output
                    payload["backup_mode"] = "0600"
                print(json.dumps(payload, indent=2, sort_keys=True))
                return
    raise RuntimeError("no complete K7 state frame within bounded response limit")


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, ValueError) as exc:
        print(f"read-only probe failed: {exc}", file=sys.stderr)
        raise SystemExit(1)
