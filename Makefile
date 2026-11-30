GO ?= go
.PHONY: all test anchorcov

all: test

test:
	$(GO) vet ./...
	$(GO) test ./...

# 重新生成锚点覆盖产物（coverage.csv、tables.json）。
anchorcov:
	$(GO) run ./cmd/anchorcov
