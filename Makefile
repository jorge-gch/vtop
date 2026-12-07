BINARY := vtop
VERSION := 1.0.0
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/jorge-gch/vtop/internal/config.Version=$(VERSION) \
	-X github.com/jorge-gch/vtop/internal/config.Commit=$(COMMIT) \
	-X github.com/jorge-gch/vtop/internal/config.BuildDate=$(BUILD_DATE)

.PHONY: build run test race vet fmt check install clean

build:
	@mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/vtop

run:
	go run ./cmd/vtop

test:
	go test ./...

race:
	go test -race -count=1 ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w cmd internal

check: vet race
	@test -z "$$(gofmt -l cmd internal)" || (echo "gofmt needed on:" && gofmt -l cmd internal && exit 1)

install:
	go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/vtop

clean:
	rm -rf bin coverage.out
