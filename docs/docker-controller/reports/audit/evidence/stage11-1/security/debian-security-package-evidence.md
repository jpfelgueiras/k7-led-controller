# Debian trixie-security package evidence

Fetched over HTTPS from the official Debian security repository on 2026-12-12. The Dockerfile pins the package versions so a missing package fails the build. The exact final OCI images have not yet been built or scanned with these changes. Package-index hashes below identify the downloaded index bytes; local GPG verification was not performed. During the Linux image build, `apt-get` will verify the configured repository metadata using the base image trust configuration.

## amd64

- URL: `https://deb.debian.org/debian-security/dists/trixie-security/main/binary-amd64/Packages.xz`
- Last-Modified header: `Sat, 12 Dec 2026 09:50:21 GMT`
- `Packages.xz` SHA-256: `cc6a6395c3d63d4f4ecdfe3a5495a14d13ab2497e943092c1cb1bcf600f106c4`

| Package | Available version |
| --- | --- |
| `libc-bin` | `2.41-12+deb13u6` |
| `libc6` | `2.41-12+deb13u6` |
| `libssl3t64` | `3.5.10-1~deb13u1` |
| `openssl-provider-legacy` | `3.5.10-1~deb13u1` |
| `libzstd1` | `1.5.7+dfsg-1+deb13u1` |

## arm64

- URL: `https://deb.debian.org/debian-security/dists/trixie-security/main/binary-arm64/Packages.xz`
- Last-Modified header: `Sat, 12 Dec 2026 09:50:26 GMT`
- `Packages.xz` SHA-256: `db1a09bbed9075816177885440627e62d9c386a6f34b7aab49f45160dfc1564b`

| Package | Available version |
| --- | --- |
| `libc-bin` | `2.41-12+deb13u6` |
| `libc6` | `2.41-12+deb13u6` |
| `libssl3t64` | `3.5.10-1~deb13u1` |
| `openssl-provider-legacy` | `3.5.10-1~deb13u1` |
| `libzstd1` | `1.5.7+dfsg-1+deb13u1` |
