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
IMAGE_SCAN_SCRIPT = CONTROLLER / "scripts" / "image_scan.py"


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
        self.assertIn(
            "golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f",
            pinned,
        )
        self.assertTrue(any(image.startswith("debian:13.8-slim@sha256:") for image in pinned), pinned)
        for image in pinned:
            self.assertRegex(image, r"@sha256:[0-9a-f]{64}$")
        self.assertIn(
            "debian:13.8-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0",
            pinned,
        )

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
            "MMDEBSTRAP_VERSION=1.5.7-1+deb13u1",
            "ARCH_TEST_VERSION=0.22-1",
            "FROM --platform=$BUILDPLATFORM debian:",
            "DEBIAN_SNAPSHOT=20261212T000000Z",
            "archive/debian-security/${DEBIAN_SNAPSHOT}",
            "--setup-hook=",
            "--variant=essential",
            "--include=\"${root_packages}\"",
            "--architectures=\"${TARGETARCH}\"",
            "go run ./tools/runtime-sbom/main.go",
            "runtime-inputs.spdx.json",
            "ca-certificates.crt",
            "/usr/share/zoneinfo",
            "debian-runtime-packages.txt",
            "dpkg-query --admindir=/rootfs/var/lib/dpkg",
            "FROM scratch AS runtime",
            "COPY --from=debian-rootfs /runtime-data/ /",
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
        self.assertIn("IMAGE_SCAN_DIR ?= $(CONTROLLER_DIR)/build/image-scan", make)
        self.assertIn("TRIVY ?= trivy", make)
        self.assertIn("scripts/image_scan.py", make)
        self.assertTrue(IMAGE_SCAN_SCRIPT.is_file())
        self.assertIn('--archive "$(IMAGE_ARCHIVE)"', make)
        self.assertIn('--output-dir "$(IMAGE_SCAN_DIR)"', make)
        roots = (CONTROLLER / "runtime-package-roots.txt").read_text().splitlines()
        self.assertEqual(roots, ["ca-certificates=20250419+deb13u1", "tzdata=2026f-0+deb13u1"])
        runtime = text.split("FROM scratch AS runtime", 1)[1]
        self.assertNotIn("apt-get", runtime)
        self.assertNotIn("dpkg-query", runtime)
        self.assertNotIn("/var/lib/dpkg", runtime)
        self.assertNotIn("mmdebstrap", runtime)
        self.assertNotIn("/rootfs/", runtime)
        self.assertIn("COPY --from=build /out/runtime-inputs.spdx.json", runtime)
        sbom_tool = (CONTROLLER / "tools/runtime-sbom/main.go").read_text()
        self.assertIn('"SPDX-2.3"', sbom_tool)
        self.assertIn("runtimeData", sbom_tool)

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


class ImageScanWorkflowTests(unittest.TestCase):
    FAKE_TRIVY = r'''#!/usr/bin/env python3
import json
import os
import pathlib
import sys

args = sys.argv[1:]
log_path = pathlib.Path(os.environ["FAKE_TRIVY_LOG"])
with log_path.open("a", encoding="utf-8") as log:
    log.write(json.dumps(args) + "\n")

if args == ["--version"]:
    print("Version: 0.77.0")
    print("Vulnerability DB:")
    print("  Version: 2")
    print("  UpdatedAt: 2026-12-11 12:00:00 +0000 UTC")
    print("  NextUpdate: 2026-12-12 12:00:00 +0000 UTC")
    print("  DownloadedAt: 2026-12-12 11:00:00 +0000 UTC")
    raise SystemExit(0)

if args[:2] == ["image", "--download-db-only"]:
    raise SystemExit(0)

if args[:1] != ["image"] or "--platform" not in args or "--input" not in args:
    print("unexpected fake Trivy command", file=sys.stderr)
    raise SystemExit(64)

layout = pathlib.Path(args[args.index("--input") + 1])
if not (layout / "index.json").is_file():
    print("missing extracted OCI layout", file=sys.stderr)
    raise SystemExit(65)

platform = args[args.index("--platform") + 1]
if os.environ.get("FAKE_TRIVY_MODE") == "scanner-error" and platform == "linux/arm64":
    print("fixture scanner execution error", file=sys.stderr)
    raise SystemExit(17)

mode = os.environ.get("FAKE_TRIVY_MODE")
actual_architecture = platform.split("/", 1)[1]
index = json.loads((layout / "index.json").read_text(encoding="utf-8"))

def find_platform(index, wanted_architecture):
    for item in index["manifests"]:
        media_type = item.get("mediaType", "")
        if media_type in (
            "application/vnd.oci.image.index.v1+json",
            "application/vnd.docker.distribution.manifest.list.v2+json",
        ):
            nested_hex = item["digest"].split(":", 1)[1]
            nested = json.loads((layout / "blobs" / "sha256" / nested_hex).read_text(encoding="utf-8"))
            selected = find_platform(nested, wanted_architecture)
            if selected is not None:
                return selected
            continue
        platform_descriptor = item.get("platform", {})
        if (
            platform_descriptor.get("os") == "linux"
            and platform_descriptor.get("architecture") in ("amd64", "arm64")
            and (wanted_architecture is None or platform_descriptor.get("architecture") == wanted_architecture)
        ):
            return item
    return None

wanted_architecture = None if mode == "ignore-platform" else actual_architecture
descriptor = find_platform(index, wanted_architecture)
if descriptor is None:
    print("requested platform not found in OCI layout", file=sys.stderr)
    raise SystemExit(66)
manifest_hex = descriptor["digest"].split(":", 1)[1]
manifest = json.loads((layout / "blobs" / "sha256" / manifest_hex).read_text(encoding="utf-8"))
config_descriptor = manifest["config"]
config_hex = config_descriptor["digest"].split(":", 1)[1]
image_config = json.loads((layout / "blobs" / "sha256" / config_hex).read_text(encoding="utf-8"))
for layer_descriptor in manifest.get("layers", []):
    layer_hex = layer_descriptor["digest"].split(":", 1)[1]
    if not (layout / "blobs" / "sha256" / layer_hex).is_file():
        print("missing selected image layer", file=sys.stderr)
        raise SystemExit(67)
image_id = config_descriptor["digest"]
vulnerabilities = []
if mode == "policy-failure":
    severity = "HIGH" if platform == "linux/amd64" else "CRITICAL"
    vulnerabilities.append({"VulnerabilityID": "CVE-2099-0001", "Severity": severity})

print(json.dumps({
    "SchemaVersion": 2,
    "ArtifactName": "k7-controller",
    "ArtifactType": "container_image",
    "Metadata": {
        "ImageID": image_id,
        "ImageConfig": {
            "os": image_config["os"],
            "architecture": "amd64" if mode == "wrong-platform" and platform == "linux/arm64" else image_config["architecture"],
        },
    },
    "Results": [{"Target": "debian", "Vulnerabilities": vulnerabilities}],
}))
'''

    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory(prefix="k7-image-scan-test-")
        self.root = pathlib.Path(self.temp.name)
        self.archive = self.root / "test.oci"
        self.output = self.root / "reports"
        self.fake_trivy = self.root / "fake-trivy"
        self.fake_trivy.write_text(self.FAKE_TRIVY, encoding="utf-8")
        self.fake_trivy.chmod(0o755)
        self.trivy_log = self.root / "trivy-commands.jsonl"
        self._write_oci_archive()

    def tearDown(self) -> None:
        self.temp.cleanup()

    def _write_oci_archive(
        self,
        *,
        nested: bool = False,
        attestations: bool = False,
        duplicate_amd64: bool = False,
        mismatched_config: str | None = None,
        depth: int = 1,
        bad_nested_size: bool = False,
        bad_nested_digest: bool = False,
        missing_platform: str | None = None,
        bad_layer_digest: bool = False,
    ) -> None:
        import io
        import tarfile
        import hashlib

        layout = b'{"imageLayoutVersion":"1.0.0"}\n'
        blobs: dict[str, bytes] = {}
        manifests = []
        for architecture in ("amd64", "arm64"):
            if architecture == missing_platform:
                continue
            config_architecture = "arm64" if architecture == mismatched_config else architecture
            layer_tar_buffer = io.BytesIO()
            with tarfile.open(fileobj=layer_tar_buffer, mode="w") as layer_tar:
                payload = f"fixture layer for {architecture}".encode("utf-8")
                layer_entry = tarfile.TarInfo("fixture.txt")
                layer_entry.size = len(payload)
                layer_tar.addfile(layer_entry, io.BytesIO(payload))
            layer_contents = layer_tar_buffer.getvalue()
            layer_digest = "sha256:" + hashlib.sha256(layer_contents).hexdigest()
            blobs[f"blobs/sha256/{layer_digest.split(':', 1)[1]}"] = layer_contents
            layer_descriptor_digest = layer_digest
            if bad_layer_digest and architecture == "arm64":
                layer_descriptor_digest = "sha256:" + ("0" * 64)
                blobs[f"blobs/sha256/{layer_descriptor_digest.split(':', 1)[1]}"] = layer_contents
            config_contents = json.dumps(
                {
                    "architecture": config_architecture,
                    "os": "linux",
                    "config": {},
                    "rootfs": {"type": "layers", "diff_ids": [layer_digest]},
                },
                separators=(",", ":"),
            ).encode("utf-8")
            config_digest = "sha256:" + hashlib.sha256(config_contents).hexdigest()
            manifest = {
                "schemaVersion": 2,
                "mediaType": "application/vnd.oci.image.manifest.v1+json",
                "config": {
                    "mediaType": "application/vnd.oci.image.config.v1+json",
                    "digest": config_digest,
                    "size": len(config_contents),
                },
                "layers": [
                    {
                        "mediaType": "application/vnd.oci.image.layer.v1.tar",
                        "digest": layer_descriptor_digest,
                        "size": len(layer_contents),
                    }
                ],
            }
            manifest_contents = json.dumps(manifest, separators=(",", ":")).encode("utf-8")
            manifest_digest = "sha256:" + hashlib.sha256(manifest_contents).hexdigest()
            blobs[f"blobs/sha256/{config_digest.split(':', 1)[1]}"] = config_contents
            blobs[f"blobs/sha256/{manifest_digest.split(':', 1)[1]}"] = manifest_contents
            manifests.append(
                {
                    "mediaType": "application/vnd.oci.image.manifest.v1+json",
                    "digest": manifest_digest,
                    "size": len(manifest_contents),
                    "platform": {"os": "linux", "architecture": architecture},
                }
            )
        if duplicate_amd64:
            manifests.append(dict(manifests[0]))
        if attestations:
            for suffix in ("a", "b"):
                attestation_contents = json.dumps(
                    {
                        "schemaVersion": 2,
                        "mediaType": "application/vnd.oci.image.manifest.v1+json",
                        "artifactType": "application/vnd.in-toto+json",
                        "annotations": {"org.example.attestation": suffix},
                    },
                    separators=(",", ":"),
                ).encode("utf-8")
                attestation_digest = "sha256:" + hashlib.sha256(attestation_contents).hexdigest()
                blobs[f"blobs/sha256/{attestation_digest.split(':', 1)[1]}"] = attestation_contents
                manifests.append(
                    {
                        "mediaType": "application/vnd.oci.image.manifest.v1+json",
                        "digest": attestation_digest,
                        "size": len(attestation_contents),
                        "platform": {"os": "unknown", "architecture": "unknown"},
                        "annotations": {
                            "vnd.docker.reference.type": "attestation-manifest",
                            "vnd.docker.reference.digest": "sha256:" + ("0" * 64),
                        },
                    }
                )
        index_manifests = manifests
        if nested:
            for _ in range(max(depth, 1)):
                nested_contents = json.dumps(
                    {"schemaVersion": 2, "manifests": index_manifests},
                    separators=(",", ":"),
                ).encode("utf-8")
                nested_digest = "sha256:" + hashlib.sha256(nested_contents).hexdigest()
                blobs[f"blobs/sha256/{nested_digest.split(':', 1)[1]}"] = nested_contents
                descriptor_digest = "sha256:" + ("0" * 64) if bad_nested_digest else nested_digest
                if bad_nested_digest:
                    blobs[f"blobs/sha256/{descriptor_digest.split(':', 1)[1]}"] = nested_contents
                index_manifests = [
                    {
                        "mediaType": "application/vnd.oci.image.index.v1+json",
                        "digest": descriptor_digest,
                        "size": len(nested_contents) + (1 if bad_nested_size else 0),
                    }
                ]
            index_manifests = [dict(index_manifests[0])]
        index = {"schemaVersion": 2, "manifests": index_manifests}
        members = [
            ("oci-layout", layout),
            ("index.json", json.dumps(index).encode("utf-8")),
            *blobs.items(),
        ]
        with tarfile.open(self.archive, "w") as bundle:
            for name, contents in members:
                item = tarfile.TarInfo(name)
                item.size = len(contents)
                bundle.addfile(item, io.BytesIO(contents))

    def _run_scan(self, mode: str = "success", *, via_make: bool = False) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        env.update(
            {
                "FAKE_TRIVY_MODE": mode,
                "FAKE_TRIVY_LOG": str(self.trivy_log),
            }
        )
        if via_make:
            command = [
                "make",
                "image-scan",
                f"IMAGE_ARCHIVE={self.archive}",
                f"IMAGE_SCAN_DIR={self.output}",
                f"TRIVY={self.fake_trivy}",
            ]
        else:
            command = [
                "python3",
                str(IMAGE_SCAN_SCRIPT),
                "--archive",
                str(self.archive),
                "--output-dir",
                str(self.output),
                "--trivy",
                str(self.fake_trivy),
            ]
        return subprocess.run(
            command,
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
            check=False,
            timeout=30,
        )

    def test_scan_pass_writes_two_machine_reports_and_version_metadata(self) -> None:
        result = self._run_scan(via_make=True)
        self.assertEqual(result.returncode, 0, result.stderr)

        amd64 = json.loads((self.output / "amd64.json").read_text())
        arm64 = json.loads((self.output / "arm64.json").read_text())
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(amd64["SchemaVersion"], 2)
        self.assertEqual(arm64["SchemaVersion"], 2)
        self.assertEqual(metadata["status"], "passed")
        self.assertEqual(metadata["scanner"]["version"], "0.77.0")
        self.assertEqual(metadata["vulnerabilityDatabase"]["version"], "2")
        self.assertEqual(metadata["vulnerabilityDatabase"]["updatedAt"], "2026-12-11 12:00:00 +0000 UTC")
        self.assertEqual(metadata["platforms"]["linux/amd64"]["status"], "passed")
        self.assertEqual(metadata["platforms"]["linux/arm64"]["status"], "passed")
        amd64_identity = amd64["ControllerScan"]
        arm64_identity = arm64["ControllerScan"]
        self.assertEqual(amd64_identity["requestedPlatform"], "linux/amd64")
        self.assertEqual(arm64_identity["requestedPlatform"], "linux/arm64")
        self.assertEqual(amd64_identity["resolvedPlatform"]["os"], "linux")
        self.assertEqual(arm64_identity["resolvedPlatform"]["os"], "linux")
        self.assertEqual(amd64_identity["resolvedPlatform"]["architecture"], "amd64")
        self.assertEqual(arm64_identity["resolvedPlatform"]["architecture"], "arm64")
        self.assertNotEqual(amd64_identity["imageID"], arm64_identity["imageID"])
        self.assertNotEqual(amd64_identity["manifestDigest"], arm64_identity["manifestDigest"])
        self.assertEqual(amd64_identity["imageID"], amd64_identity["configDigest"])
        self.assertEqual(arm64_identity["imageID"], arm64_identity["configDigest"])
        for platform, identity in (("linux/amd64", amd64_identity), ("linux/arm64", arm64_identity)):
            recorded = metadata["platforms"][platform]
            self.assertEqual(identity["manifestDigest"], recorded["manifestDigest"])
            self.assertEqual(identity["configDigest"], recorded["configDigest"])
        self.assertNotEqual(amd64_identity, arm64_identity, "the two platform scan identities must differ")
        self.assertEqual(metadata["platforms"]["linux/amd64"]["resolvedImage"]["architecture"], "amd64")
        self.assertEqual(metadata["platforms"]["linux/arm64"]["resolvedImage"]["architecture"], "arm64")
        self.assertTrue(metadata["archive"]["sha256"])
        self.assertTrue(metadata["archive"]["indexSha256"])

        commands = [json.loads(line) for line in self.trivy_log.read_text().splitlines()]
        self.assertIn(["image", "--download-db-only"], commands)
        scans = [command for command in commands if "--platform" in command]
        self.assertEqual([scan[scan.index("--platform") + 1] for scan in scans], ["linux/amd64", "linux/arm64"])
        for scan in scans:
            self.assertIn("--skip-db-update", scan)
            self.assertEqual(scan[scan.index("--exit-code") + 1], "0")

    def test_high_or_critical_findings_return_policy_exit_one(self) -> None:
        result = self._run_scan("policy-failure")
        self.assertEqual(result.returncode, 1, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "policy_failed")
        self.assertEqual(metadata["platforms"]["linux/amd64"]["policyFindings"], {"HIGH": 1})
        self.assertEqual(metadata["platforms"]["linux/arm64"]["policyFindings"], {"CRITICAL": 1})
        self.assertIn("threshold exceeded", result.stderr)
        for report_name in ("amd64.json", "arm64.json"):
            self.assertTrue((self.output / report_name).is_file())

    def test_scanner_execution_error_returns_two_and_is_not_policy_failure(self) -> None:
        result = self._run_scan("scanner-error")
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "scanner_error")
        self.assertEqual(metadata["error"]["stage"], "scan:linux/arm64")
        self.assertEqual(metadata["platforms"]["linux/amd64"]["status"], "passed")
        self.assertEqual(metadata["platforms"]["linux/arm64"]["status"], "scanner_error")
        self.assertEqual(metadata["error"]["stderr"], "fixture scanner execution error\n")
        self.assertTrue((self.output / "amd64.json").is_file())
        self.assertFalse((self.output / "arm64.json").exists())

    def test_make_failure_diagnostic_preserves_policy_vs_execution_classification(self) -> None:
        policy = self._run_scan("policy-failure", via_make=True)
        self.assertNotEqual(policy.returncode, 0)
        self.assertIn("Error 1", policy.stderr)
        self.assertEqual(json.loads((self.output / "metadata.json").read_text())["status"], "policy_failed")

        scanner = self._run_scan("scanner-error", via_make=True)
        self.assertNotEqual(scanner.returncode, 0)
        self.assertIn("Error 2", scanner.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "scanner_error")

    def test_scanner_wrong_architecture_is_rejected(self) -> None:
        result = self._run_scan("wrong-platform")
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "scanner_error")
        self.assertEqual(metadata["error"]["stage"], "verify:linux/arm64")
        self.assertIn("resolved linux/amd64 for requested linux/arm64", metadata["error"]["message"])
        self.assertTrue((self.output / "amd64.json").is_file())
        self.assertFalse((self.output / "arm64.json").exists())

    def test_nested_index_and_buildkit_attestations_scan_both_platforms(self) -> None:
        self._write_oci_archive(nested=True, attestations=True)
        result = self._run_scan()
        self.assertEqual(result.returncode, 0, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "passed")
        amd64 = metadata["platforms"]["linux/amd64"]
        arm64 = metadata["platforms"]["linux/arm64"]
        self.assertEqual(amd64["status"], "passed")
        self.assertEqual(arm64["status"], "passed")
        self.assertNotEqual(amd64["manifestDigest"], arm64["manifestDigest"])
        self.assertNotEqual(amd64["configDigest"], arm64["configDigest"])
        commands = [json.loads(line) for line in self.trivy_log.read_text().splitlines()]
        self.assertEqual(
            [command[command.index("--platform") + 1] for command in commands if "--platform" in command],
            ["linux/amd64", "linux/arm64"],
        )

    def test_trivy_that_ignores_platform_still_scans_each_isolated_image(self) -> None:
        self._write_oci_archive(nested=True, attestations=True)
        result = self._run_scan("ignore-platform")
        self.assertEqual(result.returncode, 0, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "passed")
        self.assertEqual(metadata["platforms"]["linux/amd64"]["resolvedImage"]["architecture"], "amd64")
        self.assertEqual(metadata["platforms"]["linux/arm64"]["resolvedImage"]["architecture"], "arm64")
        commands = [json.loads(line) for line in self.trivy_log.read_text().splitlines()]
        scans = [command for command in commands if "--input" in command]
        self.assertEqual(len(scans), 2)
        self.assertEqual(len({command[command.index("--input") + 1] for command in scans}), 2)

    def test_nested_index_descriptor_size_mismatch_is_rejected_before_scanner(self) -> None:
        self._write_oci_archive(nested=True, bad_nested_size=True)
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertEqual(metadata["error"]["stage"], "archive")
        self.assertIn("blob size does not match", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_nested_index_descriptor_digest_mismatch_is_rejected_before_scanner(self) -> None:
        self._write_oci_archive(nested=True, bad_nested_digest=True)
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("blob digest does not match", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_nested_index_missing_required_platform_is_rejected(self) -> None:
        self._write_oci_archive(nested=True, missing_platform="arm64")
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("missing required platform(s): linux/arm64", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_duplicate_platform_inside_nested_index_is_rejected(self) -> None:
        self._write_oci_archive(nested=True, duplicate_amd64=True)
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("duplicate descriptors for linux/amd64", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_nested_index_platform_must_match_image_config(self) -> None:
        self._write_oci_archive(nested=True, mismatched_config="amd64")
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("index platform disagrees with its image config", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_platform_layer_digest_is_verified_before_scanner(self) -> None:
        self._write_oci_archive(nested=True, bad_layer_digest=True)
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("linux/arm64 layer 0 blob digest does not match", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())

    def test_nested_index_depth_is_bounded(self) -> None:
        self._write_oci_archive(nested=True, depth=20)
        result = self._run_scan()
        self.assertEqual(result.returncode, 2, result.stderr)
        metadata = json.loads((self.output / "metadata.json").read_text())
        self.assertEqual(metadata["status"], "input_error")
        self.assertIn("nesting exceeds", metadata["error"]["message"])
        self.assertFalse(self.trivy_log.exists())


if __name__ == "__main__":
    unittest.main(verbosity=2)
