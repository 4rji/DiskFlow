WAILS ?= wails
HOST_OS := $(shell go env GOOS)
WAILS_TAGS := desktop
ifeq ($(HOST_OS),linux)
WAILS_TAGS := desktop,webkit2_41
endif
.PHONY: all cli frontend desktop test smoke
all: cli desktop
cli:
	go build -trimpath -o bin/diskflow ./cmd/diskflow
frontend:
	cd frontend && npm ci && npm run build
ifeq ($(HOST_OS),darwin)
desktop: export CGO_CFLAGS := $(CGO_CFLAGS) -mmacosx-version-min=13.0
desktop: export CGO_LDFLAGS := $(CGO_LDFLAGS) -mmacosx-version-min=13.0
endif
desktop: frontend
	cd cmd/desktop && $(WAILS) build -skipbindings -tags $(WAILS_TAGS) $(WAILS_FLAGS)
test:
	go test -race ./...
smoke: cli
	./tests/cli.sh ./bin/diskflow
