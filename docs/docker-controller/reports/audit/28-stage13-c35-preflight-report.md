# Stage 13 — C-35 exact-RC3 preflight report

**Date:** 2026-12-13
**Result:** **BLOCKED BEFORE FAULT INJECTION — valid starting state absent**
**Candidate:** RC3 source e801e7317f529deeb7a394838575a44f3ba3fa4f; retained archive SHA-256 3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63
**Scope:** D1/D14 read-only environment and kernel-status preflight only. No fault was injected; the controller was not loaded or executed.

## Result

The approved procedure requires a valid kernel clock state before creating an actual valid-to-invalid STA_UNSYNC transition. Two zero-mode adjtimex reads in guest 114 returned kernel state **5 (TIME_ERROR)** and status **0x40 (STA_UNSYNC)**. The guest also reported NTP=no and NTPSynchronized=no, and systemd-timesyncd was disabled. The guest had no default route.

The displayed guest UTC time was within approximately two seconds of the reference clock reading. This does not satisfy the kernel synchronization precondition: the project instructions explicitly prohibit inferring validity from the displayed date alone. Clearing STA_UNSYNC directly or manipulating the wall clock, frequency or offset would violate the approved D1 limits.

The helper's first read-only execution attempt from /run was denied because /run is mounted noexec. Read-only mount inspection showed /opt on the executable ext4 root filesystem. The same reviewed helper binary was moved to /opt/k7-stage13, where its SHA-256 was verified and the read-only query succeeded. It was never run with a clock capability. The exact RC3 archive hash matched, and Docker image/container listings were empty.

## Environment and rollback

Proxmox/guest isolation checks passed: VM 114, Debian 13, kernel 6.12.121+deb13-amd64, isolated vmbr7, no default route, no physical Wi-Fi or PCI/USB passthrough, forwarding disabled, and no physical lamp route. Snapshot baseline-isolated was current.

After local evidence was written and checksum-verified, the authorized shutdown/rollback/start sequence restored the clean snapshot. Post-restore checks confirmed the guest was running, the helper path was absent, Docker had no images, no IPv4 default route existed, and the RC3 archive checksum remained exact. See evidence/stage13-focused/d1-preflight/.

## Classification

This is a **precondition failure**, not evidence that the controller mishandles C-35. No RC3 code ran, no command was sent to a simulator or lamp, and the software's response to a real kernel transition remains untested. The cause established at this level is that this isolated guest begins unsynchronized with no active time service. The mechanism that initially set the guest clock and whether another legitimate, isolated time source can establish a valid kernel state remain unverified.

## Required next decision

The existing D1 authorization prohibits wall-clock, frequency and offset changes. Under that limit, a valid synchronized kernel starting state cannot be established from the present guest status. Do not clear the status flag manually, enable a network route, add clock capabilities to the controller, or infer validity from time display.

To resume D1, the owner must either:

1. authorize a specific **guest-114-only** legitimate synchronization method and its source/limits, explicitly amending the current no-clock-manipulation restriction for the preflight synchronization step; execution may continue only if a read-only helper then reports TIME_OK with STA_UNSYNC clear, or
2. keep D1 blocked and provide a separately approved alternative evidence/risk disposition.

Any approved synchronization attempt that does not produce the required kernel state ends the operation. Do not try another method without separate authorization. D3 also remains blocked because scheduled output cannot be meaningfully evaluated while the guest kernel is unsynchronized.

## Evidence integrity

The raw read outputs, archive identity, image/container listings, environment observations, and post-rollback checks are in evidence/stage13-focused/d1-preflight/. Its SHA256SUMS and SHA256SUMS.sidecar both verify. The report distinguishes these new observations from historical Stage 11.1/11.2 evidence.

## Gate impact

Gate A remains **NO-GO**. C-35 is still open; D3 nonzero simulator reconciliation is still unexecuted. No risk was accepted, no acceptance criterion changed, and no physical test or gate advancement is authorized by this report.
