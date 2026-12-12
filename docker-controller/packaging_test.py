#!/usr/bin/env python3
"""Release packaging and safe local process checks for the Docker controller."""

from __future__ import annotations

import http.client
import json
import os
import pathlib
import re
import shutil
import signal
import socket
import ssl
import stat
import subprocess
import tempfile
import time
import unittest


ROOT = pathlib.Path(__file__).resolve().parents[1]
CONTROLLER = ROOT / "docker-controller"
DOCKERFILE = CONTROLLER / "Dockerfile"
COMPOSE = CONTROLLER / "docker-compose.yml"
IGNORE = ROOT / ".dockerignore"
MAIN = CONTROLLER / "cmd" / "k7-controller" / "main.go"
MAKEFILE = ROOT / "Makefile"


def compose_config(*, http_host: str | None) -> subprocess.CompletedProcess[str]:
    docker = shutil.which("docker")
    if docker is None:
        raise unittest.SkipTest("Docker Compose is required for Compose regression checks")

    env = os.environ.copy()
    for key in (
        "HTTP_HOST", "HTTP_PORT", "DATA_PATH", "SECRETS_PATH", "K7_HOST", "K7_PORT",
        "K7_BIND_IP", "K7_CONNECT_TIMEOUT", "K7_RESPONSE_TIMEOUT", "TZ", "LOG_LEVEL",
        "VERSION", "SOURCE_REVISION", "SOURCE_DATE", "SOURCE_DATE_EPOCH", "SECURITY_MODE",
        "TLS_CERT_FILE", "TLS_KEY_FILE", "ADMIN_PASSWORD_FILE", "TRUSTED_PROXY_CIDRS",
    ):
        env.pop(key, None)
    env.update(
        {
            "VERSION": "dev",
            "SOURCE_REVISION": "packaging-test-revision",
            "SOURCE_DATE": "2026-12-11T00:00:00Z",
            "SOURCE_DATE_EPOCH": "0",
            "SECURITY_MODE": "standalone",
            "TLS_CERT_FILE": "/tmp/controller.crt",
            "TLS_KEY_FILE": "/tmp/controller.key",
            "ADMIN_PASSWORD_FILE": "/tmp/admin-password",
        }
    )
    if http_host is not None:
        env["HTTP_HOST"] = http_host

    return subprocess.run(
        [docker, "compose", "--env-file", os.devnull, "-f", str(COMPOSE), "config", "--format", "json"],
        cwd=CONTROLLER,
        env=env,
        text=True,
        capture_output=True,
        check=False,
        timeout=10,
    )


class PackagingRegressionTests(unittest.TestCase):
    def test_buildkit_applies_root_ignore_rules_to_context(self) -> None:
        docker = shutil.which("docker")
        if docker is None:
            self.skipTest("Docker Buildx is required for build-context regression checks")
        try:
            daemon = subprocess.run([docker, "info"], capture_output=True, check=False, timeout=5)
        except subprocess.TimeoutExpired:
            self.skipTest("Docker daemon did not answer within 5 seconds")
        buildx = subprocess.run([docker, "buildx", "version"], capture_output=True, check=False, timeout=5)
        if daemon.returncode != 0 or buildx.returncode != 0:
            self.skipTest("a reachable Docker daemon and Buildx are required")

        with tempfile.TemporaryDirectory(prefix="k7-packaging-context-") as temporary:
            context = pathlib.Path(temporary) / "context"
            output = pathlib.Path(temporary) / "output"
            context.mkdir()
            shutil.copyfile(IGNORE, context / ".dockerignore")
            fixtures = {
                "docker-controller/go.mod": "module example.test/controller\n",
                "docker-controller/cmd/k7-controller/main.go": "package main\n",
                "docker-controller/.env.example": "HTTP_HOST=\n",
                "docker-controller/.env": "SECRET=must-not-enter-context\n",
                "docker-controller/secrets/admin-password": "plaintext credential\n",
                "docker-controller/secrets/tls.key": "private key\n",
                "docker-controller/data/state.json": "persistent state\n",
                "docker-controller/build/output": "generated output\n",
                "docker-controller/packaging_test.py": "test source\n",
                "docker-controller/cmd/k7-controller/main_test.go": "package main\n",
                "shared-ui/index.html": "canonical UI\n",
                "shared-ui/vendor/bootstrap.min.css": "vendor asset\n",
                "community-presets/index.json": "[]\n",
                "community-presets/other.json": "not packaged\n",
                "pc-bridge/internal/bridge/presets.json": "{}\n",
                "android/app.kt": "unrelated platform\n",
                ".env": "SECRET=must-not-enter-context\n",
                "AGENTS.md": "unrelated root file\n",
            }
            for relative, contents in fixtures.items():
                path = context / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(contents)

            result = subprocess.run(
                [docker, "buildx", "build", "--file", "-", "--output", f"type=local,dest={output}", "."],
                cwd=context,
                input="FROM scratch\nCOPY . /context/\n",
                text=True,
                capture_output=True,
                check=False,
                timeout=60,
            )
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            for relative in (
                "docker-controller/go.mod", "docker-controller/cmd/k7-controller/main.go",
                "docker-controller/.env.example", "shared-ui/index.html",
                "shared-ui/vendor/bootstrap.min.css", "community-presets/index.json",
                "pc-bridge/internal/bridge/presets.json",
            ):
                with self.subTest(included=relative):
                    self.assertTrue((output / "context" / relative).is_file())
            for relative in (
                ".env", "AGENTS.md", "docker-controller/.env", "docker-controller/secrets/admin-password",
                "docker-controller/secrets/tls.key", "docker-controller/data/state.json",
                "docker-controller/build/output", "docker-controller/packaging_test.py",
                "docker-controller/cmd/k7-controller/main_test.go", "community-presets/other.json", "android/app.kt",
            ):
                with self.subTest(excluded=relative):
                    self.assertFalse((output / "context" / relative).exists())

    def test_build_context_contains_canonical_ui_and_local_presets(self) -> None:
        result = compose_config(http_host="192.0.2.10")
        self.assertEqual(result.returncode, 0, result.stderr)
        service = json.loads(result.stdout)["services"]["k7-controller"]
        build = service["build"]
        self.assertEqual(pathlib.Path(build["context"]).resolve(), ROOT.resolve())
        self.assertEqual(build["dockerfile"], "docker-controller/Dockerfile")

        dockerfile = DOCKERFILE.read_text()
        ignore = IGNORE.read_text()
        for marker in (
            "!docker-controller/**", "!shared-ui/**", "community-presets/*",
            "!community-presets/index.json", "!pc-bridge/internal/bridge/presets.json",
            "**/.env", "!docker-controller/.env.example", "docker-controller/packaging_test.py",
        ):
            self.assertIn(marker, ignore)
        for source in (
            "shared-ui/index.html", "shared-ui/mobile.html", "shared-ui/vendor/bootstrap.min.css",
            "community-presets/index.json", "pc-bridge/internal/bridge/presets.json",
        ):
            with self.subTest(source=source):
                self.assertTrue((ROOT / source).is_file())
                self.assertIn(source.split("/")[0], dockerfile)

    def test_compose_fails_closed_without_http_host(self) -> None:
        result = compose_config(http_host=None)
        self.assertNotEqual(result.returncode, 0, "Compose must reject an unset HTTP_HOST")
        self.assertIn("HTTP_HOST", result.stderr)

    def test_runtime_contract_timeout_health_storage_and_host_network(self) -> None:
        result = compose_config(http_host="192.0.2.10")
        self.assertEqual(result.returncode, 0, result.stderr)
        service = json.loads(result.stdout)["services"]["k7-controller"]
        self.assertEqual(service["network_mode"], "host")
        self.assertNotIn("ports", service)
        self.assertEqual(service["environment"]["HTTP_HOST"], "192.0.2.10")
        self.assertEqual(service["environment"]["K7_RESPONSE_TIMEOUT"], "5s")
        self.assertEqual(service["environment"]["DATA_DIR"], "/data")
        self.assertEqual(service["stop_grace_period"], "20s")
        self.assertEqual(service["restart"], "unless-stopped")
        self.assertTrue(service["read_only"])
        self.assertEqual(service["user"], "10001:10001")
        self.assertEqual(service["cap_drop"], ["ALL"])
        self.assertIn("no-new-privileges:true", service["security_opt"])
        dockerfile = DOCKERFILE.read_text()
        self.assertIn('VOLUME ["/data"]', dockerfile)
        self.assertIn('ENTRYPOINT ["/usr/local/bin/k7-controller"]', dockerfile)
        self.assertEqual(len([mount for mount in service["volumes"] if mount["target"] == "/data"]), 1)
        self.assertEqual(
            service["healthcheck"]["test"],
            ["CMD", "/usr/local/bin/k7-controller", "healthcheck"],
        )

    def test_env_example_matches_runtime_defaults_without_plaintext_credentials(self) -> None:
        assignments: dict[str, str] = {}
        for line in (CONTROLLER / ".env.example").read_text().splitlines():
            line = line.strip()
            if line and not line.startswith("#") and "=" in line:
                key, value = line.split("=", 1)
                assignments[key] = value
        self.assertEqual(assignments["K7_RESPONSE_TIMEOUT"], "5s")
        self.assertEqual(assignments["HTTP_HOST"], "")
        self.assertEqual(assignments["DATA_PATH"], "./data")
        self.assertEqual(assignments["DATA_DIR_ALLOW_FOREIGN_OWNER"], "false")
        self.assertEqual(assignments["SECURITY_MODE"], "standalone")
        self.assertEqual(assignments["TLS_KEY_FILE"], "/run/secrets/tls.key")
        self.assertNotIn("ADMIN_PASSWORD", assignments)


class ReleasePackagingTests(unittest.TestCase):
    def test_digest_pinned_multiarch_base_images(self) -> None:
        text = DOCKERFILE.read_text()
        self.assertRegex(text, r"(?m)^# syntax=docker/dockerfile:1\.7\.1@sha256:[0-9a-f]{64}$")
        images = re.findall(r"^FROM\s+(?:--platform=[^ ]+\s+)?([^\s]+)", text, re.MULTILINE)
        pinned = [image for image in images if "@sha256:" in image]
        self.assertGreaterEqual(len(pinned), 2, images)
        self.assertTrue(any(image.startswith("golang:1.27.1-bookworm@sha256:") for image in pinned), pinned)
        self.assertTrue(any(image.startswith("debian:13.8-slim@sha256:") for image in pinned), pinned)
        for image in pinned:
            self.assertRegex(image, r"@sha256:[0-9a-f]{64}$")

    def test_dockerfile_metadata_notices_and_asset_inputs(self) -> None:
        text = DOCKERFILE.read_text()
        for marker in (
            "org.opencontainers.image.source",
            "org.opencontainers.image.revision",
            "org.opencontainers.image.version",
            "org.opencontainers.image.created",
            "SOURCE_REVISION",
            'test -n "${SOURCE_DATE_EPOCH}"',
            'test -n "${SOURCE_DATE}"',
            "main.revision",
            "-trimpath",
            "-buildvcs=false",
            "COPY LICENSE",
            "/usr/local/go/LICENSE",
            "/usr/local/go/PATENTS",
            "Go-PATENTS",
            "shared-ui/",
            "community-presets/index.json",
            "presets.json",
            "USER 10001:10001",
            "COPY --from=build --chown=10001:10001 /out/data/ /data/",
        ):
            with self.subTest(marker=marker):
                self.assertIn(marker, text)
        make = MAKEFILE.read_text()
        self.assertIn("--sbom=true", make)
        self.assertIn("--provenance=mode=max", make)
        self.assertIn("--platform $(IMAGE_ARCHES)", make)
        self.assertIn("linux/amd64,linux/arm64", make)
        self.assertIn("trivy image --input $(IMAGE_ARCHIVE) --platform linux/amd64", make)
        self.assertIn("trivy image --input $(IMAGE_ARCHIVE) --platform linux/arm64", make)
        runtime = text.split("FROM debian:13.8-slim", 1)[1]
        self.assertNotRegex(runtime, r"(?m)^RUN ", "multiarch runtime stage must not execute target-arch commands")

    def test_build_context_filters_tests_fixtures_and_secrets(self) -> None:
        text = IGNORE.read_text()
        for rule in (
            "docker-controller/**/*_test.go",
            "docker-controller/tests/**",
            "docker-controller/**/testdata/**",
            "docker-controller/packaging_test.py",
            "**/secrets/**",
            "**/*.key",
            "**/*.pem",
            "**/*.crt",
            "!LICENSE",
            "!shared-ui/**",
            "!community-presets/index.json",
            "!pc-bridge/internal/bridge/presets.json",
        ):
            with self.subTest(rule=rule):
                self.assertIn(rule, text)
        ignored = subprocess.run(
            ["git", "check-ignore", "-q", "docker-controller/secrets/admin-password"],
            cwd=ROOT,
        )
        self.assertEqual(ignored.returncode, 0, "default secret files must be excluded from Git")

    def test_compose_keeps_host_network_and_hardened_runtime(self) -> None:
        text = COMPOSE.read_text()
        for marker in (
            "network_mode: host",
            'HTTP_HOST: ${HTTP_HOST:?Set HTTP_HOST',
            "DATA_DIR: /data",
            "DATA_DIR_ALLOW_FOREIGN_OWNER: ${DATA_DIR_ALLOW_FOREIGN_OWNER:-false}",
            "read_only: true",
            'user: "10001:10001"',
            "cap_drop:",
            "- ALL",
            "no-new-privileges:true",
            "/tmp:rw,noexec,nosuid,size=16m",
            "/run/secrets:ro",
            "SECURITY_MODE:",
            "TRUSTED_PROXY_CIDRS:",
            'test: ["CMD", "/usr/local/bin/k7-controller", "healthcheck"]',
            "start_period: 20s",
            "stop_grace_period: 20s",
            "TLS_CERT_FILE: ${TLS_CERT_FILE-/run/secrets/tls.crt}",
            "TLS_KEY_FILE: ${TLS_KEY_FILE-/run/secrets/tls.key}",
        ):
            with self.subTest(marker=marker):
                self.assertIn(marker, text)

    def test_server_read_bounds_and_security_wiring_are_explicit(self) -> None:
        text = MAIN.read_text()
        for marker in (
            "serverReadHeaderTimeout = 5 * time.Second",
            "serverReadTimeout       = 15 * time.Second",
            "serverWriteTimeout      = 15 * time.Second",
            "serverIdleTimeout       = 60 * time.Second",
            "serverMaxHeaderBytes    = 1 << 20",
            "ReadHeaderTimeout: serverReadHeaderTimeout",
            "ReadTimeout:       serverReadTimeout",
            "MaxHeaderBytes:    serverMaxHeaderBytes",
            "HandlerWithSecurity",
            "persistence.NewAuthStateStore",
            "TrustedProxyCIDRs: cfg.TrustedProxyCIDRs",
            "cfg.SecurityMode",
            "INSECURE DEVELOPMENT MODE",
            "signal.NotifyContext",
            "server.Shutdown",
        ):
            with self.subTest(marker=marker):
                self.assertIn(marker, text)

    def test_env_example_has_modes_without_embedded_credentials(self) -> None:
        text = (CONTROLLER / ".env.example").read_text()
        self.assertIn("SECURITY_MODE=standalone", text)
        self.assertIn("TLS_CERT_FILE=/run/secrets/tls.crt", text)
        self.assertIn("TLS_KEY_FILE=/run/secrets/tls.key", text)
        self.assertIn("ADMIN_PASSWORD_FILE=/run/secrets/admin-password", text)
        self.assertIn("trusted-proxy mode still requires application login", text)
        self.assertIn("host firewall must allow only", text)
        self.assertNotRegex(text, r"(?im)^ADMIN_PASSWORD\s*=")


class SafeProcessTests(unittest.TestCase):
    """Exercise the executable using only loopback, including lamp settings."""

    @classmethod
    def setUpClass(cls) -> None:
        if not shutil.which("openssl"):
            raise unittest.SkipTest("openssl is required to generate a temporary local TLS certificate")
        cls.temp = tempfile.TemporaryDirectory(prefix="k7-packaging-")
        cls.root = pathlib.Path(cls.temp.name)
        cls.binary = cls.root / "k7-controller"
        cls.version = "packaging-test"
        cls.revision = "packaging-test-revision"
        subprocess.run(
            [
                "go", "build", "-trimpath", "-buildvcs=false",
                f"-ldflags=-X main.version={cls.version} -X main.revision={cls.revision}",
                "-o", str(cls.binary), "./cmd/k7-controller",
            ],
            cwd=CONTROLLER,
            check=True,
            timeout=120,
        )
        cls.cert = cls.root / "controller.crt"
        cls.key = cls.root / "controller.key"
        subprocess.run(
            [
                "openssl", "req", "-x509", "-nodes", "-days", "1", "-newkey", "rsa:2048",
                "-keyout", str(cls.key), "-out", str(cls.cert), "-subj", "/CN=127.0.0.1",
                "-addext", "subjectAltName=IP:127.0.0.1",
            ],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=30,
        )
        cls.key.chmod(0o600)
        version_output = subprocess.check_output([str(cls.binary), "-version"], text=True).strip()
        if version_output != f"version={cls.version} revision={cls.revision}":
            raise AssertionError(f"version metadata mismatch: {version_output}")

    @classmethod
    def tearDownClass(cls) -> None:
        temp = getattr(cls, "temp", None)
        if temp is not None:
            temp.cleanup()

    def _port(self) -> int:
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            return sock.getsockname()[1]

    def _env(self, data_dir: pathlib.Path, password_file: pathlib.Path, mode: str, port: int) -> dict[str, str]:
        env = os.environ.copy()
        env.update(
            {
                "TZ": "UTC",
                "K7_HOST": "127.0.0.1",
                "K7_PORT": "1",
                "K7_CONNECT_TIMEOUT": "50ms",
                "K7_RESPONSE_TIMEOUT": "100ms",
                "HTTP_HOST": "127.0.0.1",
                "HTTP_PORT": str(port),
                "DATA_DIR": str(data_dir),
                "DATA_DIR_ALLOW_FOREIGN_OWNER": "false",
                "LOG_LEVEL": "error",
                "SECURITY_MODE": mode,
                "TLS_CERT_FILE": str(self.cert) if mode == "standalone" else "",
                "TLS_KEY_FILE": str(self.key) if mode == "standalone" else "",
                "ADMIN_PASSWORD_FILE": str(password_file),
                "TRUSTED_PROXY_CIDRS": "127.0.0.1/32" if mode == "trusted-proxy" else "",
            }
        )
        return env

    def _start(self, env: dict[str, str], label: str) -> tuple[subprocess.Popen[bytes], pathlib.Path, int]:
        port = int(env["HTTP_PORT"])
        log_path = self.root / f"{label}.log"
        log_file = log_path.open("wb")
        proc = subprocess.Popen([str(self.binary)], cwd=CONTROLLER, env=env, stdout=log_file, stderr=subprocess.STDOUT)
        log_file.close()
        deadline = time.monotonic() + 10
        scheme = "https" if env["SECURITY_MODE"] == "standalone" else "http"
        while time.monotonic() < deadline:
            if proc.poll() is not None:
                raise AssertionError(f"{label} exited early ({proc.returncode}): {log_path.read_text(errors='replace')}")
            try:
                connection = self._connection(scheme, port)
                connection.request("GET", "/health/live")
                response = connection.getresponse()
                body = response.read()
                connection.close()
                if response.status == 200 and json.loads(body).get("status") == "live":
                    return proc, log_path, port
            except (OSError, ssl.SSLError, http.client.HTTPException, json.JSONDecodeError):
                time.sleep(0.1)
        proc.terminate()
        proc.wait(timeout=20)
        raise AssertionError(f"{label} did not become live: {log_path.read_text(errors='replace')}")

    def _connection(self, scheme: str, port: int) -> http.client.HTTPConnection:
        if scheme == "https":
            return http.client.HTTPSConnection(
                "127.0.0.1", port, timeout=3,
                context=ssl._create_unverified_context(),
            )
        return http.client.HTTPConnection("127.0.0.1", port, timeout=3)

    def _forwarded_headers(self, mode: str, port: int) -> dict[str, str]:
        if mode == "trusted-proxy":
            return {
                "Origin": f"https://127.0.0.1:{port}",
                "X-Forwarded-Proto": "https",
                "X-Forwarded-Host": f"127.0.0.1:{port}",
                "X-Forwarded-For": "127.0.0.1",
            }
        scheme = "https" if mode == "standalone" else "http"
        return {"Origin": f"{scheme}://127.0.0.1:{port}"}

    def _login_and_read_status(self, mode: str, port: int, password: str) -> None:
        scheme = "https" if mode == "standalone" else "http"
        connection = self._connection(scheme, port)
        headers = self._forwarded_headers(mode, port)
        connection.request("GET", "/api/controller/status", headers=headers)
        unauthenticated = connection.getresponse()
        unauthenticated.read()
        self.assertEqual(unauthenticated.status, 401, "controller status must require an authenticated session")
        headers["Content-Type"] = "application/json"
        body = json.dumps({"password": password})
        connection.request("POST", "/auth/login", body=body, headers=headers)
        response = connection.getresponse()
        response_body = response.read()
        self.assertEqual(response.status, 200, response_body)
        cookie = response.getheader("Set-Cookie", "").split(";", 1)[0]
        token = json.loads(response_body)["csrf_token"]
        self.assertTrue(cookie)

        connection.request("GET", "/api/controller/status", headers={"Cookie": cookie, **self._forwarded_headers(mode, port)})
        status_response = connection.getresponse()
        status_body = status_response.read()
        connection.close()
        self.assertEqual(status_response.status, 200, status_body)
        self.assertIn("automation", json.loads(status_body))
        self.assertTrue(token)

    def _stop(self, proc: subprocess.Popen[bytes], log_path: pathlib.Path) -> str:
        proc.send_signal(signal.SIGTERM)
        try:
            code = proc.wait(timeout=18)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=3)
            self.fail("controller did not stop within the approved 15-second application grace period")
        self.assertEqual(code, 0, log_path.read_text(errors="replace"))
        return log_path.read_text(errors="replace")

    def _data_dir(self, name: str) -> pathlib.Path:
        path = self.root / name
        path.mkdir(mode=0o750)
        path.chmod(0o750)
        return path

    def test_standalone_bootstrap_login_health_body_deadline_and_persistence(self) -> None:
        password = "Packaging-test-password-2026!"
        password_file = self.root / "admin-password"
        password_file.write_text(password + "\n")
        password_file.chmod(0o600)
        data_dir = self._data_dir("standalone-data")
        port = self._port()
        env = self._env(data_dir, password_file, "standalone", port)
        proc, log_path, _ = self._start(env, "standalone")
        self._login_and_read_status("standalone", port, password)

        auth_file = data_dir / "auth.json"
        saved = auth_file.read_bytes()
        self.assertEqual(stat.S_IMODE(auth_file.stat().st_mode), 0o600)
        self.assertNotIn(password.encode(), saved)

        health = subprocess.run([str(self.binary), "healthcheck"], env=env, timeout=4)
        self.assertEqual(health.returncode, 0)

        # A partial TLS login body must be closed by ReadTimeout, without
        # exhausting the process or making the unauthenticated liveness route unavailable.
        sock = socket.create_connection(("127.0.0.1", port), timeout=3)
        sock = ssl._create_unverified_context().wrap_socket(sock, server_hostname="127.0.0.1")
        sock.settimeout(18)
        start = time.monotonic()
        sock.sendall(
            f"POST /auth/login HTTP/1.1\r\nHost: 127.0.0.1:{port}\r\nOrigin: https://127.0.0.1:{port}\r\n".encode()
            + b"Content-Type: application/json\r\nContent-Length: 100\r\nConnection: close\r\n\r\n{"
        )
        try:
            while sock.recv(4096):
                pass
        except (ssl.SSLError, ConnectionResetError):
            pass
        elapsed = time.monotonic() - start
        sock.close()
        self.assertGreaterEqual(elapsed, 12, f"slow request body was not held until the read deadline: {elapsed:.1f}s")
        self.assertLess(elapsed, 18, f"slow request body remained open for {elapsed:.1f}s")
        live = self._connection("https", port)
        live.request("GET", "/health/live")
        live_response = live.getresponse()
        self.assertEqual(live_response.status, 200)
        live.close()
        self._stop(proc, log_path)

        # Once auth.json exists the bootstrap file is optional, even if its old
        # path is unavailable during a clean container replacement.
        missing_password = self.root / "removed-admin-password"
        env["ADMIN_PASSWORD_FILE"] = str(missing_password)
        port = self._port()
        env["HTTP_PORT"] = str(port)
        proc, log_path, _ = self._start(env, "standalone-restart")
        self._login_and_read_status("standalone", port, password)
        self._stop(proc, log_path)

        # A fresh data directory without its bootstrap file fails closed before bind.
        uninitialized = self._data_dir("uninitialized-data")
        absent = self.root / "absent-bootstrap"
        invalid_env = self._env(uninitialized, absent, "standalone", self._port())
        failed = subprocess.run([str(self.binary)], cwd=CONTROLLER, env=invalid_env, capture_output=True, text=True, timeout=10)
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn("ADMIN_PASSWORD_FILE is not readable", failed.stdout + failed.stderr)
        self.assertNotIn(password, failed.stdout + failed.stderr)

    def test_trusted_proxy_keeps_login_and_only_local_proxy_metadata(self) -> None:
        password = "Trusted-proxy-test-password-2026!"
        password_file = self.root / "trusted-admin-password"
        password_file.write_text(password + "\n")
        password_file.chmod(0o600)
        data_dir = self._data_dir("trusted-data")
        port = self._port()
        proc, log_path, _ = self._start(self._env(data_dir, password_file, "trusted-proxy", port), "trusted-proxy")
        self._login_and_read_status("trusted-proxy", port, password)
        self._stop(proc, log_path)

    def test_insecure_development_is_loopback_warned_and_authenticated(self) -> None:
        password = "Development-test-password-2026!"
        password_file = self.root / "development-admin-password"
        password_file.write_text(password + "\n")
        password_file.chmod(0o600)
        data_dir = self._data_dir("development-data")
        port = self._port()
        proc, log_path, _ = self._start(self._env(data_dir, password_file, "insecure-development", port), "development")
        log_contents = self._stop(proc, log_path)
        self.assertIn("INSECURE DEVELOPMENT MODE", log_contents)
        # The warning is emitted unconditionally to stderr even at LOG_LEVEL=error.
        # Authentication is exercised on a second start after the state is persisted.
        env = self._env(data_dir, password_file, "insecure-development", self._port())
        proc, log_path, port = self._start(env, "development-auth")
        self._login_and_read_status("insecure-development", port, password)
        self._stop(proc, log_path)

    def test_standalone_rejects_a_mismatched_tls_pair_before_auth_bootstrap(self) -> None:
        mismatched_key = self.root / "mismatched.key"
        subprocess.run(
            ["openssl", "genpkey", "-algorithm", "RSA", "-out", str(mismatched_key), "-pkeyopt", "rsa_keygen_bits:2048"],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=30,
        )
        mismatched_key.chmod(0o600)
        data_dir = self._data_dir("mismatched-tls-data")
        env = self._env(data_dir, self.root / "absent-password-for-tls-test", "standalone", self._port())
        env["TLS_KEY_FILE"] = str(mismatched_key)
        failed = subprocess.run([str(self.binary)], cwd=CONTROLLER, env=env, capture_output=True, text=True, timeout=10)
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn("load standalone TLS certificate/key pair", failed.stdout + failed.stderr)
        self.assertFalse((data_dir / "auth.json").exists())

    def test_bootstrap_secret_permissions_and_size_limits_fail_closed(self) -> None:
        for label, contents, mode, expected in (
            ("public", b"public-password\n", 0o644, "must not grant group or other permissions"),
            ("oversized", b"x" * 1026, 0o600, "exceeds the 1024-byte administrator secret limit"),
        ):
            with self.subTest(label=label):
                password_file = self.root / f"{label}-bootstrap"
                password_file.write_bytes(contents)
                password_file.chmod(mode)
                data_dir = self._data_dir(f"{label}-bootstrap-data")
                env = self._env(data_dir, password_file, "standalone", self._port())
                failed = subprocess.run([str(self.binary)], cwd=CONTROLLER, env=env, capture_output=True, text=True, timeout=10)
                self.assertNotEqual(failed.returncode, 0)
                self.assertIn(expected, failed.stdout + failed.stderr)
                self.assertFalse((data_dir / "auth.json").exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
