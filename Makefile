.PHONY: test test-race vet build packaging-test ui-assemble check fmt-check require-clean compose-build image-oci image-scan image-push

CONTROLLER_DIR := docker-controller
VERSION ?= dev
SOURCE_REVISION ?= $(shell git rev-parse --verify HEAD 2>/dev/null || echo unknown)
SOURCE_DATE_EPOCH ?= $(shell git log -1 --format=%ct 2>/dev/null || echo 0)
SOURCE_DATE ?= $(shell git log -1 --format=%cI 2>/dev/null || echo 1970-01-01T00:00:00Z)
IMAGE_ARCHES ?= linux/amd64,linux/arm64
IMAGE_ARCHIVE ?= $(CONTROLLER_DIR)/build/k7-controller.oci
IMAGE_SCAN_DIR ?= $(CONTROLLER_DIR)/build/image-scan
TRIVY ?= trivy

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

ui-assemble:
	go -C $(CONTROLLER_DIR) run ./cmd/ui-assemble -source ../shared-ui -extension web -output build/ui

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
	docker compose --project-directory $(CONTROLLER_DIR) \
		-f $(CONTROLLER_DIR)/docker-compose.yml \
		-f $(CONTROLLER_DIR)/docker-compose.build.yml build

image-scan:
	python3 $(CONTROLLER_DIR)/scripts/image_scan.py \
		--archive "$(IMAGE_ARCHIVE)" \
		--output-dir "$(IMAGE_SCAN_DIR)" \
		--trivy "$(TRIVY)"

image-push: require-clean
	@test -n "$(IMAGE)" || { echo "set IMAGE to the reviewed GHCR repository" >&2; exit 1; }
	docker buildx build --platform $(IMAGE_ARCHES) \
		--tag $(IMAGE):$(VERSION) \
		--build-arg VERSION=$(VERSION) \
		--build-arg SOURCE_REVISION=$(SOURCE_REVISION) \
		--build-arg SOURCE_DATE=$(SOURCE_DATE) \
		--build-arg SOURCE_DATE_EPOCH=$(SOURCE_DATE_EPOCH) \
		--sbom=true --provenance=mode=max \
		--push \
		--file $(CONTROLLER_DIR)/Dockerfile .

check: fmt-check vet test packaging-test ui-assemble build

fmt-check:
	@files="$$(find $(CONTROLLER_DIR) -name '*.go' -print)"; \
	if [ -n "$$files" ]; then \
		unformatted="$$(gofmt -l $$files)"; \
		if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi; \
	fi
