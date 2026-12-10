.PHONY: test test-race vet build check fmt-check

CONTROLLER_DIR := docker-controller

test:
	cd $(CONTROLLER_DIR) && go test ./...

test-race:
	cd $(CONTROLLER_DIR) && go test -race ./...

vet:
	cd $(CONTROLLER_DIR) && go vet ./...

build:
	cd $(CONTROLLER_DIR) && go build ./...

check: fmt-check vet test build

fmt-check:
	@files="$$(find $(CONTROLLER_DIR) -name '*.go' -print)"; \
	if [ -n "$$files" ]; then \
		unformatted="$$(gofmt -l $$files)"; \
		if [ -n "$$unformatted" ]; then printf '%s\n' "$$unformatted"; exit 1; fi; \
	fi
