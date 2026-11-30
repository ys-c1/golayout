GO ?= go
.PHONY: all test reusepool

all: test

test:
	$(GO) vet ./...
	$(GO) test ./...

# 重新生成复用池产物（groups.csv、groups.json）。
reusepool:
	$(GO) run ./cmd/reusepool
