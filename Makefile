.PHONY: build install test

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "(devel)")

build:
	go build -ldflags "-X labyrinth.version=$(VERSION)" -o labyrinth ./cmd/labyrinth

install:
	go install -ldflags "-X labyrinth.version=$(VERSION)" ./cmd/labyrinth

test:
	go test -race -count=1 ./...
