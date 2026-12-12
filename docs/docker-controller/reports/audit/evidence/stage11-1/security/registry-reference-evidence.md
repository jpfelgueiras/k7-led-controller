# Registry reference evidence

Fetched with Docker Buildx on 2026-12-12. This validates registry references only; it is not an OCI image build.

## Runtime base

`docker buildx imagetools inspect debian:13.8-slim` returned index digest `sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0`, identical to the existing Dockerfile pin. The Debian image manifests report creation date `2026-11-23T00:00:00Z`; AMD64 manifest is `sha256:ab3b3c8c5159eebfca4376430132d53c4d425f869c765ecbe47177a030da575d`; ARM64/v8 manifest is `sha256:65d15c0ac2dd6639a130a05ffaf36b9d60697ef8d07125d79aecaaa9871bc97b`. The latest tag therefore offers no base-image digest refresh within the approved Debian 13.8 runtime.

## Go builder

`docker buildx imagetools inspect golang:1.27.5-bookworm` returned index digest `sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f`. The AMD64 manifest is `sha256:98a349c745bacbe5a9d82c4bdf1547eae9ce476a7e40a950b9b3fde86dc958f4`; ARM64/v8 is `sha256:577fa27958e99c751f628805f89d2b2082411d9a451ee3a4624dfa0972bcd1b8`. Both are Go 1.27.5, image revision `6a281cfd65917e30ce60ab1398cf98e1e661c124`, created `2026-12-08`. Go 1.27.5 is beyond every fixed release listed for the four Trivy stdlib CVEs.

## Local container engine

The local `docker info --format '{{.ServerVersion}}'` call timed out after 12 seconds. Registry inspection succeeded, but no local Docker daemon was available for an exact image build or scan.
