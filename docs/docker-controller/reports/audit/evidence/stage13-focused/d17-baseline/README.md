# D17 synthetic clock baseline evidence

This evidence is from disposable VM 114 only. It records read-only kernel
status and maxerror/esterror observations, plus the outcome of the previously
authorized one-shot status baseline attempt. It is not evidence of genuine
NTP synchronization.

The 21 one-second `adjtimex` samples in `kernel-maxerror-samples.jsonl` span
about 20 seconds. Every sample returned TIME_ERROR/state 5, status `0x40`
(`STA_UNSYNC`), `maxerror=16000000` microseconds and
`esterror=16000000` microseconds. The earlier one-shot ADJ_STATUS-only attempt
briefly returned TIME_OK/status zero, but STA_UNSYNC had reappeared by the
later read. No wall-clock, frequency, offset, host-clock or VM 111 change was
made.

Linux 6.12 source review found `NTP_PHASE_LIMIT=16000000` microseconds and
`MAXFREQ=500000` nanoseconds per second, which is 500 microseconds per second.
Kernel maxerror growth can therefore reassert STA_UNSYNC when the limit is
crossed; ADJ_STATUS alone does not reset maxerror. The owner subsequently
approved a single ADJ_MAXERROR=0 plus the existing one-time status clear for
D1, and a separate bounded ADJ_MAXERROR-only keeper for D3. D1 used the
one-shot baseline and passed the `STA_UNSYNC` suppression/restoration/current-
output criterion on the exact RC3 image; see report 32. D3 remains unrun. The
supporting helpers are test-only, outside the RC3 image.

The sampler uses zero-mode `adjtimex` queries only. It did not alter clock
state. The sample file's hash is recorded in this directory's `SHA256SUMS`.
