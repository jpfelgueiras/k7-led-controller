# Supervised physical validation procedure

This procedure is for the exact reviewed release-candidate image on one explicitly approved lamp. It is not authorization to deploy or send commands. Obtain separate owner approval first. Record the image digest, CPU architecture, controller version, lamp model and firmware before starting. Keep a person at the lamp for the entire check and retain a backup of the current lamp schedule and manual registers.

## Preserve the current RC7 installation

Before any approved cutover, record the RC7 image digest, source revision, Compose and environment file paths, secret-file paths, persistent data path, UID/GID and directory mode. After a supervised guarded restore has verified native Auto and the full physical schedule/manual readback, stop RC7 and make a cold copy of its complete data directory; record and verify a checksum. Keep the original RC7 data directory, image digest and configuration untouched.

Run the candidate against a separate copy of the RC7 data in a separate data directory. Never let it migrate or write the original RC7 directory. Do not run both controllers against the same lamp. If rollback is needed, first confirm the lamp is in verified native Auto; stop the candidate, then restart the pinned RC7 image with its original configuration and original data directory. If physical mode or schedule differs from the recorded state, stop and follow the supervised guarded-restoration procedure rather than issuing repeated writes.

## Checks

1. With the lamp already in native Auto, start the controller in native-first mode. Confirm startup and repeated `READ_ALL` observations do not change lamp mode, schedule rows or manual registers.
2. Compare the full 24-row physical schedule and six manual registers with the pre-test record. Stop if the model, schedule, mode, or clock trust is unexpected.
3. Enable controller-managed output only after the UI warning and explicit operator approval. Run one supervised Siesta operation with a 25% reduction for no more than 30 seconds, matching the prior brief supervised check. Observe the lamp, stop Siesta, and confirm schedule rows remain unchanged. Do not add Feed/Maintenance, Lunar activation or Smooth Ramp to this focused check.
4. Return to native operation using the guarded restore panel. Review the saved target and fresh physical read, explicitly confirm the UTC clock write, and allow at most the single guarded `ALL_SET`. Verify Auto mode, every original schedule row, every manual register and cleared pending state by fresh readback.
5. Do not use container shutdown as a restoration test or mechanism. This candidate does not restore Auto on SIGTERM. Stop the container only after the guarded physical readback confirms native Auto.

If readback is incomplete or differs from the target, leave the controller available, keep the pending state visible, do not repeat an uncertain write, and stop the test for owner review. Do not run unrelated effects or multi-day observations as part of this focused procedure. Physical Wi-Fi recovery, other models/firmware and unattended operation remain separate, unverified questions.
