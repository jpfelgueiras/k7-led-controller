# Audit Remediation 09 — Protocol Conformance

## Result

Added deterministic, source-derived protocol vectors consumed by both Go clients. The duplicated codecs were not changed or extracted. C-21's missing shared-vector coverage is addressed. The tests expose and preserve two existing client differences; they do not claim complete protocol parity.

No bytes in this corpus were captured from a physical lamp. The fixture provenance and the treatment of uninterpreted response bytes 2–3 are recorded in [k7-tcp-v1.json](../../protocol-vectors/k7-tcp-v1.json). No test assigns acknowledgement meaning to a response or to a drained TCP stream.

## Shared coverage

The same JSON file is loaded at runtime by both package tests. It contains:

- Request frame vectors for commands `0x1003` through `0x1008`, including command bytes, payload bytes, and complete framed bytes.
- A fixed timestamp with an explicit UTC conversion and the resulting sync-clock payload.
- A complete 24-row schedule, manual channels, auto mode, UTC suffix, and full `ALL_SET` bytes.
- Response frames and expected row values for 0, 1, 23, and 24 rows.
- Truncated header, truncated row, bad response magic, bad terminator, and row count above 24.

Consumers:

- Docker production functions `encodeFrame`, `encodeTime`, `encodeSchedule`, and `decodeState` are exercised by `docker-controller/internal/transport/protocol_vectors_test.go`.
- PC Bridge production `sendPacket` and `decodeState` consume the same bytes in `pc-bridge/internal/k7tcp/protocol_vectors_test.go`. Its public `PushSchedule` and `SyncTimeLocal` methods are also exercised against a loopback TCP capture for actual serialized field layout.

Both clients reject the shared malformed-response vectors. Both decode the complete response fixture's fields and rows from the same raw bytes.

## Retained client differences

| Area | Docker controller | PC Bridge | Evidence and scope |
|---|---|---|---|
| Time serialization | Converts the supplied `time.Time` to UTC for sync and schedule commands. | `SyncTimeLocal` and `PushSchedule` serialize `time.Now()` local wall-clock fields. This legacy behavior is retained. | `arduino/src/K7Lamp.cpp` uses `gmtime`; Docker's `encodeTime` and `encodeSchedule` use `.UTC()`; PC Bridge's `client.go` reads `time.Now().Hour/Minute/Second`. The common fixed UTC vector tests the Docker conversion and the common packet writer. A non-UTC test location confirms the PC public methods keep local fields. This is a known conformance difference, not a verified lamp requirement. |
| Incomplete read | Counts 0, 1, and 23 return an error wrapping `contracts.ErrIncompleteSchedule`; no partial snapshot escapes. Count 24 succeeds. | Counts 0, 1, and 23 return `Valid: true` and preserve the rows present in the response; count 24 also succeeds. | Both consumers use the same response fixtures. This legacy PC decoder behavior was not changed. The Docker incomplete-read contract remains enforced at its decoder boundary. |
| Decoder strictness | Validates bounded frame length, response magic/terminator, channel values, row time range/order, model name, and a complete 24-row schedule. | Validates minimum length, response magic/terminator, row-count bound, and sufficient bytes for the reported rows. It accepts incomplete row counts and does not apply the Docker row/channel/model checks. | Source-backed expectations are explicit in each consumer test. The tests do not represent the two decoders as behaviorally identical. |
| Connection/read/write timeouts | Defaults: 500 ms connect, 5 s state read, 2 s write. A 150 ms control response drain is bounded and does not establish ACK. | Default `Timeout` is 500 ms for connect. `ReadAll` performs the legacy 1 s preliminary receive and 5 s response drain; control drain is 150 ms. `sendPacket` has no write deadline. | Values come from each client's production defaults and call sites. |
| Retry | Default two attempts, capped at five, with exponential backoff; the persistent `ALL_SET` schedule command is single-attempt. Control-write completion and response draining are not interpreted as ACKs. | No retry loop; each method opens one connection and writes once. | `docker-controller/internal/transport/transport.go` and `pc-bridge/internal/k7tcp/client.go`. |

The response decoders skip response bytes 2–3. The fixture leaves them zero and a consumer assertion changes them to `12 34`; acceptance confirms only that the current decoders ignore them. No command or acknowledgement semantics are assigned to those bytes.

## Negative mutation checks

Temporarily changing the shared sync command expectation from `10 03` to `10 09` caused both targeted test packages to fail at the production-command comparison:

```text
docker-controller: production command = 10 03, vector command = 10 09
pc-bridge:         production command = 10 03, vector command = 10 09
```

Temporarily changing the shared sync-time payload's UTC seconds from `03` to `04` caused both packages to fail the expected-frame byte comparison:

```text
docker-controller: frame = aa a5 10 03 13 20 04 bb, want shared bytes aa a5 10 03 13 20 03 bb
pc-bridge:         frame = aa a5 10 03 13 20 04 bb, want shared bytes aa a5 10 03 13 20 03 bb
```

The fixture was restored before the full suites. These checks show that command-byte and fixed UTC expectation drift is observable in both consumers; they do not prove PC Bridge converts its live local time to UTC.

## Validation

`gofmt -w` completed for both added Go test files. Full test output:

```text
$ go -C docker-controller test -count=1 ./...
ok  	github.com/bitbarista/k7-led-controller/docker-controller/cmd/k7-controller	1.753s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/api	0.072s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/app	11.752s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/automation	0.065s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/config	0.079s
?   	github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts	[no test files]
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/domain	0.060s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence	0.081s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/transport	0.220s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/consumers	0.091s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/parity	0.065s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator	0.136s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/testsupport	0.047s

$ go -C docker-controller test -race -count=1 ./...
ok  	github.com/bitbarista/k7-led-controller/docker-controller/cmd/k7-controller	3.634s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/api	1.142s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/app	12.910s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/automation	1.108s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/config	1.108s
?   	github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts	[no test files]
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/domain	1.107s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence	1.139s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/internal/transport	1.347s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/consumers	1.154s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/parity	1.100s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator	1.167s
ok  	github.com/bitbarista/k7-led-controller/docker-controller/tests/testsupport	1.089s

$ go -C docker-controller vet ./...
exit 0; no output

$ go -C docker-controller build ./...
exit 0; no output

$ go -C pc-bridge test -count=1 ./...
?   	github.com/bitbarista/k7-led-controller/pc-bridge/cmd/k7-bridge	[no test files]
ok  	github.com/bitbarista/k7-led-controller/pc-bridge/internal/bridge	0.087s
ok  	github.com/bitbarista/k7-led-controller/pc-bridge/internal/k7tcp	0.104s

$ go -C pc-bridge test -race -count=1 ./...
?   	github.com/bitbarista/k7-led-controller/pc-bridge/cmd/k7-bridge	[no test files]
ok  	github.com/bitbarista/k7-led-controller/pc-bridge/internal/bridge	1.117s
ok  	github.com/bitbarista/k7-led-controller/pc-bridge/internal/k7tcp	1.216s

$ go -C pc-bridge vet ./...
internal/k7tcp/client.go:168:22: address format "%s:%d" does not work with IPv6 (passed to net.Dial at L169)
exit 1

$ go -C pc-bridge build ./...
exit 0; no output (ran separately after the vet failure)
```

PC Bridge vet reports an existing warning in the production `client.go` at line 168. That file is outside this task's ownership and was not changed. No source production changes, firmware changes, hardware calls, or acknowledgement claims were made.

## Findings status

- **C-21 vector coverage:** closed by shared deterministic fixtures and consumer tests in both modules.
- **Known differences:** PC Bridge local-time encoding and partial-read acceptance are now covered and documented; they remain differences and are not represented as full protocol parity.
- **Open environment/hardware evidence:** no physical protocol capture, lamp behavior, or acknowledgement meaning is established by these tests.
