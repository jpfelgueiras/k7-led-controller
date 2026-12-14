# RC6 reboot, TLS and monitoring validation

Date: 2026-12-14
Branch: `stage11-2-distroless-prototype`
Runtime: RC6 revision `07769f2949dac4f04552c5cac5dd2e9349fed45b`

## TLS

The expiring self-signed leaf was replaced using the existing Proxmox Cluster Manager CA; no new CA service was introduced. The CA private key remains on Proxmox at `/etc/pve/priv/pve-root-ca.key` and was not copied. The public CA fingerprint is `78:1C:70:32:3E:16:91:6C:D8:1A:C4:BF:EC:68:0A:5C:BC:AC:BC:BF:45:AF:02:6C:57:1D:4F:BF:99:CA:DD:08`, valid through 2036-11-15.

The controller leaf is valid through 2027-12-14, has IP SAN `192.168.1.82` and server-auth EKU. RC6 serves the full chain and its health check continues to validate TLS. The verified CA was marked trusted for SSL in the macOS login keychain after owner authorization; direct macOS `curl` validation returned HTTP 200. No TLS validation bypass was used.

Renew by 2027-11-14. Generate the next private key and CSR on VM 111 with SAN `IP:192.168.1.82` and EKU `serverAuth`; have the CSR signed with the existing PVE CA on the Proxmox host. Keep the CA key on Proxmox. Verify the leaf against the PVE CA, including SAN and EKU, then install the leaf plus CA chain as `/etc/k7-controller/secrets/tls.crt` and the matching key as `/etc/k7-controller/secrets/tls.key`, owned by UID/GID 10001 with mode 0400. Restart RC6 and verify HTTPS health before retiring the previous pair. The host monitor raises `tls-renewal` when the leaf is within 30 days of expiry.

## Controlled reboot

The guest boot ID changed after the authorized reboot. On return, the existing NetworkManager `k7-lamp` profile autoconnected without manual credential entry. Wi-Fi reached the lamp at `192.168.4.2/24`; the lamp route used `wlp1s0`, while the Ethernet default route remained via `192.168.1.1` on `eth0`.

Docker started RC6 automatically. The pinned image revision was unchanged; `k7-controller` was running and healthy with `unless-stopped`. Authenticated liveness and readiness checks returned 200. RC6 and RC5 persistent-data checksum manifests matched their pre-reboot copies. RC5 image and data remain preserved for rollback.

After reboot, the read-only schedule endpoint reported the physical and saved schedules match, with `schedule_known=true`, 24 rows in each and identical digest `3d393c46232a53fd1596f45806237328e31f1cbedbb155348aec5f481e242989`. The post-reboot monitor also reported native policy, intended and physical Auto, and a connected lamp. Six manual registers were present in the schedule readback.

The boot capture `/var/lib/k7-controller/ops-monitor/boot-20261214T143021Z.pcap` contains 33 packets, zero kernel drops, and three complete outbound command frames. All three are `READ_STATE` (`0x1008`); there are no lighting, schedule, mode or clock writes, unknown commands, or incomplete frames. Its SHA-256 is `0de1b037ccbada3676f84828004064074d4aaf32755b214f9de5a78dfbf8b03d`.

## 72-hour monitoring

The read-only systemd monitor is enabled and running on VM 111. It checks every five minutes and writes JSONL to `/var/lib/k7-controller/ops-monitor/checks.jsonl`; failures also go to the system journal under `k7-controller-ops`. It checks TLS-verified health, native/Auto state, container health and restart policy, Wi-Fi association/IP, and both routes. The bounded window ends at `2026-12-17T14:28:46Z`. At the latest check (`2026-12-14T14:40:31Z`), all checks passed, including TLS expiry margin.

The boot capture unit is enabled for future boots and now delegates its 180-second window to `timeout --preserve-status --signal=INT`; `systemd-analyze verify` passed. The captured reboot used the earlier runtime-limit unit, so systemd marked that run timed out even though `tcpdump` exited successfully and the capture completed with no drops. No lamp power cycle or physical lighting, schedule, mode or clock write was performed.

## Readiness

The controlled-reboot and initial native-first recovery checks passed. The 72-hour operational validation is still in progress; unattended operational readiness is not established until that window completes and its results are reviewed. C-35 remains accepted for native-first validation only; its limits for controller-managed modes remain documented.
