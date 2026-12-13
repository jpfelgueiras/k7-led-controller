#!/usr/bin/env python3
"""Read-only verification of the retained Stage 11.2 OCI archive."""

import hashlib
import json
import tarfile

ARCHIVE = "/home/k7dev/k7-controller/artifacts/k7-controller-11.2.0-rc3.oci"
EXPECTED_ARCHIVE = "3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63"
EXPECTED_MANIFEST = "2f484f4147c046c5a4fde697aaab2aa5a900d963b31944e260a31cb4383414b9"
EXPECTED_CONFIG = "f507ddf085bcf6035231ab19ee58c2e566f9c965cd217a3e7f2eef9b1cbf46bf"


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def read_member(archive, name):
    member = archive.extractfile(name)
    if member is None:
        raise SystemExit(f"missing OCI member: {name}")
    return member.read()


with tarfile.open(ARCHIVE, "r:*") as archive:
    index = read_member(archive, "index.json")
    if sha256(index) != "ab626f7ae3e0608a9deb70d7d717d6ec96a44ea3ee1ee8ec1775f7fcdeefebd9":
        raise SystemExit("raw index.json digest mismatch")
    archive_digest = hashlib.sha256()
    with open(ARCHIVE, "rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            archive_digest.update(chunk)
    if archive_digest.hexdigest() != EXPECTED_ARCHIVE:
        raise SystemExit("OCI archive digest mismatch")

    manifest_path = f"blobs/sha256/{EXPECTED_MANIFEST}"
    manifest_bytes = read_member(archive, manifest_path)
    if sha256(manifest_bytes) != EXPECTED_MANIFEST:
        raise SystemExit("AMD64 manifest digest mismatch")
    manifest = json.loads(manifest_bytes)
    config_digest = manifest["config"]["digest"].removeprefix("sha256:")
    if config_digest != EXPECTED_CONFIG:
        raise SystemExit("AMD64 config descriptor mismatch")
    config_bytes = read_member(archive, f"blobs/sha256/{config_digest}")
    if sha256(config_bytes) != EXPECTED_CONFIG:
        raise SystemExit("AMD64 config blob digest mismatch")
    config = json.loads(config_bytes)
    if (config.get("os"), config.get("architecture")) != ("linux", "amd64"):
        raise SystemExit("AMD64 platform mismatch")
    if config.get("config", {}).get("User") != "10001:10001":
        raise SystemExit("image user mismatch")
    print(json.dumps({
        "archive_sha256": archive_digest.hexdigest(),
        "index_json_sha256": sha256(index),
        "amd64_manifest_sha256": sha256(manifest_bytes),
        "amd64_config_sha256": sha256(config_bytes),
        "os": config["os"],
        "architecture": config["architecture"],
        "user": config["config"]["User"],
        "entrypoint": config["config"].get("Entrypoint"),
    }, indent=2, sort_keys=True))
