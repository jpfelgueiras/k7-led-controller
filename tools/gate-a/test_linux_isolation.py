"""Run only in a fresh Linux network namespace: sudo unshare -n -- python3 ... EVIDENCE."""
import contextlib
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import time
import uuid
from unittest.mock import patch

from test_a0 import a0, dhcp_options, fixture


ROOT = Path(sys.argv[1])
WORK = ROOT / str(uuid.uuid4())
LAN, WIFI, TABLE = "a0lan", "a0wifi", a0.table_for(WORK)
SOURCE, SUBNET, MARK = "192.168.4.2", "192.168.4.2/24", 4242
PEER_CODE = """
import socket, sys, threading
from pathlib import Path
role, capture, response = sys.argv[1:]
def listener(port):
    with socket.socket() as s:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        s.bind(('192.168.4.1', port))
        s.listen()
        while True:
            c, _ = s.accept()
            with c, open(capture, 'ab', buffering=0) as f:
                c.settimeout(1)
                f.write(role.encode() + b':' + str(port).encode() + b'\\n')
                try:
                    data = c.recv(64)
                    f.write(data.hex().encode() + b'\\n')
                    if data:
                        c.sendall(bytes.fromhex(response))
                except OSError:
                    pass
threading.Thread(target=listener, args=(8267,), daemon=True).start()
listener(8266)
"""


def shell(*args):
    return subprocess.check_output(args, text=True, timeout=5).strip()


def ip(*args):
    return a0.command("ip", *args).stdout


def in_peer(peer, *args):
    return shell("/usr/bin/nsenter", "-t", str(peer.pid), "-n", *args)


def peer(device, name, address):
    process = subprocess.Popen(["/usr/bin/unshare", "-n", "--", "/usr/bin/sleep", "60"])
    for _ in range(50):
        if os.readlink(f"/proc/{process.pid}/ns/net") != os.readlink("/proc/self/ns/net"):
            break
        time.sleep(0.02)
    else:
        process.kill()
        raise AssertionError("peer namespace did not start")
    ip("link", "add", device, "type", "veth", "peer", "name", name)
    ip("link", "set", name, "netns", str(process.pid))
    in_peer(process, "/usr/sbin/ip", "link", "set", "lo", "up")
    in_peer(process, "/usr/sbin/ip", "addr", "add", address, "dev", name)
    in_peer(process, "/usr/sbin/ip", "link", "set", name, "up")
    ip("link", "set", device, "up")
    if device == LAN:
        in_peer(process, "/usr/sbin/ip", "addr", "add", "192.168.4.1/32", "dev", "lo")
    observer = subprocess.Popen(["/usr/bin/nsenter", "-t", str(process.pid), "-n",
                                 sys.executable, "-c", PEER_CODE, device,
                                 str(WORK / f"{device}.wire"), fixture().hex()])
    return process, observer


def try_tcp(host=a0.HOST, port=a0.PORT, mark=None):
    with socket.socket() as conn:
        conn.settimeout(0.22)
        if mark is not None:
            conn.setsockopt(socket.SOL_SOCKET, socket.SO_MARK, mark)
        try:
            conn.connect((host, port))
            return True
        except TimeoutError:
            return False


def main():
    dhcp = sys.argv[2:] == ["dhcp"]
    os.umask(0o077)
    assert os.geteuid() == 0
    assert {link["ifname"] for link in json.loads(ip("-j", "link", "show"))} == {"lo"}, "requires fresh isolated netns"
    assert not ip("-4", "route") and not a0.command("nft", "list", "tables").stdout
    ROOT.mkdir(mode=0o700)
    WORK.mkdir(mode=0o700)
    nodes = []
    stack = contextlib.ExitStack()
    try:
        nodes.extend(peer(LAN, "lan-peer", "198.18.0.2/24"))
        nodes.extend(peer(WIFI, "wifi-peer", "192.168.4.1/24"))
        ip("addr", "add", "198.18.0.1/24", "dev", LAN)
        ip("route", "add", "default", "via", "198.18.0.2", "dev", LAN)
        for _ in range(50):
            try:
                assert try_tcp(), "Ethernet fixture not reachable before guard"
                break
            except ConnectionRefusedError:
                time.sleep(0.02)
        else:
            raise AssertionError("fixture did not start")
        time.sleep(0.05)
        original_lan = (WORK / f"{LAN}.wire").read_bytes()
        assert a0.routes("-4", "route", "get", a0.HOST)[0]["dev"] == LAN
        a0.write_new(WORK / "guard-intent.json", {"table": TABLE})
        a0.command("nft", "-f", "-", stdin=a0.guard_rules(TABLE, WIFI, a0.DHCP if dhcp else SUBNET))
        capture = a0.capture_ready(WORK, WIFI, stack)
        pinned = a0.checked_guard(TABLE)
        assert not try_tcp(), "pre-association fallback leaked"
        blocked = WORK / "blocked"
        blocked.mkdir(mode=0o700)
        persist = a0.write_new

        def start_socket_timer(path, data):
            nonlocal started
            persist(path, data)
            started = time.monotonic()

        # The connect timeout starts after the durable attempt record.
        started = None
        with patch.object(a0, "write_new", start_socket_timer):
            try:
                a0.socket_query(a0.HOST, a0.PORT, blocked)
            except TimeoutError:
                elapsed = time.monotonic() - started
                assert 0.4 < elapsed < 1.0, f"connect took {elapsed:.3f}s"
            else:
                raise AssertionError("Ethernet attempt escaped guard")
        assert not (blocked / "events.jsonl").exists(), "blocked connect sent application data"
        source = SOURCE
        if dhcp:
            ip("addr", "add", SUBNET, "dev", WIFI, "valid_lft", "7200", "preferred_lft", "7200")
            wifi_index = a0.routes("link", "show", "dev", WIFI)[0]["ifindex"]
            real_command = a0.command
            with patch.object(a0, "command") as command:

                def with_lease(tool, *args, **kwargs):
                    if tool == "nmcli":
                        return subprocess.CompletedProcess(args, 0, stdout=dhcp_options(SOURCE))
                    return real_command(tool, *args, **kwargs)

                command.side_effect = with_lease
                lease = a0.dhcp_source({"wifi": WIFI, "ifindex": wifi_index})
            assert lease == SUBNET
            assert not try_tcp(mark=MARK), "query allowed before source validation"
            a0.checked_guard(TABLE, pinned)
            a0.add_dhcp_query_rules(TABLE, WIFI, lease)
            pinned = a0.checked_guard(TABLE)
            source = str(a0.lamp_address(lease).ip)
        else:
            ip("addr", "add", SUBNET, "dev", WIFI)
        assert a0.routes("-4", "route", "get", a0.HOST, "from", SOURCE, "mark", str(MARK))[0]["dev"] == WIFI
        assert not try_tcp(), "unapproved socket reached the Wi-Fi fixture"
        a0.checked_guard(TABLE, pinned)
        a0.command("nft", "-f", "-", stdin=f"add element inet {TABLE} permits {{ {MARK} timeout 7s }}")
        assert not try_tcp(port=8267, mark=MARK), "approved mark allowed a different port"
        assert not try_tcp(host="192.168.4.20", mark=MARK), "approved mark allowed another destination"
        a0.socket_query(a0.HOST, a0.PORT, WORK, source, WIFI, MARK)
        a0.command("nft", "flush", "set", "inet", TABLE, "permits")
        assert not try_tcp(mark=MARK), "traffic permitted after revocation"
        # Forwarded Ethernet traffic must also be blocked with forwarding enabled.
        shell("/usr/sbin/sysctl", "-qw", "net.ipv4.ip_forward=1")
        in_peer(nodes[0], "/usr/sbin/ip", "addr", "del", "192.168.4.1/32", "dev", "lo")
        in_peer(nodes[0], "/usr/sbin/ip", "route", "add", "192.168.4.0/24", "via", "198.18.0.1")
        forwarded = in_peer(nodes[0], sys.executable, "-c",
                            "import socket; s=socket.socket(); s.settimeout(.22); "
                            "print(s.connect_ex(('192.168.4.1',8266)))")
        assert forwarded != "0"
        rules = a0.command("nft", "list", "table", "inet", TABLE).stdout
        assert "oifname \"a0wifi\" counter packets 1" in rules.split("chain forwarded")[1], rules
        in_peer(nodes[0], "/usr/sbin/ip", "route", "del", "192.168.4.0/24", "via", "198.18.0.1")
        in_peer(nodes[0], "/usr/sbin/ip", "addr", "add", "192.168.4.1/32", "dev", "lo")
        ip("addr", "del", SUBNET, "dev", WIFI)
        assert a0.routes("-4", "route", "get", a0.HOST)[0]["dev"] == LAN
        a0.command("nft", "-f", "-", stdin=f"add element inet {TABLE} permits {{ {MARK} timeout 7s }}")
        assert not try_tcp(mark=MARK), "fallback leaked during disconnected cleanup"
        assert (WORK / f"{LAN}.wire").read_bytes() == original_lan
        assert (WORK / f"{WIFI}.wire").read_bytes() == b"a0wifi:8266\naaa51008bb\n"
        (WORK / "final-guard.txt").write_text(a0.command("nft", "list", "table", "inet", TABLE).stdout)
        # Keep the real Ethernet route and model resolver output within this namespace.
        management_sheet = {"wifi": WIFI, "management": LAN}
        real_command = a0.command
        dns = f"Link ({LAN}): 198.18.0.2"

        def with_resolver(tool, *args, **kwargs):
            if tool == "resolvectl":
                return subprocess.CompletedProcess(args, 0, stdout=dns if args == ("dns",) else "")
            return real_command(tool, *args, **kwargs)

        with patch.object(a0, "command", with_resolver):
            baseline = a0.management(management_sheet)
            a0.write_new(WORK / "preflight.json", {"management": baseline})
            dns = f"Link ({WIFI}): 192.168.4.1"
            try:
                a0.cleanup(WORK, management_sheet)
            except ValueError as exc:
                assert "routes or DNS differ" in str(exc)
                a0.checked_guard(TABLE)
            else:
                raise AssertionError("guard removed before management baseline was verified")
            dns = baseline["dns"]
            a0.cleanup(WORK, management_sheet)
            a0.cleanup(WORK, management_sheet)
            assert a0.management(management_sheet) == baseline
        assert capture.poll() is None
        stack.close()
        a0.sync_capture(WORK)
        assert "0 packets dropped by kernel" in (WORK / "capture.log").read_text()
        with (WORK / "traffic.pcap").open("rb") as pcap:
            capture_output = subprocess.check_output(
                [a0.TOOLS["tcpdump"], "-nn", "-r", "-", "tcp and dst port 8266 and src host 192.168.4.2"],
                stdin=pcap, text=True, timeout=3)
        assert capture_output.count("length 5") == 1, capture_output
        assert try_tcp(), "synthetic Ethernet route not restored after explicit cleanup"
        print("PASS: fixed read once; unmarked, wrong port/destination, forwarded, pre-join and post-loss fallback dropped; synthetic cleanup restored baseline")
    finally:
        stack.close()
        for process in reversed(nodes):
            process.terminate()
            process.wait(timeout=3)


if __name__ == "__main__":
    main()
