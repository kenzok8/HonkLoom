APP_NAME := honkloom
BUILD_DIR := dist
VERSION ?= v0.3.1
DEFAULT_REPO ?= kenzok8/HonkLoom
LDFLAGS := -s -w -X honkloom/internal/daemon.PanelVersion=$(VERSION) -X honkloom/internal/daemon.DefaultUpdateRepo=$(DEFAULT_REPO)

.PHONY: all build build-all preview test package clean

all: build

build:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME) ./cmd/honkloom

build-all:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-linux-amd64 ./cmd/honkloom
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-linux-arm64 ./cmd/honkloom
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-darwin-amd64 ./cmd/honkloom
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BUILD_DIR)/$(APP_NAME)-darwin-arm64 ./cmd/honkloom

preview:
	go run ./cmd/honkloom -listen 127.0.0.1:2027 -data ./.runtime -config ./.runtime/config.dae -mock

test:
	go test -v ./...

package: build-all
	python3 ./scripts/build_packages.py --version $(VERSION)

clean:
	rm -rf $(BUILD_DIR) .runtime
