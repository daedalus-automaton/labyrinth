.PHONY: build install test

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "(devel)")
GO_BIN_DIR := $(shell go env GOBIN)
ifeq ($(GO_BIN_DIR),)
GO_BIN_DIR := $(shell go env GOPATH)/bin
endif

build:
	go build -ldflags "-X github.com/daedalus-garage/labyrinth/internal/cli.version=$(VERSION)" -o labyrinth ./cmd/labyrinth

install:
	go install -ldflags "-X github.com/daedalus-garage/labyrinth/internal/cli.version=$(VERSION)" ./cmd/labyrinth
	@case "$${SHELL##*/}" in bash|zsh|fish) "$(GO_BIN_DIR)/labyrinth" completions install "$${SHELL##*/}" ;; esac

test:
	go test -race -count=1 ./...
