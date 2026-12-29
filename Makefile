BINARY_NAME := wtf
VERSION ?= 0.4.0
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/wtf-cli/wtf-cli/internal/cli.Version=$(VERSION) -X github.com/wtf-cli/wtf-cli/internal/cli.Commit=$(COMMIT)

.PHONY: all build test vet fmt clean install release

all: fmt vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY_NAME) ./cmd/wtf

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/wtf

test:
	go test -v ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -rf bin/ dist/

release:
	VERSION=$(VERSION) COMMIT=$(COMMIT) sh ./scripts/build-release.sh
