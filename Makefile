GO ?= go
.PHONY: all test analyze

all: test

test:
	$(GO) vet ./...
	$(GO) test ./...

analyze:
	$(GO) run ./cmd/lbcheck
