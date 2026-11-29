BINARY := field-med
BUILD_TAGS := sqlite_fts5
VERSION ?= dev
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build run test test-race clean tidy

build:
	CGO_ENABLED=1 go build -tags $(BUILD_TAGS) -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/field-med

run: build
	./$(BINARY) serve

test:
	CGO_ENABLED=1 go test -tags $(BUILD_TAGS) -count=1 ./...

test-race:
	CGO_ENABLED=1 go test -tags $(BUILD_TAGS) -race -count=1 ./...

tidy:
	go mod tidy

clean:
	rm -f $(BINARY) $(BINARY).exe
	rm -rf dist
