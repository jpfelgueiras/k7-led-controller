#!/usr/bin/env python3
"""Scan both platform images in a Buildx OCI archive with Trivy.

Exit status is 0 when both reports are below the HIGH/CRITICAL policy
threshold, 1 when scanning completed and the threshold was exceeded, and 2
when input validation or scanner execution failed.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
from datetime import datetime, timezone
from typing import Any


PLATFORMS = ("linux/amd64", "linux/arm64")
REPORT_NAMES = {"linux/amd64": "amd64.json", "linux/arm64": "arm64.json"}
POLICY_SEVERITIES = ("HIGH", "CRITICAL")
MAX_ARCHIVE_MEMBERS = 250_000
MAX_OCI_INDEX_DEPTH = 16
MAX_OCI_INDEX_DESCRIPTORS = 50_000
OCI_INDEX_MEDIA_TYPES = {
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
}
OCI_MANIFEST_MEDIA_TYPES = {
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
}


class ScanFailure(Exception):
    def __init__(self, kind: str, stage: str, message: str, stderr: str = "") -> None:
        super().__init__(message)
        self.kind = kind
        self.stage = stage
        self.stderr = stderr


def utc_now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds")


def write_json(path: pathlib.Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    temporary.replace(path)


def sha256_file(path: pathlib.Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def verify_oci_blob_file(destination: pathlib.Path, digest: str, expected_size: Any, description: str) -> pathlib.Path:
    match = re.fullmatch(r"sha256:([0-9a-f]{64})", digest) if isinstance(digest, str) else None
    if match is None:
        raise ScanFailure("input_error", "archive", f"OCI {description} has an invalid SHA-256 digest")
    if not isinstance(expected_size, int) or isinstance(expected_size, bool) or expected_size < 0:
        raise ScanFailure("input_error", "archive", f"OCI {description} has an invalid descriptor size")
    blob = destination / "blobs" / "sha256" / match.group(1)
    try:
        actual_size = blob.stat().st_size
    except OSError as error:
        raise ScanFailure("input_error", "archive", f"cannot read OCI {description} blob: {error}") from error
    if expected_size != actual_size:
        raise ScanFailure("input_error", "archive", f"OCI {description} blob size does not match its descriptor")
    try:
        actual_digest = "sha256:" + sha256_file(blob)
    except OSError as error:
        raise ScanFailure("input_error", "archive", f"cannot verify OCI {description} blob: {error}") from error
    if actual_digest != digest:
        raise ScanFailure("input_error", "archive", f"OCI {description} blob digest does not match its descriptor")
    return blob


def read_oci_blob(destination: pathlib.Path, digest: str, expected_size: Any, description: str) -> bytes:
    blob = verify_oci_blob_file(destination, digest, expected_size, description)
    try:
        contents = blob.read_bytes()
    except OSError as error:
        raise ScanFailure("input_error", "archive", f"cannot read OCI {description} blob: {error}") from error
    return contents


def extract_oci_archive(archive: pathlib.Path, destination: pathlib.Path) -> dict[str, dict[str, Any]]:
    """Extract a trusted Buildx tar to a temporary OCI layout safely."""
    destination.mkdir(parents=True, exist_ok=True)
    seen_files: set[str] = set()
    members_seen = 0

    try:
        with tarfile.open(archive, mode="r:*") as bundle:
            for member in bundle:
                members_seen += 1
                if members_seen > MAX_ARCHIVE_MEMBERS:
                    raise ScanFailure("input_error", "archive", "OCI archive contains too many entries")

                raw_name = member.name
                name = raw_name.rstrip("/")
                if not name or name == ".":
                    if member.isdir():
                        continue
                    raise ScanFailure("input_error", "archive", "OCI archive contains an empty file path")

                relative = pathlib.PurePosixPath(name)
                if relative.is_absolute() or any(part in ("", ".", "..") for part in relative.parts):
                    raise ScanFailure("input_error", "archive", f"unsafe OCI archive path: {raw_name!r}")
                if "\\" in name:
                    raise ScanFailure("input_error", "archive", f"unsafe OCI archive path: {raw_name!r}")

                target = destination.joinpath(*relative.parts)
                if member.isdir():
                    target.mkdir(parents=True, exist_ok=True)
                    continue
                if not member.isfile():
                    raise ScanFailure("input_error", "archive", f"unsupported OCI archive entry: {raw_name!r}")
                if name in seen_files:
                    raise ScanFailure("input_error", "archive", f"duplicate OCI archive file: {raw_name!r}")
                seen_files.add(name)

                target.parent.mkdir(parents=True, exist_ok=True)
                source = bundle.extractfile(member)
                if source is None:
                    raise ScanFailure("input_error", "archive", f"cannot read OCI archive entry: {raw_name!r}")
                with source, target.open("xb") as output:
                    shutil.copyfileobj(source, output, length=1024 * 1024)
    except ScanFailure:
        raise
    except (OSError, tarfile.TarError, EOFError) as error:
        raise ScanFailure("input_error", "archive", f"cannot read OCI archive: {error}") from error

    index_path = destination / "index.json"
    if not index_path.is_file() or not (destination / "oci-layout").is_file():
        raise ScanFailure("input_error", "archive", "archive is not a root OCI image layout")

    try:
        root_index = json.loads(index_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise ScanFailure("input_error", "archive", f"OCI index.json is invalid: {error}") from error
    if not isinstance(root_index, dict) or not isinstance(root_index.get("manifests"), list):
        raise ScanFailure("input_error", "archive", "OCI index.json does not contain a manifests array")

    available: dict[str, dict[str, Any]] = {}
    descriptors_seen = 0

    def decode_index(contents: bytes, description: str, expected_media_type: str | None = None) -> dict[str, Any]:
        try:
            value = json.loads(contents.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as error:
            raise ScanFailure("input_error", "archive", f"OCI {description} is invalid: {error}") from error
        if not isinstance(value, dict) or not isinstance(value.get("manifests"), list):
            raise ScanFailure("input_error", "archive", f"OCI {description} does not contain a manifests array")
        declared_media_type = value.get("mediaType")
        if expected_media_type is not None and declared_media_type is not None and declared_media_type != expected_media_type:
            raise ScanFailure("input_error", "archive", f"OCI {description} media type disagrees with its descriptor")
        return value

    def inspect_manifest(descriptor: dict[str, Any], platform: dict[str, Any], name: str) -> None:
        if name in available:
            raise ScanFailure("input_error", "archive", f"OCI index contains duplicate descriptors for {name}")
        media_type = descriptor.get("mediaType")
        if media_type not in OCI_MANIFEST_MEDIA_TYPES:
            raise ScanFailure("input_error", "archive", f"OCI {name} descriptor has unsupported manifest media type")
        manifest_digest = descriptor.get("digest")
        manifest_bytes = read_oci_blob(destination, manifest_digest, descriptor.get("size"), f"{name} manifest")
        try:
            manifest = json.loads(manifest_bytes.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as error:
            raise ScanFailure("input_error", "archive", f"OCI {name} manifest is invalid: {error}") from error
        if not isinstance(manifest, dict) or not isinstance(manifest.get("config"), dict):
            raise ScanFailure("input_error", "archive", f"OCI {name} manifest has no config descriptor")
        declared_media_type = manifest.get("mediaType")
        if declared_media_type is not None and declared_media_type != media_type:
            raise ScanFailure("input_error", "archive", f"OCI {name} descriptor media type disagrees with its manifest")
        config_descriptor = manifest["config"]
        if not isinstance(config_descriptor, dict):
            raise ScanFailure("input_error", "archive", f"OCI {name} config descriptor is invalid")
        config_digest = config_descriptor.get("digest")
        config_bytes = read_oci_blob(destination, config_digest, config_descriptor.get("size"), f"{name} config")
        try:
            image_config = json.loads(config_bytes.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as error:
            raise ScanFailure("input_error", "archive", f"OCI {name} image config is invalid: {error}") from error
        if not isinstance(image_config, dict):
            raise ScanFailure("input_error", "archive", f"OCI {name} image config is not an object")
        os_name = platform["os"]
        architecture = platform["architecture"]
        if image_config.get("os") != os_name or image_config.get("architecture") != architecture:
            raise ScanFailure(
                "input_error",
                "archive",
                f"OCI {name} index platform disagrees with its image config",
            )
        layers = manifest.get("layers")
        if not isinstance(layers, list):
            raise ScanFailure("input_error", "archive", f"OCI {name} manifest does not contain a layers array")
        for layer_number, layer_descriptor in enumerate(layers):
            if not isinstance(layer_descriptor, dict) or not isinstance(layer_descriptor.get("mediaType"), str):
                raise ScanFailure("input_error", "archive", f"OCI {name} layer {layer_number} descriptor is invalid")
            verify_oci_blob_file(
                destination,
                layer_descriptor.get("digest"),
                layer_descriptor.get("size"),
                f"{name} layer {layer_number}",
            )
        available[name] = {
            "os": os_name,
            "architecture": architecture,
            "variant": platform.get("variant"),
            "manifestDigest": manifest_digest,
            "manifestSize": descriptor["size"],
            "configDigest": config_digest,
            "configSize": config_descriptor["size"],
            "mediaType": media_type,
            "layerDescriptors": layers,
        }

    def visit_index(index: dict[str, Any], depth: int, ancestors: frozenset[str]) -> None:
        nonlocal descriptors_seen
        if depth > MAX_OCI_INDEX_DEPTH:
            raise ScanFailure(
                "input_error",
                "archive",
                f"OCI index nesting exceeds the limit of {MAX_OCI_INDEX_DEPTH}",
            )

        for descriptor in index["manifests"]:
            descriptors_seen += 1
            if descriptors_seen > MAX_OCI_INDEX_DESCRIPTORS:
                raise ScanFailure("input_error", "archive", "OCI indexes contain too many descriptors")
            if not isinstance(descriptor, dict):
                raise ScanFailure("input_error", "archive", "OCI index contains a malformed descriptor")

            media_type = descriptor.get("mediaType")
            if not isinstance(media_type, str):
                raise ScanFailure("input_error", "archive", "OCI index descriptor has no valid media type")
            platform = descriptor.get("platform")
            annotations = descriptor.get("annotations")
            attestation = (
                isinstance(annotations, dict)
                and annotations.get("vnd.docker.reference.type") == "attestation-manifest"
            )

            if attestation:
                if media_type not in OCI_MANIFEST_MEDIA_TYPES:
                    raise ScanFailure("input_error", "archive", "BuildKit attestation has an unsupported media type")
                if not isinstance(platform, dict) or platform.get("os") != "unknown" or platform.get("architecture") != "unknown":
                    raise ScanFailure("input_error", "archive", "BuildKit attestation does not use unknown/unknown platform")
                # Attestations are not runnable images, but their descriptor must still
                # identify a real, size-checked blob in the archive.
                read_oci_blob(destination, descriptor.get("digest"), descriptor.get("size"), "BuildKit attestation")
                continue

            if media_type in OCI_INDEX_MEDIA_TYPES:
                digest = descriptor.get("digest")
                if not isinstance(digest, str):
                    raise ScanFailure("input_error", "archive", "OCI nested index has an invalid digest")
                if digest in ancestors:
                    raise ScanFailure("input_error", "archive", "OCI index contains a recursive digest cycle")
                contents = read_oci_blob(destination, digest, descriptor.get("size"), "nested index")
                child = decode_index(contents, "nested index", media_type)
                visit_index(child, depth + 1, ancestors | {digest})
                continue

            if media_type not in OCI_MANIFEST_MEDIA_TYPES:
                if isinstance(platform, dict) and platform.get("os") == "linux" and platform.get("architecture") in ("amd64", "arm64"):
                    raise ScanFailure("input_error", "archive", "required OCI platform descriptor has an unsupported media type")
                continue

            if platform is None:
                # OCI indexes may include non-runnable artifacts without a platform.
                continue
            if not isinstance(platform, dict):
                raise ScanFailure("input_error", "archive", "OCI manifest descriptor has an invalid platform")
            os_name = platform.get("os")
            architecture = platform.get("architecture")
            if not isinstance(os_name, str) or not isinstance(architecture, str):
                raise ScanFailure("input_error", "archive", "OCI manifest descriptor has an incomplete platform")
            name = f"{os_name}/{architecture}"
            if name not in PLATFORMS:
                if os_name == "unknown" or architecture == "unknown":
                    raise ScanFailure("input_error", "archive", "unrecognized OCI unknown-platform artifact")
                continue
            inspect_manifest(descriptor, platform, name)

    root_index_digest = "sha256:" + sha256_file(index_path)
    visit_index(root_index, 0, frozenset({root_index_digest}))

    missing = [platform for platform in PLATFORMS if platform not in available]
    if missing:
        raise ScanFailure("input_error", "archive", f"OCI index is missing required platform(s): {', '.join(missing)}")
    if available["linux/amd64"]["manifestDigest"] == available["linux/arm64"]["manifestDigest"]:
        raise ScanFailure("input_error", "archive", "OCI index reuses one manifest digest for both required platforms")
    return available


def materialize_platform_layout(
    source_layout: pathlib.Path,
    destination_layout: pathlib.Path,
    platform: str,
    identity: dict[str, Any],
) -> None:
    """Create a verified OCI layout whose root index selects exactly one image."""
    try:
        destination_layout.mkdir(parents=True, exist_ok=False)
        shutil.copyfile(source_layout / "oci-layout", destination_layout / "oci-layout")
        blob_directory = destination_layout / "blobs" / "sha256"
        blob_directory.mkdir(parents=True)

        references = [
            (identity["manifestDigest"], identity["manifestSize"]),
            (identity["configDigest"], identity["configSize"]),
            *(
                (descriptor["digest"], descriptor["size"])
                for descriptor in identity["layerDescriptors"]
            ),
        ]
        for digest, expected_size in references:
            match = re.fullmatch(r"sha256:([0-9a-f]{64})", digest) if isinstance(digest, str) else None
            if match is None:
                raise ScanFailure("input_error", "archive", f"OCI {platform} layout has an invalid blob digest")
            source_blob = source_layout / "blobs" / "sha256" / match.group(1)
            destination_blob = blob_directory / match.group(1)
            if destination_blob.exists():
                continue
            try:
                os.link(source_blob, destination_blob)
            except OSError:
                shutil.copyfile(source_blob, destination_blob)
            if destination_blob.stat().st_size != expected_size:
                raise ScanFailure(
                    "input_error",
                    "archive",
                    f"OCI {platform} materialized blob size does not match its descriptor",
                )

        os_name, architecture = platform.split("/", 1)
        platform_descriptor = {"os": os_name, "architecture": architecture}
        if identity.get("variant") is not None:
            platform_descriptor["variant"] = identity["variant"]
        write_json(
            destination_layout / "index.json",
            {
                "schemaVersion": 2,
                "mediaType": "application/vnd.oci.image.index.v1+json",
                "manifests": [
                    {
                        "mediaType": identity["mediaType"],
                        "digest": identity["manifestDigest"],
                        "size": identity["manifestSize"],
                        "platform": platform_descriptor,
                    }
                ],
            },
        )
    except ScanFailure:
        raise
    except OSError as error:
        raise ScanFailure(
            "input_error",
            "archive",
            f"cannot materialize OCI layout for {platform}: {error}",
        ) from error


def run_command(command: list[str], stage: str) -> subprocess.CompletedProcess[str]:
    try:
        return subprocess.run(command, capture_output=True, check=False, text=True, encoding="utf-8", errors="replace")
    except (OSError, subprocess.SubprocessError) as error:
        raise ScanFailure("scanner_error", stage, f"could not run scanner command: {error}") from error


def parse_trivy_version(output: str) -> tuple[dict[str, Any], dict[str, Any]]:
    scanner_match = re.search(r"(?m)^\s*Version:\s*([^\s]+)", output)
    if scanner_match is None:
        raise ScanFailure("scanner_error", "scanner_metadata", "Trivy version output did not include a scanner version")

    lines = output.splitlines()
    db_start = next((index for index, line in enumerate(lines) if line.strip() == "Vulnerability DB:"), None)
    if db_start is None:
        raise ScanFailure("scanner_error", "scanner_metadata", "Trivy version output did not include vulnerability database metadata")

    database: dict[str, Any] = {}
    for line in lines[db_start + 1 :]:
        match = re.match(r"^\s+(Version|UpdatedAt|NextUpdate|DownloadedAt):\s*(.*?)\s*$", line)
        if match:
            key = match.group(1)
            normalized = {
                "Version": "version",
                "UpdatedAt": "updatedAt",
                "NextUpdate": "nextUpdate",
                "DownloadedAt": "downloadedAt",
            }[key]
            database[normalized] = match.group(2)
            continue
        if line and not line[0].isspace() and line.rstrip().endswith(":"):
            break

    if not database.get("version"):
        raise ScanFailure("scanner_error", "scanner_metadata", "Trivy version output did not include a vulnerability database version")
    scanner = {"name": "Trivy", "version": scanner_match.group(1), "versionOutput": output.strip()}
    database["versionOutput"] = "\n".join(lines[db_start:]).strip()
    return scanner, database


def finding_counts(report: dict[str, Any]) -> dict[str, int]:
    counts: dict[str, int] = {}
    results = report.get("Results", [])
    if not isinstance(results, list):
        return counts
    for result in results:
        if not isinstance(result, dict):
            continue
        vulnerabilities = result.get("Vulnerabilities", [])
        if not isinstance(vulnerabilities, list):
            continue
        for vulnerability in vulnerabilities:
            if not isinstance(vulnerability, dict):
                continue
            severity = str(vulnerability.get("Severity", "UNKNOWN")).upper()
            counts[severity] = counts.get(severity, 0) + 1
    return dict(sorted(counts.items()))


def resolved_image_identity(report: dict[str, Any], requested_platform: str, expected_config_digest: str) -> dict[str, Any]:
    metadata = report.get("Metadata")
    if not isinstance(metadata, dict):
        raise ScanFailure("scanner_error", f"verify:{requested_platform}", "Trivy report omitted image metadata")
    image_config = metadata.get("ImageConfig")
    if not isinstance(image_config, dict):
        raise ScanFailure("scanner_error", f"verify:{requested_platform}", "Trivy report omitted image configuration identity")
    actual_os = image_config.get("os")
    actual_architecture = image_config.get("architecture")
    expected_os, expected_architecture = requested_platform.split("/", 1)
    if actual_os != expected_os or actual_architecture != expected_architecture:
        raise ScanFailure(
            "scanner_error",
            f"verify:{requested_platform}",
            f"Trivy resolved {actual_os}/{actual_architecture} for requested {requested_platform}",
        )
    image_id = metadata.get("ImageID")
    if not isinstance(image_id, str) or not image_id:
        raise ScanFailure("scanner_error", f"verify:{requested_platform}", "Trivy report omitted image ID")
    if image_id != expected_config_digest:
        raise ScanFailure(
            "scanner_error",
            f"verify:{requested_platform}",
            f"Trivy image ID {image_id} does not match OCI config digest {expected_config_digest}",
        )
    return {
        "os": actual_os,
        "architecture": actual_architecture,
        "variant": image_config.get("variant"),
        "imageID": image_id,
        "artifactName": report.get("ArtifactName"),
        "artifactType": report.get("ArtifactType"),
    }


def clear_previous_outputs(output_dir: pathlib.Path) -> None:
    output_dir.mkdir(parents=True, exist_ok=True)
    for name in (*REPORT_NAMES.values(), "metadata.json"):
        try:
            (output_dir / name).unlink()
        except FileNotFoundError:
            pass


def write_failure_metadata(output_dir: pathlib.Path, metadata: dict[str, Any], failure: ScanFailure) -> None:
    metadata["status"] = failure.kind
    metadata["finishedAtUTC"] = utc_now()
    metadata["error"] = {"stage": failure.stage, "message": str(failure)}
    if failure.stderr:
        metadata["error"]["stderr"] = failure.stderr[-16_384:]
    write_json(output_dir / "metadata.json", metadata)


def perform_scan(archive: pathlib.Path, output_dir: pathlib.Path, trivy: str) -> int:
    metadata: dict[str, Any] = {
        "schemaVersion": 1,
        "startedAtUTC": utc_now(),
        "archive": {"path": str(archive), "sha256": None},
        "policy": {"severityThreshold": list(POLICY_SEVERITIES), "rule": "any HIGH or CRITICAL vulnerability fails"},
        "platforms": {},
    }

    try:
        clear_previous_outputs(output_dir)
        if not archive.is_file():
            raise ScanFailure("input_error", "archive", f"OCI archive does not exist or is not a regular file: {archive}")
        metadata["archive"]["sha256"] = sha256_file(archive)

        output_parent = output_dir.parent
        output_parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="image-scan-layout-", dir=output_parent) as temporary:
            temporary_root = pathlib.Path(temporary)
            source_layout = temporary_root / "archive-layout"
            archive_platforms = extract_oci_archive(archive, source_layout)
            metadata["archive"]["indexSha256"] = sha256_file(source_layout / "index.json")
            platform_layouts: dict[str, pathlib.Path] = {}
            for platform, identity in archive_platforms.items():
                metadata["platforms"][platform] = {
                    "status": "pending",
                    "requestedPlatform": {key: identity[key] for key in ("os", "architecture", "variant") if identity.get(key) is not None},
                    "manifestDigest": identity["manifestDigest"],
                    "configDigest": identity["configDigest"],
                    "manifestMediaType": identity["mediaType"],
                }
                platform_layout = temporary_root / f"platform-{platform.replace('/', '-')}"
                materialize_platform_layout(source_layout, platform_layout, platform, identity)
                platform_layouts[platform] = platform_layout

            update_command = [trivy, "image", "--download-db-only"]
            update_result = run_command(update_command, "database_update")
            metadata["databaseUpdate"] = {"command": ["trivy", "image", "--download-db-only"], "exitCode": update_result.returncode}
            if update_result.returncode != 0:
                raise ScanFailure(
                    "scanner_error",
                    "database_update",
                    f"Trivy vulnerability database update failed with exit code {update_result.returncode}",
                    update_result.stderr,
                )
            if update_result.stderr.strip():
                metadata["databaseUpdate"]["stderr"] = update_result.stderr[-16_384:]

            version_result = run_command([trivy, "--version"], "scanner_metadata")
            if version_result.returncode != 0:
                raise ScanFailure(
                    "scanner_error",
                    "scanner_metadata",
                    f"Trivy version query failed with exit code {version_result.returncode}",
                    version_result.stderr,
                )
            version_output = "\n".join(part for part in (version_result.stdout, version_result.stderr) if part).strip()
            metadata["versionProbe"] = {
                "command": ["trivy", "--version"],
                "exitCode": version_result.returncode,
                "output": version_output,
            }
            scanner, database = parse_trivy_version(version_output)
            metadata["scanner"] = scanner
            metadata["vulnerabilityDatabase"] = database

            policy_exceeded = False
            for platform in PLATFORMS:
                report_name = REPORT_NAMES[platform]
                command = [
                    trivy,
                    "image",
                    "--input",
                    str(platform_layouts[platform]),
                    "--platform",
                    platform,
                    "--format",
                    "json",
                    "--exit-code",
                    "0",
                    "--skip-db-update",
                ]
                result = run_command(command, f"scan:{platform}")
                platform_entry: dict[str, Any] = metadata["platforms"][platform]
                platform_entry.update(
                    {
                        "status": "scanner_error",
                        "report": report_name,
                        "scannerExitCode": result.returncode,
                        "command": [
                            "trivy",
                            "image",
                            "--input",
                            "<single-platform-oci-layout>",
                            "--platform",
                            platform,
                            "--format",
                            "json",
                            "--exit-code",
                            "0",
                            "--skip-db-update",
                        ],
                    }
                )
                if result.returncode != 0:
                    raise ScanFailure(
                        "scanner_error",
                        f"scan:{platform}",
                        f"Trivy scan for {platform} failed with exit code {result.returncode}",
                        result.stderr,
                    )
                try:
                    report = json.loads(result.stdout)
                except json.JSONDecodeError as error:
                    raise ScanFailure(
                        "scanner_error",
                        f"scan:{platform}",
                        f"Trivy did not return valid JSON for {platform}: {error}",
                        result.stderr,
                    ) from error
                if not isinstance(report, dict):
                    raise ScanFailure("scanner_error", f"scan:{platform}", f"Trivy JSON report for {platform} is not an object", result.stderr)

                resolved_identity = resolved_image_identity(report, platform, platform_entry["configDigest"])
                platform_entry["resolvedImage"] = resolved_identity
                report["ControllerScan"] = {
                    "requestedPlatform": platform,
                    "resolvedPlatform": {
                        key: resolved_identity[key]
                        for key in ("os", "architecture", "variant")
                        if resolved_identity.get(key) is not None
                    },
                    "manifestDigest": platform_entry["manifestDigest"],
                    "configDigest": platform_entry["configDigest"],
                    "imageID": resolved_identity["imageID"],
                }
                write_json(output_dir / report_name, report)
                counts = finding_counts(report)
                threshold_findings = {severity: counts.get(severity, 0) for severity in POLICY_SEVERITIES}
                threshold_findings = {severity: count for severity, count in threshold_findings.items() if count}
                policy_exceeded = policy_exceeded or bool(threshold_findings)
                platform_entry.update(
                    {
                        "status": "policy_failed" if threshold_findings else "passed",
                        "reportSha256": sha256_file(output_dir / report_name),
                        "findingCounts": counts,
                        "policyFindings": threshold_findings,
                    }
                )
                if result.stderr.strip():
                    platform_entry["stderr"] = result.stderr[-16_384:]

            amd64_id = metadata["platforms"]["linux/amd64"]["resolvedImage"]["imageID"]
            arm64_id = metadata["platforms"]["linux/arm64"]["resolvedImage"]["imageID"]
            amd64_manifest = metadata["platforms"]["linux/amd64"]["manifestDigest"]
            arm64_manifest = metadata["platforms"]["linux/arm64"]["manifestDigest"]
            if amd64_id == arm64_id or amd64_manifest == arm64_manifest:
                raise ScanFailure(
                    "scanner_error",
                    "platform_identity",
                    "the two platform scans did not resolve distinct image and manifest identities",
                )

        metadata["status"] = "policy_failed" if policy_exceeded else "passed"
        metadata["finishedAtUTC"] = utc_now()
        write_json(output_dir / "metadata.json", metadata)
        if policy_exceeded:
            print(f"image scan completed: HIGH/CRITICAL threshold exceeded; reports: {output_dir}", file=sys.stderr)
            return 1
        print(f"image scan passed: both platforms are below the HIGH/CRITICAL threshold; reports: {output_dir}", file=sys.stderr)
        return 0
    except ScanFailure as failure:
        try:
            write_failure_metadata(output_dir, metadata, failure)
        except OSError as write_error:
            print(f"image scan failed ({failure.kind}) and metadata could not be written: {write_error}", file=sys.stderr)
            return 2
        print(f"image scan {failure.kind} at {failure.stage}: {failure}", file=sys.stderr)
        return 2
    except (OSError, ValueError, tarfile.TarError, subprocess.SubprocessError) as error:
        failure = ScanFailure("scanner_error", "workflow", str(error))
        try:
            write_failure_metadata(output_dir, metadata, failure)
        except OSError as write_error:
            print(f"image scan failed and metadata could not be written: {write_error}", file=sys.stderr)
            return 2
        print(f"image scan scanner_error at workflow: {failure}", file=sys.stderr)
        return 2


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive", required=True, type=pathlib.Path, help="multi-architecture OCI archive from make image-oci")
    parser.add_argument("--output-dir", required=True, type=pathlib.Path, help="directory for amd64.json, arm64.json, and metadata.json")
    parser.add_argument("--trivy", default="trivy", help="Trivy executable (default: trivy on PATH)")
    args = parser.parse_args(argv)
    return perform_scan(args.archive, args.output_dir, args.trivy)


if __name__ == "__main__":
    sys.exit(main())
