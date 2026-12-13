#!/usr/bin/env python3
"""Bounded protocol simulator for the disposable D3 network-recovery run.

This process binds only to the caller-selected simulator address. It has no
route or socket for the physical K7, does not acknowledge lighting writes,
and records received command attempts without representing them as lamp ACKs.
"""

import argparse
import json
import signal
import socketserver
import sys
import threading
from datetime import datetime, timezone

START0, START1, END = 0xAA, 0xA5, 0xBB
RESP0, RESP1 = 0xAB, 0xAA
COMMAND_LENGTHS = {
    0x1003: 3,    # sync time
    0x1004: 1,    # change mode
    0x1005: 6,    # transient hand luminance
    0x1006: 6,    # transient preview luminance
    0x1007: 203,  # persistent all-set schedule
    0x1008: 0,    # read all
}
COMMAND_NAMES = {
    0x1003: "sync_time",
    0x1004: "change_mode",
    0x1005: "hand_luminance",
    0x1006: "preview_luminance",
    0x1007: "persistent_all_set",
    0x1008: "read_all",
}


def now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


class Recorder:
    def __init__(self, path):
        self.file = open(path, "a", encoding="utf-8", buffering=1)
        self.lock = threading.Lock()

    def write(self, event, **fields):
        row = {"observed_at_utc": now(), "event": event, **fields}
        with self.lock:
            self.file.write(json.dumps(row, sort_keys=True) + "\n")
            self.file.flush()

    def close(self):
        self.file.close()


def channels(value, field):
    try:
        result = [int(x) for x in value.split(",")]
    except ValueError as exc:
        raise argparse.ArgumentTypeError(f"{field}: expected six comma-separated integers") from exc
    if len(result) != 6 or any(x < 0 or x > 100 for x in result):
        raise argparse.ArgumentTypeError(f"{field}: expected six values in 0..100")
    return result


def state_frame(before, after, transition_hour):
    # Rows are complete and deterministic. Exactly one hour has the new
    # nonzero output; all other rows retain the prior nonzero output.
    body = bytearray((RESP0, RESP1, 0, 0))
    body.extend(before)
    body.append(24)
    for hour in range(24):
        body.extend((hour, 0))
        body.extend(after if hour == transition_hour else before)
    body.append(1)  # Auto mode.
    body.extend(b"K7 Pro")
    body.append(END)
    return bytes(body)


def read_exact(sock, length):
    chunks = bytearray()
    while len(chunks) < length:
        chunk = sock.recv(length - len(chunks))
        if not chunk:
            raise EOFError(f"connection closed after {len(chunks)} of {length} bytes")
        chunks.extend(chunk)
    return bytes(chunks)


class Handler(socketserver.BaseRequestHandler):
    def handle(self):
        self.request.settimeout(3.0)
        try:
            start = read_exact(self.request, 2)
            if start != bytes((START0, START1)):
                self.server.recorder.write("invalid_start", peer=str(self.client_address), hex=start.hex())
                return
            command_bytes = read_exact(self.request, 2)
            command = int.from_bytes(command_bytes, "big")
            payload_length = COMMAND_LENGTHS.get(command)
            if payload_length is None:
                self.server.recorder.write("unknown_command", peer=str(self.client_address), command_hex=f"0x{command:04x}")
                return
            payload = read_exact(self.request, payload_length)
            terminator = read_exact(self.request, 1)
            if terminator != bytes((END,)):
                self.server.recorder.write("invalid_terminator", peer=str(self.client_address), command=COMMAND_NAMES[command], hex=terminator.hex())
                return
            self.server.recorder.write(
                "command_received",
                peer=str(self.client_address),
                command=COMMAND_NAMES[command],
                command_hex=f"0x{command:04x}",
                payload_hex=payload.hex(),
                payload_values=list(payload),
                persistent=(command == 0x1007),
                acknowledgement="none; receipt is not a lamp acknowledgement",
            )
            if command == 0x1008:
                # The upstream read flow consumes this model echo before the
                # state response. The fixture name resolves to generic K7 Pro.
                self.request.sendall(bytes((RESP0, RESP1)) + b"K7 Pro" + bytes((END,)))
                self.request.sendall(self.server.state)
                self.server.recorder.write("state_response_sent", peer=str(self.client_address), rows=24, model="K7 Pro")
            # Other commands receive no response by design. The app must keep
            # output status unknown until a protocol ACK is established.
        except (ConnectionError, OSError, EOFError) as exc:
            self.server.recorder.write("connection_error", peer=str(self.client_address), error=str(exc))


class ReusableServer(socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--bind", required=True, help="simulator namespace IP, e.g. 198.18.47.2")
    parser.add_argument("--port", type=int, default=8266)
    parser.add_argument("--before", required=True, type=lambda s: channels(s, "--before"))
    parser.add_argument("--after", required=True, type=lambda s: channels(s, "--after"))
    parser.add_argument("--transition-hour", required=True, type=int, choices=range(24))
    parser.add_argument("--log", required=True)
    args = parser.parse_args()
    recorder = Recorder(args.log)
    server = ReusableServer((args.bind, args.port), Handler)
    server.recorder = recorder
    server.state = state_frame(args.before, args.after, args.transition_hour)
    recorder.write("simulator_started", bind=args.bind, port=args.port, model="K7 Pro", transition_hour=args.transition_hour,
                   before=args.before, after=args.after, acknowledgement="none")
    def request_shutdown(*_):
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, request_shutdown)
    signal.signal(signal.SIGINT, request_shutdown)
    try:
        server.serve_forever(poll_interval=0.2)
    finally:
        server.server_close()
        recorder.write("simulator_stopped")
        recorder.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
