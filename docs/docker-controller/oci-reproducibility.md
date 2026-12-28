# OCI reproducibility guarantee proposal

**Status: proposal for maintainer agreement.** This document defines candidate guarantees before recommending build-pipeline changes. It records no new build experiment and does not claim that the current pipeline meets these guarantees.

## Scope and terms

The comparison is between two independent builds from the same Git commit, using the same declared build inputs and target platforms. “Byte-for-byte” means the bytes hashed by the artifact's digest are identical. A matching image config or platform manifest does not prove that the OCI index, attestations, or exported archive match.

The current build declares `VERSION`, `SOURCE_REVISION`, `SOURCE_DATE`, and `SOURCE_DATE_EPOCH`; the Dockerfile pins BuildKit frontend and base-image digests and requests BuildKit SBOM and provenance. These choices constrain inputs but do not by themselves establish reproducibility. Issue #4 records a prior release-candidate observation: per-platform manifests and configs matched across repeated same-source builds, while the full index and archive changed. The repository does not currently retain the comparison's raw outputs, digests, or tool-version records, so that observation cannot be independently rechecked from this checkout.

## Candidate guarantees

| Artifact layer | Proposed same-source guarantee | Acceptable differences / current evidence |
| --- | --- | --- |
| Runtime executable, separately for each platform | Exact executable bytes and SHA-256, with identical version and revision output. | No byte differences. Compare the extracted executable, not only the containing image. The issue's prior observation doesn't separately report binary digests. |
| Per-platform image config | Exact config blob bytes and digest. | No byte differences, including labels, environment, user, entrypoint, and creation metadata. Prior issue evidence reports matching configs; raw digests are not retained here. |
| Per-platform image manifest | Exact manifest bytes and digest, including ordered layer descriptors and annotations. | No byte differences. Prior issue evidence reports matching manifests; raw digests are not retained here. |
| OCI index / manifest list | Exact index bytes and digest, with the same ordered descriptors, platform fields, and annotations. | No byte differences under the proposed strict guarantee. The reported release-candidate result did not meet this level. If attestation descriptors make this impractical, maintainers should explicitly adopt a normalized runnable-platform index comparison instead; that weaker option must not be described as exact index reproducibility. |
| SBOM and provenance attestations | **Decision required.** Proposed minimum: SBOM payloads are byte-identical; provenance is equivalent after removing only explicitly allow-listed invocation-time fields, and still names the same source revision, materials, builder identity, and build parameters. | Timestamp, invocation ID, ephemeral builder identity, and signature fields can vary depending on generator/signing configuration. No current evidence establishes which fields vary or whether payloads are reproducible. Do not silently normalize source, materials, builder, or subject digests. |
| Complete OCI archive (`type=oci` tar output) | Strict proposal: exact file bytes and archive SHA-256. | No byte differences. Tar entry order, timestamps, ownership, padding, and generated OCI metadata are possible sources of variation, but this repository has not measured which occur. If only extracted OCI contents are intended to be reproducible, that is a different, weaker contract and should be named as such. |

The table is a decision proposal, not an accepted project policy. Maintainers need to decide whether the index and complete archive must be byte-identical, and what narrowly defined fields (if any) are acceptable to vary in attestations. Until those decisions and comparisons exist, report each layer independently and mark unmeasured layers **unknown**.

## Inputs to hold fixed or record

For a meaningful same-source comparison, hold fixed or capture:

- Git commit and clean-tree state, plus the exact source archive or checkout identity.
- Version, source revision, source date, and source-date epoch. The Makefile defaults these from Git; do not rely on defaults without recording their resolved values.
- Target platforms and order, build target/output mode, Dockerfile, and build arguments.
- Buildx, BuildKit daemon, Docker Engine/CLI, Go toolchain, and relevant exporter versions/configuration.
- Pinned frontend and base-image digests, dependency/module inputs, and any remote materials used by the build.
- SBOM/provenance generator settings, builder identity, and signing configuration, including whether signing keys or timestamps are ephemeral.

Potential nondeterministic inputs to investigate include wall-clock timestamps, BuildKit provenance invocation metadata, generated attestation or signature data, index descriptor ordering/annotations, archive tar metadata/order, and differences in builder/exporter versions. These are candidates, not findings about the current output.

## Same-source comparison procedure

1. Select one commit and create two clean, independent build environments. Record the commit, clean status, platforms, all resolved build arguments, and tool versions. Use the same pinned inputs for both runs.
2. Build the OCI archive twice to distinct paths using the repository's existing build command. Do not publish either artifact. Retain the complete command lines and unmodified build logs.
3. Hash and compare the extracted runtime binary for each platform; record each binary SHA-256 and version/revision output.
4. Safely extract both OCI archives. For each runnable platform, resolve its manifest and config and compare the raw blob bytes and digests. Also compare layer descriptors and layer blob digests.
5. Compare the root OCI index bytes and digest independently. Inventory attestation descriptors and compare each SBOM/provenance payload. For any proposed normalization, preserve raw bytes, list exact normalized fields, and show both raw and normalized results.
6. Compare the complete archive SHA-256 and byte streams. If they differ, report whether extracted OCI files or only tar representation differ; do not call the archive reproducible based solely on matching platform manifests.
7. Repeat enough times to distinguish stable differences from one-off environment noise. Until a repeat count is agreed, treat one pair as a diagnostic sample, not proof of a general guarantee.

## Evidence to retain

Keep both raw OCI archives (or durable immutable references to them), archive SHA-256 values, extracted `index.json` and blob digests, per-platform binary/config/manifest hashes, attestation payloads and descriptor inventory, complete logs, exact command lines, resolved inputs, tool versions, environment identifiers, and a machine-readable comparison report. Record mismatches at every layer and any normalization applied. Do not retain only a summary statement that “the images match.”

## Follow-up after agreement

Only after maintainers accept the layer guarantees and variation policy should implementation work be proposed. This document intentionally makes no pipeline changes and does not infer a fix from the previously reported index/archive differences.
