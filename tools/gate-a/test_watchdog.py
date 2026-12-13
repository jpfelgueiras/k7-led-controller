"""Test transient service teardown with synthetic links in a systemd private network."""
import os
from pathlib import Path
import signal
import sys
import time
import uuid
from unittest.mock import patch

from test_a0 import a0

PYTHON = "/usr/bin/python3"
THIS = str(Path(__file__).resolve())
WIFI = "a0fixture"


def private_net():
    assert os.readlink("/proc/1/ns/net") != os.readlink("/proc/self/ns/net"), "refusing host network"
    assert all(link["ifname"] in ("lo", WIFI) for link in a0.routes("link", "show")), "unexpected interface"


def start_fixture(run):
    private_net()
    a0.command("ip", "link", "add", WIFI, "type", "dummy")
    a0.command("ip", "link", "set", WIFI, "up")
    a0.write_new(run / "guard-intent.json", {"table": a0.table_for(run)})
    a0.command("nft", "-f", "-", stdin=a0.guard_rules(a0.table_for(run), WIFI, "192.168.4.2/24"))
    a0.write_new(run / "join-intent.json", {"utc": a0.utc()})
    a0.write_new(run / "started.json", {"pid": os.getpid()})
    time.sleep(20)


def stop_fixture(run, fail=False):
    private_net()
    assert a0.table_for(run) in a0.command("nft", "list", "tables").stdout
    actual = a0.command

    def isolated_command(tool, *args, **kwargs):
        if tool == "nmcli":
            # Never access the VM's NetworkManager; model a deleted profile.
            from subprocess import CompletedProcess
            return CompletedProcess([tool, *args], 0, stdout="", stderr="")
        return actual(tool, *args, **kwargs)

    link = "Connected to synthetic" if fail else "Not connected."
    with patch.object(a0, "command", isolated_command), patch.object(a0, "iw_link", return_value=link):
        if fail:
            try:
                a0.cleanup(run, {"wifi": WIFI})
            except ValueError:
                assert a0.table_for(run) in a0.command("nft", "list", "tables").stdout
                assert '"cleanup_failed"' in (run / "events.jsonl").read_text()
                a0.write_new(run / "guard-retained.json", {"result": "pass"})
                return
            raise AssertionError("unconfirmed disconnection passed")
        a0.cleanup(run, {"wifi": WIFI})
    assert a0.table_for(run) not in a0.command("nft", "list", "tables").stdout
    assert "UP" not in a0.routes("link", "show", "dev", WIFI)[0]["flags"]
    a0.write_new(run / "stop-verified.json", {"result": os.environ.get("SERVICE_RESULT")})


def wait_file(path, timeout=10):
    deadline = time.monotonic() + timeout
    while not path.exists() and time.monotonic() < deadline:
        time.sleep(0.05)
    assert path.is_file(), f"missing {path.name}"
    return a0.read_json(path)


def main(root):
    os.umask(0o077)
    root.mkdir(mode=0o700)
    for reason, expected in (("cancel", "success"), ("kill", "signal"), ("deadline", "timeout"), ("failure", None)):
        run = root / str(uuid.uuid4())
        run.mkdir(mode=0o700)
        unit = f"k7-a0-fixture-{run.name}.service"
        stop = f"{PYTHON} -B {THIS} {"fail" if reason == "failure" else "stop"} {run}"
        a0.command("systemd-run", "--quiet", "--no-block", "--collect", f"--unit={unit}",
                   "--service-type=exec", "-p", "PrivateNetwork=yes", "-p", "RuntimeMaxSec=3s",
                   "-p", "TimeoutStopSec=8s", "-p", "UMask=0077", "-p", "KillMode=control-group",
                   "-p", f"ExecStopPost={stop}", PYTHON, "-B", THIS, "start", str(run))
        try:
            starting = wait_file(run / "started.json")
            if reason in ("cancel", "failure"):
                a0.command("systemctl", "stop", "--no-block", unit)
            elif reason == "kill":
                os.kill(starting["pid"], signal.SIGKILL)
            if reason == "failure":
                assert wait_file(run / "guard-retained.json")["result"] == "pass"
                print("PASS: unconfirmed disconnection left guard in place")
            else:
                assert wait_file(run / "stop-verified.json")["result"] == expected
                print(f"PASS: {reason} cut synthetic link and removed guard in ExecStopPost")
        finally:
            a0.command("systemctl", "stop", "--no-block", unit, check=False)


if __name__ == "__main__":
    if len(sys.argv) == 2:
        main(Path(sys.argv[1]))
    elif sys.argv[1] == "start":
        start_fixture(Path(sys.argv[2]))
    else:
        stop_fixture(Path(sys.argv[2]), fail=sys.argv[1] == "fail")
