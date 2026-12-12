## Debian 13 status

Checked **2026-12-12 23:23:50 UTC** against the Debian Security Tracker. Each requested CVE appears in both architecture reports with an empty Trivy `FixedVersion`. The statuses below are the tracker’s current `trixie` source-package statuses, which are separate from Trivy’s database snapshot at **2026-12-12 13:08:19 UTC**.

| CVE | Runtime package(s) and version in scan | Debian 13 tracker status | First fixed version published* | Debian source |
|---|---|---|---|---|
| CVE-2025-69720 | `libtinfo6`, `ncurses-base`, `ncurses-bin` — `6.5+20250216-2` | Vulnerable; tracker notes `<no-dsa>` (minor issue) | `6.6+20251231-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2025-69720) |
| CVE-2026-119373 | `libsqlite3-0` — `3.46.1-7+deb13u2` | Vulnerable | `3.54.1-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-119373) |
| CVE-2026-119374 | `libsqlite3-0` — `3.46.1-7+deb13u2` | Vulnerable | `3.54.1-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-119374) |
| CVE-2026-119379 | `libsqlite3-0` — `3.46.1-7+deb13u2` | Vulnerable | `3.54.1-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-119379) |
| CVE-2026-16742 | `libsystemd0`, `libudev1` — `257.13-1~deb13u1` | Vulnerable; tracker notes `<no-dsa>` (minor issue) | `261.2-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-16742) |
| CVE-2026-54369 | `libacl1` — `2.3.2-2+b1` | Vulnerable | `2.4.0-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-54369) |
| CVE-2026-76642 | `bsdutils`, `libblkid1`, `liblastlog2-2`, `libmount1`, `libsmartcols1`, `libuuid1`, `util-linux` — `1:2.41.5-0+deb13u1` | Vulnerable | `2.42.3-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-76642) |
| CVE-2026-78408 | Same util-linux package set — `1:2.41.5-0+deb13u1` | Vulnerable | `2.42.4-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-78408) |
| CVE-2026-78409 | Same util-linux package set — `1:2.41.5-0+deb13u1` | Vulnerable | `2.42.3-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-78409) |
| CVE-2026-78410 | Same util-linux package set — `1:2.41.5-0+deb13u1` | Vulnerable | `2.42.3-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-78410) |
| CVE-2026-9538 | `perl-base` — `5.40.1-6+deb13u1` | Vulnerable | `5.42.3-1` (unstable) | [Debian Tracker](https://security-tracker.debian.org/tracker/CVE-2026-9538) |

\* The tracker pages list these as fixed versions outside trixie (unstable); they do **not** publish a trixie fixed version for these findings in the pages checked. “Vulnerable” reflects Debian’s tracker status for trixie, not an assessment of runtime exploitability.

**Limitations:** This is a read-only comparison of the supplied AMD64/ARM64 scan reports and Debian Security Tracker entries. It does not determine acceptance gates or recommend accepting residual findings. Trivy’s empty `FixedVersion` records its database’s view at the supplied timestamp; the tracker results above are the separately checked data.