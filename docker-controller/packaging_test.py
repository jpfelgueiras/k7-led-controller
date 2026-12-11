"""Regression checks for the Docker packaging contract (stdlib only)."""

from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


MODULE = Path(__file__).resolve().parent
REPO = MODULE.parent
COMPOSE = MODULE / "docker-compose.yml"


def compose_config(*, http_host: str | None) -> subprocess.CompletedProcess[str]:
    docker = shutil.which("docker")
    if docker is None:
        raise unittest.SkipTest("Docker Compose is required for Compose regression checks")

    env = os.environ.copy()
    for key in (
        "HTTP_HOST",
        "HTTP_PORT",
        "DATA_PATH",
        "K7_HOST",
        "K7_PORT",
        "K7_BIND_IP",
        "K7_CONNECT_TIMEOUT",
        "K7_RESPONSE_TIMEOUT",
        "TZ",
        "LOG_LEVEL",
    ):
        env.pop(key, None)
    if http_host is not None:
        env["HTTP_HOST"] = http_host

    return subprocess.run(
        [docker, "compose", "--env-file", os.devnull, "-f", str(COMPOSE), "config", "--format", "json"],
        cwd=MODULE,
        env=env,
        text=True,
        capture_output=True,
        check=False,
    )


class PackagingRegressionTests(unittest.TestCase):
    def test_buildkit_applies_root_ignore_rules_to_context(self) -> None:
        docker = shutil.which("docker")
        if docker is None:
            self.skipTest("Docker Buildx is required for build-context regression checks")

        daemon = subprocess.run([docker, "info"], capture_output=True, check=False)
        buildx = subprocess.run([docker, "buildx", "version"], capture_output=True, check=False)
        if daemon.returncode != 0 or buildx.returncode != 0:
            self.skipTest("a reachable Docker daemon and Buildx are required")

        with tempfile.TemporaryDirectory(prefix="k7-packaging-context-") as temporary:
            context = Path(temporary) / "context"
            output = Path(temporary) / "output"
            context.mkdir()
            shutil.copyfile(REPO / ".dockerignore", context / ".dockerignore")

            fixtures = {
                "docker-controller/go.mod": "module example.test/controller\n",
                "docker-controller/cmd/k7-controller/main.go": "package main\n",
                "docker-controller/.env.example": "HTTP_HOST=\n",
                "docker-controller/.env": "SECRET=must-not-enter-context\n",
                "docker-controller/data/state.json": "persistent state\n",
                "docker-controller/build/output": "generated output\n",
                "docker-controller/packaging_test.py": "test source\n",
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
                [
                    docker,
                    "buildx",
                    "build",
                    "--file",
                    "-",
                    "--output",
                    f"type=local,dest={output}",
                    ".",
                ],
                cwd=context,
                input="FROM scratch\nCOPY . /context/\n",
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

            for relative in (
                "docker-controller/go.mod",
                "docker-controller/cmd/k7-controller/main.go",
                "docker-controller/.env.example",
                "shared-ui/index.html",
                "shared-ui/vendor/bootstrap.min.css",
                "community-presets/index.json",
                "pc-bridge/internal/bridge/presets.json",
            ):
                with self.subTest(included=relative):
                    self.assertTrue((output / "context" / relative).is_file())

            for relative in (
                ".env",
                "AGENTS.md",
                "docker-controller/.env",
                "docker-controller/data/state.json",
                "docker-controller/build/output",
                "docker-controller/packaging_test.py",
                "community-presets/other.json",
                "android/app.kt",
            ):
                with self.subTest(excluded=relative):
                    self.assertFalse((output / "context" / relative).exists())

    def test_build_context_contains_canonical_ui_and_local_presets(self) -> None:
        result = compose_config(http_host="192.0.2.10")
        self.assertEqual(result.returncode, 0, result.stderr)
        config = json.loads(result.stdout)
        service = config["services"]["k7-controller"]
        build = service["build"]

        self.assertEqual(Path(build["context"]).resolve(), REPO.resolve())
        self.assertEqual(build["dockerfile"], "docker-controller/Dockerfile")

        dockerfile = (MODULE / "Dockerfile").read_text()
        ignore = (REPO / ".dockerignore").read_text()
        self.assertIn("!docker-controller/**", ignore)
        self.assertIn("!shared-ui/**", ignore)
        self.assertIn("community-presets/*", ignore)
        self.assertIn("!community-presets/index.json", ignore)
        self.assertIn("!pc-bridge/internal/bridge/presets.json", ignore)
        self.assertIn("**/.env", ignore)
        self.assertIn("!docker-controller/.env.example", ignore)
        self.assertIn("docker-controller/packaging_test.py", ignore)
        for source in (
            "shared-ui/index.html",
            "shared-ui/mobile.html",
            "shared-ui/vendor/bootstrap.min.css",
            "community-presets/index.json",
            "pc-bridge/internal/bridge/presets.json",
        ):
            with self.subTest(source=source):
                self.assertTrue((REPO / source).is_file())
                self.assertIn(source.split("/")[0], ignore)
                self.assertIn(source.split("/")[0], dockerfile)
        self.assertIn("COPY shared-ui/ /usr/share/k7-controller/shared-ui/", dockerfile)
        self.assertIn(
            "COPY community-presets/index.json /usr/share/k7-controller/community-presets/index.json",
            dockerfile,
        )
        self.assertIn(
            "COPY pc-bridge/internal/bridge/presets.json /usr/share/k7-controller/presets.json",
            dockerfile,
        )
        for required in (
            "/usr/share/k7-controller/shared-ui/index.html",
            "/usr/share/k7-controller/shared-ui/mobile.html",
            "/usr/share/k7-controller/shared-ui/vendor/bootstrap.min.css",
            "/usr/share/k7-controller/community-presets/index.json",
            "/usr/share/k7-controller/presets.json",
        ):
            self.assertIn(f"test -s {required}", dockerfile)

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

        dockerfile = (MODULE / "Dockerfile").read_text()
        self.assertIn("USER 10001:10001", dockerfile)
        self.assertIn("VOLUME [\"/data\"]", dockerfile)
        self.assertIn('ENTRYPOINT ["/usr/local/bin/k7-controller"]', dockerfile)

        data_mounts = [mount for mount in service["volumes"] if mount["target"] == "/data"]
        self.assertEqual(len(data_mounts), 1)
        self.assertEqual(data_mounts[0]["type"], "bind")

        health = service["healthcheck"]
        self.assertEqual(health["test"], ["CMD", "/usr/local/bin/k7-controller", "healthcheck"])
        self.assertEqual(health["interval"], "30s")
        self.assertEqual(health["timeout"], "3s")
        self.assertEqual(health["start_period"], "20s")
        self.assertEqual(health["retries"], 3)

    def test_env_example_matches_full_response_timeout(self) -> None:
        assignments = {}
        for line in (MODULE / ".env.example").read_text().splitlines():
            line = line.strip()
            if line and not line.startswith("#") and "=" in line:
                key, value = line.split("=", 1)
                assignments[key] = value

        self.assertEqual(
            assignments,
            {
                "TZ": "Europe/Lisbon",
                "K7_HOST": "192.168.4.1",
                "K7_PORT": "8266",
                "K7_BIND_IP": "",
                "K7_CONNECT_TIMEOUT": "500ms",
                "K7_RESPONSE_TIMEOUT": "5s",
                "HTTP_HOST": "",
                "HTTP_PORT": "8080",
                "DATA_DIR": "/data",
                "LOG_LEVEL": "info",
                "DATA_PATH": "./data",
            },
        )


if __name__ == "__main__":
    unittest.main()
