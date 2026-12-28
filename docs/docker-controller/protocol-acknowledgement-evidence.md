# K7 protocol acknowledgement evidence

## Scope and conclusion

This note records what the checked-in source and fixtures establish about a controller command reaching a K7 lamp. The K7 lamp firmware is closed, and this repository does not include raw packet captures or a manufacturer protocol specification. The checked-in `arduino/src/K7Lamp.cpp` is this project's controller-side client; its comments and receive behavior describe what the client does, not what the lamp guarantees.

A local static analysis of the official Android app v2.0.3 was also reviewed. Only a behavioral summary is recorded here; the APK and decompiled source remain outside this repository.

**Conclusion:** the repository and the reviewed app client do not establish protocol-level acknowledgement semantics for any mutating command. The official app client writes ordinary commands without waiting for or correlating a response to that write. This describes the app client; it does not prove that the lamp firmware never emits an ACK. A successful TCP write, a short response drain, or a later `READ_ALL` result must not be reported as an ACK. A complete `READ_ALL` is a fresh report of the fields in its response and can be compared with a requested configuration; it is not proof that a preceding command was acknowledged, that the values are physically applied, or that the lamp emits a particular amount of light.

## Evidence classes

| Evidence | What it establishes | What it does not establish | Confidence |
| --- | --- | --- | --- |
| Request bytes in `arduino/src/K7Lamp.cpp`, `pc-bridge/internal/k7tcp/client.go`, and `docker-controller/internal/transport/protocol.go` | The clients construct frames beginning `AA A5`, include a command and payload, and end with `BB`. The source maps `0x1003` through `0x1008` to clock, mode, manual, preview, schedule write and state read operations. | That the lamp accepted, applied, stored, or physically enacted a request. | High for repository client behavior; none for lamp-side outcome. |
| TCP write success in the Go transports | The local TCP stack accepted the supplied bytes for transmission. | Peer receipt, frame validity, command acceptance, application, or physical output. | High for the narrow transport meaning. |
| Generic response drain in the controller clients | Some clients wait briefly and may consume bytes after selected commands. The Arduino client calls `_recvAck()` for clock, mode, manual and schedule writes; the Go PC Bridge drains up to 32 bytes for the same set. The Linux Docker transport reads and discards at most one chunk for drained commands. | A response's identity, structure, success meaning, or relationship to a particular command. The code does not validate or decode these bytes as an ACK. | High for client behavior; unknown for response meaning. |
| `READ_ALL` response parsing | A response with the expected framing and fields can be parsed as manual channel registers, up to 24 schedule rows, mode and model/name. The decoder rejects malformed or incomplete state. | That a preceding write was acknowledged, that a register corresponds to optical output, or that the observed state is stable across a lamp's internal transitions. | High for parser behavior; unverified for lamp semantics. |
| Shared protocol vectors and loopback simulator | Deterministic source-derived request/response layouts and parser behavior can be regression-tested. The simulator models timeout, fragmentation and malformed state cases. | Captured wire behavior or ACK behavior of physical hardware. The vector file explicitly says its bytes are not hardware captures; simulator comments say its response layouts mirror decoder offsets, not verified ACKs. | High for test behavior; none as physical protocol evidence. |
| Official Android app v2.0.3 static analysis (`ConnectThread.sendData()` and `ConnectThread.run()`) | `sendData()` writes request bytes and queues only exact `READ_ALL` requests. The receive path ignores the model echo and handles a long `AB AA` chunk as state only while a read is pending. No write-command correlation or success/failure status check was found in this app client. | Whether lamp firmware emits an ACK that the app ignores, or whether the lamp accepted, stored, or physically applied a write. This is one app version. | Medium for the app client behavior; none for firmware semantics. |
| Supervised physical evidence summarized in `known-limitations.md` | One identified K7 Pro IV unit completed limited observed operations, including schedule read/write and guarded Auto restoration. Matching post-operation readback was observed for those specific checks. | A general ACK contract, optical output measurement, other models/firmware, or behavior during all failures. The same document says ACK semantics and whether readback proves application remain unverified. | Limited to those observations; low for generalization. |

## Command-by-command assessment

| Command | Client-side behavior in this repository | Evidence about lamp acknowledgement |
| --- | --- | --- |
| `0x1003` sync time | Sends three UTC time bytes. Arduino and PC Bridge perform a short generic drain; Docker's `SyncClock` uses the drained send path. | No decoded or verified ACK. A successful call means the client completed its configured transport path, not that the lamp clock changed. |
| `0x1004` set mode | Sends one mode byte. Arduino and PC Bridge perform a short generic drain; Docker uses the drained send path. | No decoded or verified ACK. Confirm mode only through a later `READ_ALL` mode field, which is readback evidence rather than ACK evidence. |
| `0x1005` set manual | Sends six channel values. Arduino and PC Bridge perform a short generic drain; Docker uses the drained send path. | No decoded or verified ACK. `READ_ALL` returns manual register values but does not measure emitted light. |
| `0x1006` preview | Sends six channel values. The Arduino and PC Bridge clients do not wait for an ACK; Docker uses the undrained send path. | No acknowledgement evidence. A successful local write is only transmission evidence. |
| `0x1007` push schedule | Sends manual values, 24 schedule rows, mode and UTC time. Client code waits briefly for generic bytes; the Docker transport deliberately avoids retries because a schedule write may persist state. | No decoded or verified ACK. A matching later schedule/mode/manual `READ_ALL` is configuration readback only. Lamp persistence and write completion semantics remain unverified. |
| `0x1008` read state | Requests state and parses a structured response, including a model/name prefix in the source-defined layout. The code does not assign command meaning to response bytes 2–3. | A valid state response confirms that response bytes were received and parsed. It is not a generic ACK and does not establish optical output. |

The `READ_ALL` decoder's accepted fields are not a full hardware identity record: it infers Mini or Pro from the returned name and exposes no firmware version or hardware revision. Therefore source and parser evidence cannot distinguish ACK behavior by firmware or revision.

## Terms to keep separate

1. **TCP transmission:** the local write call completed without a transport error. This says nothing about peer processing.
2. **Response receipt:** bytes arrived on the TCP stream. Unless a response is framed, decoded and semantically tied to a request, this remains only receipt evidence.
3. **Echo:** bytes resembling a model name or request are not an ACK unless a documented, validated protocol contract gives them that meaning. Current response bytes 2–3 are explicitly treated as opaque by the decoders.
4. **Protocol acknowledgement:** a response whose format and success/failure meaning are known, validated for the command, and tied to the request. No such contract is established in the checked-in evidence.
5. **Configuration readback:** a later `READ_ALL` reports values matching a requested configuration. This supports a statement about the returned registers at that read time, not about ACK semantics or physical light output.
6. **Physical application:** independent evidence that the lamp entered the requested mode or emitted the requested light. Optical output needs an appropriate measurement; the repository's listed physical checks did not include PAR/lux measurement.

## Status and implementation implications

The Linux controller correctly keeps these concepts separate in `internal/contracts/contracts.go`, `internal/app/app.go`, and the `/api/controller/status` validation in `internal/api/server.go`: transport success does not populate acknowledged output, and actual output remains unknown without proven evidence. Keep `acknowledgements_verified` false and do not promote generic drains or successful writes to acknowledged values.

For schedule restoration, the app performs pre-write and post-write `READ_ALL` comparisons and clears pending state only after the reported mode, schedule and manual registers match. That is a guarded readback workflow, not an ACK protocol. It is useful evidence of configuration state for the particular read, and still does not establish physical brightness.

## What remains unknown and how to close it

- No raw packet-capture files were found in the inspected local research directories. Existing APK analysis is static and cannot establish lamp-side response semantics.
- Obtain and cite an authoritative protocol specification or independently reviewable captures for each command and response, without publishing proprietary app binaries, decompiled proprietary code, credentials or private artifacts.
- Identify exact lamp model, hardware revision and firmware for every physical observation. The current response exposes a model/name but not firmware.
- If a physical command validation is desired, first obtain separate approval and define the safe bench, operation, limits, independent measurement, recovery plan and evidence to retain. No physical activity is authorized by this research note.
- Determine separately whether any command response is explicit ACK/NACK, whether `READ_ALL` is a reliable register readback after each write, and whether register readback correlates with actual light output. Keep conclusions scoped to tested commands and exact firmware.

Until that evidence exists, expose attempted transport status and readback results with their timestamps and semantics, and label lamp output as unknown unless it has been independently measured.
