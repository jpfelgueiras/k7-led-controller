.PHONY: test test-race vet build packaging-test check fmt-check require-clean compose-build image-oci image-scan

CONTROLLER_DIR := docker-controller
VERSION ?= dev
SOURCE_REVISION ?= $(shell git rev-parse --verify HEAD 2>/dev/null || echo unknown)
SOURCE_DATE_EPOCH ?= $(shell git log -1 --format=%ct 2>/dev/null || echo 0)
SOURCE_DATE ?= $(shell git log -1 --format=%cI 2>/dev/null || echo 1970-01-01T00:00:00Z)
IMAGE_ARCHES ?= linux/amd64,linux/arm64
IMAGE_ARCHIVE ?= $(CONTROLLER_DIR)/build/k7-controller.oci

export VERSION SOURCE_REVISION SOURCE_DATE SOURCE_DATE_EPOCH

test:
	cd $(CONTROLLER_DIR) && go test ./...

test-race:
	cd $(CONTROLLER_DIR) && go test -race ./...

vet:
	cd $(CONTROLLER_DIR) && go vet ./...

build:
	mkdir -p $(CONTROLLER_DIR)/build
	go -C $(CONTROLLER_DIR) build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$(VERSION) -X main.revision=$(SOURCE_REVISION)" -o build/k7-controller ./cmd/k7-controller

packaging-test:
	python3 $(CONTROLLER_DIR)/packaging_test.py

image-oci: require-clean
	mkdir -p $(CONTROLLER_DIR)/build
	docker buildx build --platform $(IMAGE_ARCHES) \
		--tag k7-controller:$(VERSION) \
		--build-arg VERSION=$(VERSION) \
		--build-arg SOURCE_REVISION=$(SOURCE_REVISION) \
		--build-arg SOURCE_DATE=$(SOURCE_DATE) \
		--build-arg SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH) \
		--sbom=true --provenance=mode=max \
		--output=type=oci,dest=$(IMAGE_ARCHIVE) \
		--file $(CONTROLLER_DIR)/Dockerfile .

require-clean:
	@if test -n "$$(git status --porcelain)"; then echo "release images require a clean source tree" >&2; exit 1; fi

compose-build: require-clean
	docker compose --project-directory $(CONTROLLER_DIR) -f $(CONTROLLER_DIR)/docker-compose.yml build

image-scan:
	@if ! command -v trivy >/dev/null 2>&1; then echo "trivy is required to scan the exact OCI image archive" >&2; exit 2; fi
	trivy image --input $(IMAGE_ARCHIVE) --platform linux/amd64 --severity HIGH,CRITICAL --exit-code 1
	trivy image --input $(IMAGE_ARCHIVE) --platform linux/arm64 --severity HIGH,CRITICAL --exit-code 1

check: fmt-check vet test packaging-test build

fmt-check:
	@files="$$(find $(CONTROLLER_DIR) -name '*.go' -print)"; \
	if [ -n "$$files" ]; then \
		unformatted="$$(gofmt -l $$files)"; \
		if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi; \
	fi
