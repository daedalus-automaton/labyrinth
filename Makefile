.PHONY: build install test

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "(devel)")

build:
	go build -ldflags "-X github.com/daedalus-garage/labyrinth/internal/cli.version=$(VERSION)" -o labyrinth ./cmd/labyrinth

install:
	go install -ldflags "-X github.com/daedalus-garage/labyrinth/internal/cli.version=$(VERSION)" ./cmd/labyrinth

test:
	go test -race -count=1 ./...
