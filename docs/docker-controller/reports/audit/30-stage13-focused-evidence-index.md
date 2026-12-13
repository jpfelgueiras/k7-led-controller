# Stage 13 focused evidence index

**Status:** Stage 13 software validation stopped at a failed prerequisite. This index distinguishes performed preflight actions from unperformed validation.

## Baseline and retained artifact

- Runtime source candidate: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- Stage 12 documentation/evidence commit: `0b94e3cbc3930697e7851f8a727b033dca3b6e09`; Stage 13 planning commit: `5973912` (see repository history).
- Retained RC3 OCI archive: `/home/k7dev/k7-controller/artifacts/k7-controller-11.2.0-rc3.oci`; SHA-256 `3a5983154121ffe50b6b757d08d5fc41a47b6993cdbb1ff83e9d23ad19378b63`.
- The archive hash was read-only verified in VM 114. Docker image/container inventories were empty before rollback. No image was loaded, no container was created or run, and the archive was not modified.

## VM 114 preflight evidence

Evidence: `evidence/stage13-focused/d1-preflight/`.

- `environment-observations.md` records VM identity, Debian/kernel, guest networking, Proxmox isolation, host/guest clock observations and snapshot state.
- `archive-identity.txt`, `docker-image-list.txt` and `docker-container-list.txt` record artifact identity and empty runtime inventories.
- `kernel-status.jsonl` contains two read-only zero-mode helper queries. Both returned state 5/status 0x40 (`TIME_ERROR`/`STA_UNSYNC`); guest NTP was disabled and the guest had no default route.
- `rollback-and-postrestore.txt` records stopping VM 114, restoring `baseline-isolated`, restarting it and checking that the helper was absent, Docker images remained empty, the guest had no default route and the RC3 archive hash was unchanged.
- `SHA256SUMS` and `SHA256SUMS.sidecar` cover the directory's evidence. The checksums were verified before snapshot restoration.
- The Stage 13 focused evidence-root manifest also verifies, including the nested manifests; its SHA-256 is `6c46717cb548af34690847be3ed7ede204aa71a21dbc7a60cb2bbefcaa8505b6`. The root sidecar hash is `89a5e7e70fbf076be8a0aae23bacc57b269bdad3dc704250f310aadb08fcf354`.

## Resulting reports

- `28-stage13-c35-preflight-report.md`: D1 stopped at the valid-kernel-clock precondition. No C-35 fault was injected; RC3 did not run. D17 is required before any synchronization method or alternative disposition.
- `29-stage13-d3-blocked-report.md`: D3 was not run because scheduled output cannot be evaluated with `STA_UNSYNC`. No simulator namespace, route, firewall rule or command was created.
- These are blocked/preflight reports, not successful C-35 or nonzero-recovery validation reports. They do not close either criterion.

## Prepared harness identities

The helper and scripts are support tooling outside the production controller tree. They were reviewed or statically inspected; the helper binary was cross-compiled but not run in fault mode. Hashes below identify the prepared files and are not runtime-image identities.

| File | SHA-256 |
|---|---|
| `stage13-support/c35-clock-status-helper.go` | `4cb5dd95db6fb1bf55eeddebe280fd50549d419c203b7af2cb9b6d9806f23291` |
| Prepared static AMD64 helper binary (not committed) | `7a76aa4e041e3a79cda12e88e073ad8b8728488cf5f2c694a95286c974973d5b` |
| `stage13-support/run-c35-hold.sh` | `9e02f299fbc68527af4ca37e3c79cda12db961ac797f51e99fbb505eae7e040d` |
| `stage13-support/d3-netns.sh` | `70e3c995b74e200f3c36705759a15e03180d43c5e2cda5760a19431d5a36ecb4` |
| `stage13-support/nonzero-k7-simulator.py` | `a656eb40275584eee9a26038d5fc3e693fa90c111a56bf84e7896a52968efa48` |
| `stage13-support/make-simulator-snapshot.py` | `d9b6d37d42a1935a206fb98ecb6a7f0c3aaa8271e4c7f3e2f454b2763edc66a1` |
| `stage13-support/read-controller-status.py` | `530fb7260f37082dac1bc3bdb151e43bb7c24f4a66954e57cb0c2254297c13d1` |
| `stage13-support/read-only-k7-probe.py` | `d998b34e664a161f0361321523dfc6a688135abd662e4e21a50bc185b476bc97` |

These hashes identify the current prepared files at audit time. Recompute and verify them before any later use. The VM hostname guard in both `run-c35-hold.sh` and `d3-netns.sh` matches the verified guest hostname `k7-controller-validation`.

The support-source manifest and sidecar both verified. Their SHA-256 values are `3c7acc20267db0072325423bf4c6ccdc7bb7a260d0da78caf7f05239a271f19b` and `ab10e50e1a50c47bfb00d6ba22e6e5b515435f15601a2e28145796247c517417`, respectively.

## Independent source review and physical preparation

- `27-stage13-safety-controls-source-review.md` records the narrow RC3 source review of Preview, generation ownership, model mismatch, clock invalidation, reconnect reconciliation and truthful ACK reporting. It was a source review only; no tests or runtime behavior were repeated.
- `31-stage13-layered-physical-validation-proposal.md` is a proposal only. It classifies read-only A0, bounded A1 and A2 as possible installed-lamp phases under separate owner approval; higher-risk reset, power-cycle, persistent-write, high-output and UV tests remain isolated/deferred. It does not amend Gate A's current criteria.
- `26-stage13-k7pro-v4-preparation-checklist.md` distinguishes generic source facts from still-unconfirmed V4 serial, revision, firmware, physical channel map and recovery behavior.

No physical lamp, AP, stocked aquarium, existing controller VM or Proxmox infrastructure was contacted or changed by validation. No host/guest clock value was manipulated. Gates A–E remain NO-GO.
