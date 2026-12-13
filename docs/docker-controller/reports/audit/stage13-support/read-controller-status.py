#!/usr/bin/env python3
"""Authenticated read-only status probe for an isolated validation guest."""

import argparse
import http.cookiejar
import json
import ssl
import urllib.request
from urllib.parse import urlsplit


def request(opener, url, method, data=None, headers=None):
    req = urllib.request.Request(url, data=data, method=method, headers=headers or {})
    with opener.open(req, timeout=5) as response:
        return response.status, response.read()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--url", required=True, help="HTTPS URL with the specific disposable-guest LAN IP")
    parser.add_argument("--ca-file", required=True, help="certificate or CA used by the local controller")
    parser.add_argument("--password-file", required=True, help="bootstrap/admin password file; never printed")
    args = parser.parse_args()
    parsed = urlsplit(args.url)
    if parsed.scheme != "https" or not parsed.hostname or parsed.path not in ("", "/"):
        parser.error("--url must be an HTTPS origin, for example https://192.0.2.10:8080")
    origin = f"{parsed.scheme}://{parsed.netloc}"
    password = open(args.password_file, "r", encoding="utf-8").read().rstrip("\r\n")
    if not password:
        parser.error("password file is empty")

    context = ssl.create_default_context(cafile=args.ca_file)
    jar = http.cookiejar.CookieJar()
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar), urllib.request.HTTPSHandler(context=context))
    login_body = json.dumps({"password": password}).encode("utf-8")
    _, raw = request(opener, origin + "/auth/login", "POST", login_body,
                     {"Content-Type": "application/json", "Origin": origin})
    del password, login_body
    login = json.loads(raw)
    if login.get("ok") is not True or not login.get("csrf_token"):
        raise SystemExit("authentication failed or did not return a CSRF token")
    _, raw = request(opener, origin + "/api/controller/status", "GET", headers={"Origin": origin})
    status = json.loads(raw)
    result = {key: status.get(key) for key in ("version", "lamp", "clock", "model", "automation", "output", "timed_mode")}
    print(json.dumps(result, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()
