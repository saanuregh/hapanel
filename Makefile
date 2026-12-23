VERSION ?= 0.1.0
ARCH ?= $(shell dpkg --print-architecture 2>/dev/null || go env GOARCH)
BUILD := build
LDFLAGS := -s -w -X github.com/saanuregh/hapanel/internal/config.Version=$(VERSION)

.PHONY: build build-drm screenshot deb test clean

build:
	mkdir -p $(BUILD)
	CGO_ENABLED=0 go build -tags "mygo_nowebview mygo_noinspector" -ldflags="$(LDFLAGS)" -o $(BUILD)/hapanel ./cmd/hapanel

build-drm:
	mkdir -p $(BUILD)
	CGO_ENABLED=0 go build -tags "mygo_drm mygo_nowebview mygo_noinspector" -ldflags="$(LDFLAGS)" -o $(BUILD)/hapanel-drm ./cmd/hapanel

screenshot:
	mkdir -p $(BUILD)
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BUILD)/screenshot ./cmd/screenshot

deb: build-drm
	ARCH=$(ARCH) VERSION=$(VERSION) BIN=$(BUILD)/hapanel-drm nfpm package --packager deb --target $(BUILD)/

test:
	CGO_ENABLED=0 go test ./...
	CGO_ENABLED=0 go test -tags mygo_drm ./...
	go test -race ./...

clean:
	rm -rf $(BUILD)
