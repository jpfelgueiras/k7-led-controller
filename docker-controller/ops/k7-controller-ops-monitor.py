#!/usr/bin/env python3
"""Low-rate, read-only host monitoring for the RC6 native-first deployment."""

import http.cookiejar
import json
import os
from pathlib import Path
import ssl
import subprocess
import time
import urllib.error
import urllib.request


BASE_URL = "https://192.168.1.82:18082"
TLS_CERT = "/etc/k7-controller/secrets/tls.crt"
PASSWORD_FILE = "/etc/k7-controller/secrets/admin-password"
STATE_DIR = Path("/var/lib/k7-controller/ops-monitor")
LOG_FILE = STATE_DIR / "checks.jsonl"
END_FILE = STATE_DIR / "end-epoch"
INTERVAL = max(60, min(3600, int(os.environ.get("K7_MONITOR_INTERVAL", "300"))))


def command(*args):
	return subprocess.run(args, check=True, capture_output=True, text=True, timeout=8).stdout.strip()


def http_open(opener, path, data=None, headers=None):
	request = urllib.request.Request(BASE_URL + path, data=data, headers=headers or {})
	return opener.open(request, timeout=8)


def main():
	STATE_DIR.mkdir(mode=0o700, parents=True, exist_ok=True)
	os.chmod(STATE_DIR, 0o700)
	end_epoch = int(END_FILE.read_text(encoding="ascii").strip())
	context = ssl.create_default_context(cafile=TLS_CERT)
	jar = http.cookiejar.CookieJar()
	opener = urllib.request.build_opener(
		urllib.request.HTTPCookieProcessor(jar),
		urllib.request.HTTPSHandler(context=context),
	)
	password = Path(PASSWORD_FILE).read_bytes().rstrip(b"\r\n").decode("utf-8")
	login_payload = json.dumps({"password": password}).encode("utf-8")
	login_headers = {
		"Content-Type": "application/json",
		"Origin": BASE_URL,
		"Accept": "application/json",
	}
	with LOG_FILE.open("a", encoding="utf-8") as log:
		os.chmod(LOG_FILE, 0o600)
		while True:
			now = int(time.time())
			if now >= end_epoch:
				log.write(json.dumps({"ts": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "window": "complete"}) + "\n")
				log.flush()
				subprocess.run(["logger", "-t", "k7-controller-ops", "72-hour monitoring window complete"], check=False)
				return 0

			checks = {}
			failures = []
			checks["ts"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(now))
			try:
				for endpoint in ("/health/live", "/health/ready"):
					with http_open(opener, endpoint) as response:
						checks[endpoint.rsplit("/", 1)[-1]] = response.status
						if response.status != 200:
							failures.append(endpoint.rsplit("/", 1)[-1])

				try:
					with http_open(opener, "/api/controller/status") as response:
						status = json.load(response)
				except urllib.error.HTTPError as error:
					if error.code != 401:
						raise
					with http_open(opener, "/auth/login", login_payload, login_headers) as response:
						response.read()
					with http_open(opener, "/api/controller/status") as response:
						status = json.load(response)
				lamp = status.get("lamp", {})
				operation = status.get("operation") or {}
				checks["lamp"] = lamp.get("connection", "unknown")
				checks["policy"] = operation.get("policy", "unknown")
				checks["intended_mode"] = operation.get("intended_mode", "unknown")
				checks["physical_mode"] = operation.get("physical_mode", "unknown")
				if checks["lamp"] != "connected":
					failures.append("lamp")
				if checks["policy"] != "native":
					failures.append("policy")
				if checks["intended_mode"] != "auto" or checks["physical_mode"] != "auto":
					failures.append("mode")

				container = command(
					"docker", "inspect", "--format",
					"{{.State.Status}} {{.State.Health.Status}} {{.RestartCount}} {{.HostConfig.RestartPolicy.Name}}",
					"k7-controller",
				)
				checks["container"] = container
				if not container.startswith("running healthy ") or not container.endswith(" unless-stopped"):
					failures.append("container")

				checks["wifi_profile"] = command("nmcli", "-g", "GENERAL.CONNECTION", "device", "show", "wlp1s0")
				checks["wifi_state"] = command("nmcli", "-g", "GENERAL.STATE", "device", "show", "wlp1s0")
				checks["wifi_ip"] = command("sh", "-c", "ip -4 -o addr show dev wlp1s0 | awk '{print $4}' | head -1")
				checks["lamp_route"] = command("ip", "route", "get", "192.168.4.1").splitlines()[0]
				checks["default_route"] = command("ip", "route", "show", "default").splitlines()[0]
				if checks["wifi_profile"] != "k7-lamp" or "connected" not in checks["wifi_state"]:
					failures.append("wifi")
				if checks["wifi_ip"] != "192.168.4.2/24":
					failures.append("wifi-ip")
				if "dev wlp1s0" not in checks["lamp_route"] or "src 192.168.4.2" not in checks["lamp_route"]:
					failures.append("lamp-route")
				if "dev eth0" not in checks["default_route"]:
					failures.append("ethernet-default")

				tls_ok = subprocess.run(
					["openssl", "x509", "-in", TLS_CERT, "-noout", "-checkend", "2592000"],
					check=False, capture_output=True, timeout=5,
				).returncode == 0
				checks["tls_30d"] = tls_ok
				if not tls_ok:
					failures.append("tls-renewal")
			except Exception as error:  # Log only the error text; never log credentials or request bodies.
				checks["check_error"] = str(error)
				failures.append("check-error")

			checks["failures"] = failures
			log.write(json.dumps(checks, separators=(",", ":"), sort_keys=True) + "\n")
			log.flush()
			message = "operational check passed" if not failures else "operational check failed: " + ",".join(failures)
			subprocess.run(["logger", "-p", "daemon.warning" if failures else "daemon.info", "-t", "k7-controller-ops", message], check=False)
			time.sleep(min(INTERVAL, max(1, end_epoch - int(time.time()))))


if __name__ == "__main__":
	raise SystemExit(main())
