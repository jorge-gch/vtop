BINARY := vtop
VERSION := 1.0.0
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w \
	-X github.com/jorge-gch/vtop/internal/config.Version=$(VERSION) \
	-X github.com/jorge-gch/vtop/internal/config.Commit=$(COMMIT) \
	-X github.com/jorge-gch/vtop/internal/config.BuildDate=$(BUILD_DATE)

.PHONY: build build-linux build-windows run test race vet check-cross fmt check install clean

build:
	@mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/vtop

build-linux:
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY)-linux-amd64 ./cmd/vtop

build-windows:
	@mkdir -p bin
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY)-windows-amd64.exe ./cmd/vtop

run:
	go run ./cmd/vtop

test:
	go test ./...

race:
	go test -race -count=1 ./...

vet:
	go vet ./...

check-cross:
	GOOS=linux GOARCH=amd64 go build ./...
	GOOS=linux GOARCH=amd64 go vet ./...
	GOOS=windows GOARCH=amd64 go build ./...
	GOOS=windows GOARCH=amd64 go vet ./...

fmt:
	gofmt -s -w cmd internal

check: vet race check-cross
	@test -z "$$(gofmt -l cmd internal)" || (echo "gofmt needed on:" && gofmt -l cmd internal && exit 1)

install:
	go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/vtop

clean:
	rm -rf bin coverage.out
