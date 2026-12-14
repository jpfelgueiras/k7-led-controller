"""Focused A0 tests. No physical target, association, or controller startup."""
from contextlib import ExitStack
import importlib.machinery
import importlib.util
import json
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

RUNNER = Path(__file__).with_name("k7-gate-a")
loader = importlib.machinery.SourceFileLoader("gate_a0", str(RUNNER))
spec = importlib.util.spec_from_loader(loader.name, loader)
a0 = importlib.util.module_from_spec(spec)
loader.exec_module(a0)


def fixture(name=b"K7 Pro"):
    rows = b"".join(bytes((hour, 0, 10, 20, 0, 0, 10, 0)) for hour in range(24))
    return b"\xac\xaa" + name + b"\xbb\xab\xaa\x00\x00" + bytes(6) + bytes((24,)) + rows + b"\x01" + name + b"\xbb"


def sheet():
    from datetime import datetime, timedelta, timezone

    return {
        "approved": a0.POLICY, "approval_ref": "synthetic decision", "operator": "fixture",
        "expires_utc": (datetime.now(timezone.utc) + timedelta(minutes=5)).isoformat(),
        "machine_id": "fixture", "boot_id": "fixture", "wifi": "a0wifi", "management": "a0lan",
        "ifindex": 2, "ssid": "fixture", "bssid": "02:00:00:00:00:02", "source": "192.168.4.2/24",
        "host": a0.HOST, "port": a0.PORT, "security": "open", "password_file": None,
        "baseline": "fixture", "recovery": "fixture", "startup_review": "fixture",
        "source_revision": "a" * 40, "runner_sha256": a0.digest(RUNNER), "probe_sha256": a0.digest(a0.PROBE),
    }


class CleanupTests(unittest.TestCase):
    def test_waits_for_residual_wifi_route_before_removing_guard(self):
        with tempfile.TemporaryDirectory() as root:
            run = Path(root) / "11111111-1111-4111-8111-111111111111"
            run.mkdir()
            (run / "join-intent.json").touch()
            (run / "guard-intent.json").touch()
            table = a0.table_for(run)
            seen = []

            def command(tool, *args, **kwargs):
                if tool == "nft" and args == ("list", "tables"):
                    return subprocess.CompletedProcess(args, 0, stdout=f"table inet {table}\n")
                if tool == "nft" and args[0] == "delete":
                    seen.append("guard deleted")
                return subprocess.CompletedProcess(args, 0, stdout="")

            def routes(family, *args, **kwargs):
                seen.append(family)
                return [{"dev": "a0wifi"}] if family == "-4" and seen.count("-4") == 1 else []

            with patch.object(a0, "command", side_effect=command), \
                 patch.object(a0, "iw_link", return_value="Not connected."), \
                 patch.object(a0, "routes", side_effect=routes), \
                 patch.object(a0.time, "sleep"):
                a0.cleanup(run, {"wifi": "a0wifi"})
            self.assertTrue((run / "cleanup.json").is_file())
            self.assertEqual(seen, ["-4", "-4", "-6", "guard deleted"])


class ReadTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name).resolve()
        listener = socket.socket()
        self.addCleanup(listener.close)
        listener.bind(("127.0.0.1", 0))
        listener.listen()
        self.listener = listener
        self.port = listener.getsockname()[1]
        self.wire = bytearray()

    def peer(self, fragments, linger=0, disconnect=False):
        def receive():
            client, _ = self.listener.accept()
            with client:
                while len(self.wire) < 5:
                    data = client.recv(5 - len(self.wire))
                    if not data:
                        return
                    self.wire.extend(data)
                try:
                    for part in fragments:
                        client.sendall(part)
                        time.sleep(0.01)
                    if disconnect:
                        return
                    if linger:
                        time.sleep(linger)
                    client.settimeout(1)
                    self.wire.extend(client.recv(100))
                except OSError:
                    pass
        self.thread = threading.Thread(target=receive, daemon=True)
        self.thread.start()

    def cli(self, *args):
        return subprocess.run([sys.executable, "-B", str(RUNNER), *args], capture_output=True,
                              text=True, timeout=9)

    def simulate(self):
        result = self.cli("simulate", "--root", str(self.root), "--port", str(self.port))
        if hasattr(self, "thread"):
            self.thread.join(timeout=3)
            self.assertEqual(self.wire, bytes.fromhex("aaa51008bb"))
        run = self.root / result.stdout.strip()
        events = [json.loads(line) for line in (run / "events.jsonl").read_text().splitlines()]
        self.assertEqual(events[0]["mode"], "simulate")
        self.assertEqual((run / "events.jsonl").stat().st_mode & 0o777, 0o600)
        self.assertEqual(run.stat().st_mode & 0o777, 0o700)
        return result, run, events

    def test_fragmented_complete_response_and_no_retry(self):
        raw = fixture()
        self.peer([raw[:1], raw[1:30], raw[30:]])
        result, run, events = self.simulate()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(len(json.loads((run / "state.json").read_text())["schedule_rows"]), 24)
        self.assertEqual(b"".join(bytes.fromhex(e["hex"]) for e in events if e["event"] == "receive"), raw)
        with self.assertRaises(FileExistsError):
            a0.socket_query("127.0.0.1", self.port, run)

    def test_padded_wire_response_produces_complete_private_backup(self):
        name = b"K7_Pro00000"
        legacy = fixture(name)
        frame = legacy[legacy.index(bytes.fromhex("abaa")):-1] + bytes(6) + legacy[-1:]
        raw = bytes.fromhex("abaa a5a1") + frame[:2] + bytes.fromhex("1008") + frame[4:]
        self.peer([raw[:4], raw[4:-7], raw[-7:-1], raw[-1:]])
        result, run, _ = self.simulate()
        self.assertEqual(result.returncode, 0, result.stderr)
        backup = run / "state.json"
        state = json.loads(backup.read_text())
        self.assertEqual(backup.stat().st_mode & 0o777, 0o600)
        self.assertEqual(state["model_name"], name.decode())
        self.assertTrue(state["auto_mode"])
        self.assertEqual(state["raw_response_stream_hex"], raw.hex())
        self.assertEqual([row["minute_of_day"] for row in state["schedule_rows"]],
                         list(range(0, 1440, 60)))
        self.assertEqual(state["schedule_rows"][-1]["channels"], {
            "white": 10, "royal_blue": 20, "green": 0, "uv": 0, "cyan": 10, "red": 0,
        })

    def test_rejects_malformed_padded_response(self):
        raw = fixture(b"K7_Pro00000")[:-1]
        bad_tails = (
            bytes(6),                        # Missing terminator.
            bytes(5) + b"X\xbb",             # Nonzero padding.
            bytes(5) + b"\xbb",              # Short extended field.
            bytes(7) + b"\xbb",              # Oversize extended field.
            b"X" + bytes(5) + b"\xbb",       # Overlong logical name.
        )
        for tail in bad_tails:
            with self.subTest(tail=tail):
                with self.assertRaises(ValueError):
                    self.a0_decode(raw + tail)

    def test_padded_response_still_validates_schedule_and_channel_bounds(self):
        raw = fixture(b"K7_Pro00000")
        frame = raw[raw.index(bytes.fromhex("abaa")):-1] + bytes(6) + raw[-1:]
        for offset, invalid in ((4, 101), (10, 25), (11, 24), (12, 60), (13, 101), (19, 0)):
            with self.subTest(offset=offset):
                malformed = bytearray(frame)
                malformed[offset] = invalid
                with self.assertRaises(ValueError):
                    self.a0_decode(bytes(malformed))

    @staticmethod
    def a0_decode(raw):
        frame = a0.state_frame(raw)
        if frame is None:
            raise ValueError("incomplete or unsupported frame")
        return a0.decode_response(frame, raw)

    def test_legacy_padding_and_manual_mode(self):
        raw = bytearray(fixture(b"K7 Pro" + bytes(5)))
        raw[raw.index(bytes.fromhex("abaa")) + 203] = 0
        state = self.a0_decode(bytes(raw))
        self.assertEqual(state["model_name"], "K7 Pro")
        self.assertFalse(state["auto_mode"])

    def test_partial_disconnect_preserves_raw_failure(self):
        raw = fixture()[:16]
        self.peer([raw], disconnect=True)
        result, run, events = self.simulate()
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse((run / "state.json").exists())
        self.assertEqual(b"".join(bytes.fromhex(e["hex"]) for e in events if e["event"] == "receive"), raw)
        self.assertEqual(events[-1]["result"], "fail")

    def test_wrong_family_stops(self):
        self.peer([fixture(b"K7 Mini")])
        result, run, events = self.simulate()
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse((run / "state.json").exists())
        self.assertIn("generic K7 Pro", events[-1]["error"])

    def test_no_response_has_five_second_bound(self):
        self.peer([], linger=5.5)
        begin = time.monotonic()
        result, run, events = self.simulate()
        self.assertLess(time.monotonic() - begin, 7)
        self.assertNotEqual(result.returncode, 0)
        sent = next(e for e in events if e["event"] == "send_completed")
        self.assertLess(events[-1]["monotonic"] - sent["monotonic"], 5.5)
        self.assertIn("timed out", events[-1]["error"])
        self.assertFalse((run / "state.json").exists())

    def test_oversize_or_malformed_response_is_rejected(self):
        self.peer([b"x" * a0.MAX_STATE_READ], disconnect=True)
        result, run, events = self.simulate()
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse((run / "state.json").exists())
        self.assertIn("receive bound", events[-1]["error"])

    def test_refused_connection_is_logged_without_send(self):
        self.listener.close()
        result, run, events = self.simulate()
        self.assertNotEqual(result.returncode, 0)
        self.assertTrue((run / "attempt.json").is_file())
        self.assertNotIn("send_intent", [e["event"] for e in events])

    def test_no_target_or_command_override(self):
        for args in (["--host", a0.HOST], ["--command", "0x1007"]):
            result = self.cli("simulate", "--root", str(self.root), "--port", str(self.port), *args)
            self.assertEqual(result.returncode, 2)
        self.assertEqual(list(self.root.iterdir()), [])
        with patch.object(a0.probe, "REQUEST", b"\xaa\xa5\x10\x07\xbb"):
            with self.assertRaisesRegex(ValueError, "literal changed"):
                a0.socket_query("127.0.0.1", self.port, self.root)

    def test_cancel_after_partial_data_keeps_evidence_and_closes_socket(self):
        fragment = fixture()[:16]
        self.peer([fragment])
        process = subprocess.Popen([sys.executable, "-B", str(RUNNER), "simulate", "--root",
                                    str(self.root), "--port", str(self.port)],
                                   stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        try:
            run = self.root / process.stdout.readline().strip()
            for _ in range(50):
                journal = run / "events.jsonl"
                if journal.exists() and '"event": "receive"' in journal.read_text():
                    break
                time.sleep(0.01)
            self.assertIn(fragment.hex(), (run / "events.jsonl").read_text())
            process.terminate()
            process.communicate(timeout=3)
            self.assertNotEqual(process.returncode, 0)
            self.assertFalse((run / "state.json").exists())
            self.thread.join(timeout=2)
            self.assertEqual(self.wire, bytes.fromhex("aaa51008bb"))
        finally:
            if process.poll() is None:
                process.kill()
                process.communicate()


def dhcp_options(address):
    return "".join(f"DHCP4.OPTION[{index}]:   {name} = {value}\n"
                   for index, (name, value) in enumerate((
                       ("ip_address", address), ("subnet_mask", "255.255.255.0"),
                       ("dhcp_server_identifier", "192.168.4.1"), ("routers", "192.168.4.1"),
                       ("domain_name_servers", "192.168.4.1")), 1))


class DHCPTests(unittest.TestCase):
    def test_validate_current_lease_and_reject_mismatch(self):
        wifi = {"wifi": "a0wifi", "ifindex": 3}
        lease = {"local": "192.168.4.20", "prefixlen": 24, "scope": "global",
                 "dynamic": True, "valid_life_time": 7200}
        link = {"ifname": wifi["wifi"], "ifindex": 3, "addr_info": [lease]}
        options = dhcp_options(lease["local"])
        wrong_network = {"local": "198.18.0.2"}
        with patch.object(a0, "routes", return_value=[link]), patch.object(a0, "command") as nmcli:
            nmcli.return_value.stdout = options
            self.assertEqual(a0.dhcp_source(wifi), "192.168.4.20/24")
            nmcli.return_value.stdout = dhcp_options("192.168.4.21")
            with self.assertRaisesRegex(ValueError, "unexpected DHCP ip_address"):
                a0.dhcp_source(wifi)
            nmcli.return_value.stdout = options.replace("routers = 192.168.4.1", "routers = 192.168.4.9")
            with self.assertRaisesRegex(ValueError, "unexpected DHCP router"):
                a0.dhcp_source(wifi)
            nmcli.return_value.stdout = ""
            with self.assertRaisesRegex(ValueError, "unexpected DHCP ip_address"):
                a0.dhcp_source(wifi)
        for links in ([{**link, "ifindex": 4}], [{**link, "addr_info": []}],
                      [{**link, "addr_info": [lease, {**lease, **wrong_network}]}],
                      [{**link, "addr_info": [{**lease, **wrong_network}]}],
                      [{**link, "addr_info": [{**lease, "dynamic": False}]}],
                      [{**link, "addr_info": [{**lease, "valid_life_time": 3}]}],
                      [link, {"ifname": "a0lan", "ifindex": 4, "addr_info": [lease]}]):
            with self.subTest(links=links), patch.object(a0, "routes", return_value=links):
                with self.assertRaises(ValueError):
                    a0.dhcp_source(wifi)

    def test_activation_state_wins_over_stalled_nmcli_client(self):
        with tempfile.TemporaryDirectory() as directory:
            run = Path(directory) / "fixture-profile"
            run.mkdir()
            fake = run / "nmcli"
            fake.write_text(
                f"#!{sys.executable}\n"
                "import pathlib, sys, time\n"
                "state = pathlib.Path(__file__).with_name('state')\n"
                "args = sys.argv[1:]\n"
                "if 'up' in args:\n"
                f"    state.write_text('{run.name}:testwifi:activated')\n"
                "    time.sleep(10)\n"
                "elif '--active' in args and state.exists():\n"
                "    print(state.read_text())\n")
            fake.chmod(0o700)
            with patch.dict(a0.TOOLS, nmcli=str(fake)):
                a0.join({**sheet(), "source": a0.DHCP, "wifi": "testwifi"},
                        run, time.monotonic() + 4)
            self.assertIn('"activation_confirmed"', (run / "events.jsonl").read_text())

    def test_dhcp_profile_blocks_routes_and_dns_without_static_address(self):
        settings = {**sheet(), "source": a0.DHCP}
        a0.validate_sheet(settings)
        with (tempfile.TemporaryDirectory() as directory, patch.object(a0, "command") as command,
              patch.object(a0, "activation_state", return_value="activated"),
              patch.object(a0.subprocess, "Popen") as process):
            process.return_value.poll.return_value = None
            a0.join(settings, Path(directory), time.monotonic() + 90)
            profile = command.call_args.args
            activate = process.call_args.args[0]
            for key, value in (("ipv4.method", "auto"), ("ipv4.dhcp-timeout", "65"),
                               ("ipv4.never-default", "yes"), ("ipv4.ignore-auto-routes", "yes"),
                               ("ipv4.ignore-auto-dns", "yes"), ("ipv6.method", "disabled")):
                self.assertEqual(profile[profile.index(key) + 1], value)
            self.assertNotIn("ipv4.addresses", profile)
            self.assertEqual(activate[activate.index("--wait") + 1], "90")


    def test_activation_rejects_failure_cancellation_and_deadline(self):
        settings = {**sheet(), "source": a0.DHCP}
        for scenario in ("failure", "cancellation", "deadline"):
            with (self.subTest(scenario=scenario), tempfile.TemporaryDirectory() as directory,
                  patch.object(a0, "command"), patch.object(a0, "activation_state") as state,
                  patch.object(a0.subprocess, "Popen") as process):
                run = Path(directory)
                process.return_value.poll.return_value = None
                if scenario == "failure":
                    state.side_effect = ("activating", None)
                elif scenario == "cancellation":
                    def cancel(*args):
                        a0.write_new(run / "abort.json", {})
                        return "activating"
                    state.side_effect = cancel
                else:
                    state.return_value = None
                with self.assertRaisesRegex((ValueError, TimeoutError), {
                    "failure": "disappeared", "cancellation": "aborted", "deadline": "deadline",
                }[scenario]):
                    a0.join(settings, run, time.monotonic() + 0.6)
                process.assert_called_once()
                process.return_value.kill.assert_called_once()

    def test_confirmed_activation_survives_client_timeout_exit(self):
        with (tempfile.TemporaryDirectory() as directory, patch.object(a0, "command"),
              patch.object(a0, "activation_state", return_value="activated"),
              patch.object(a0.subprocess, "Popen") as process):
            process.return_value.poll.return_value = 3  # nmcli timeout status
            run = Path(directory)
            a0.join(sheet(), run, time.monotonic() + 2)
            events = (run / "events.jsonl").read_text().splitlines()
            self.assertEqual(json.loads(events[-1])["client_exit"], 3)
            process.return_value.kill.assert_not_called()


class WorkerTests(unittest.TestCase):
    def test_failures_cleanup_without_opening_permit(self):
        for failure, message in (("activation", "activation deadline"), ("route", "unsafe route"),
                                 ("budget", "insufficient query time")):
            with self.subTest(failure=failure), tempfile.TemporaryDirectory() as directory, ExitStack() as stack:
                run = Path(directory)
                a0.write_new(run / "baseline.json", {"result": "PASS"})
                settings = {**sheet(), "source": a0.DHCP}
                fixed = ("service_context", "preflight", "table_for", "command", "checked_guard",
                         "capture_ready", "join", "physical_route", "add_dhcp_query_rules", "sync_capture",
                         "ready_host", "cleanup", "socket_query")
                mocks = {name: stack.enter_context(patch.object(a0, name)) for name in fixed}
                mocks["preflight"].return_value = {}
                mocks["table_for"].return_value = "k7a0_fixture"
                mocks["checked_guard"].return_value = "fixture rules"
                mocks["capture_ready"].return_value.poll.return_value = None
                stack.enter_context(patch.object(a0, "dhcp_source", return_value="192.168.4.20/24"))
                if failure == "activation":
                    mocks["join"].side_effect = TimeoutError(message)
                elif failure == "route":
                    mocks["physical_route"].side_effect = ValueError(message)
                else:
                    stack.enter_context(patch.object(a0, "WORKER_SECONDS", a0.QUERY_RESERVE_SECONDS))
                with self.assertRaisesRegex((ValueError, TimeoutError), message):
                    a0.worker(run, settings)
                mocks["cleanup"].assert_called_once_with(run, settings)
                mocks["socket_query"].assert_not_called()
                self.assertFalse(any("add element" in call.kwargs.get("stdin", "")
                                     for call in mocks["command"].call_args_list))

    def test_supervisor_budget_leaves_cleanup_room(self):
        self.assertLess(a0.WORKER_SECONDS, a0.SERVICE_SECONDS)
        self.assertLess(a0.CLEANUP_SECONDS, a0.STOP_SECONDS)
        self.assertLessEqual(a0.SERVICE_SECONDS + 2 * a0.STOP_SECONDS, 300)


class ApprovalTests(unittest.TestCase):
    def test_missing_approval_bad_target_and_bad_code_hash(self):
        a0.validate_sheet(sheet())
        for key, invalid in (("approved", None), ("host", "127.0.0.1"), ("port", 8267),
                             ("source", "192.168.4.1/24"), ("runner_sha256", "0" * 64)):
            with self.subTest(key=key):
                with self.assertRaises(ValueError):
                    a0.validate_sheet({**sheet(), key: invalid})

    def test_private_approval_reference_is_one_use(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory).resolve()
            path = root / "sheet.json"
            a0.write_new(path, sheet())
            with patch.object(a0, "preflight"):
                run = a0.prepare(root, path)
                self.assertTrue((run / "await-baseline.json").exists())
                with self.assertRaises(FileExistsError):
                    a0.prepare(root, path)

    def test_only_baseline_and_restored_observations(self):
        self.assertEqual(a0.CHECKPOINTS, ("baseline", "restored"))
        with tempfile.TemporaryDirectory() as directory:
            run = Path(directory)
            with self.assertRaisesRegex(ValueError, "not open"):
                a0.observe(run, "restored", "PASS", "fixture")
            a0.write_new(run / "await-restored.json", {})
            a0.observe(run, "restored", "UNCERTAIN", "fixture")
            self.assertEqual(a0.read_json(run / "restored.json")["result"], "UNCERTAIN")

    def test_no_positive_baseline_or_aborted_run_cannot_start(self):
        with tempfile.TemporaryDirectory() as directory:
            run = Path(directory)
            a0.write_new(run / "baseline.json", {"result": "FAIL"})
            with patch.object(a0, "command") as command:
                with self.assertRaisesRegex(ValueError, "positive baseline"):
                    a0.start(run, sheet())
                a0.write_new(run / "abort.json", {})
                with self.assertRaisesRegex(ValueError, "aborted"):
                    a0.start(run, sheet())
                command.assert_not_called()


if __name__ == "__main__":
    unittest.main(verbosity=2)
