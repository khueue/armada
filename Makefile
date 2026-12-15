__default:
	cat Makefile

.PHONY: build install-user clean test cover fmt fix vet check nilaway demo tidy upgrade

BINARY_NAME=armada
BUILD_DIR=bin

GOCMD=go
GOBUILD=$(GOCMD) build
GORELEASE=CGO_ENABLED=0 $(GOCMD) build -trimpath
GOTEST=$(GOCMD) test

fmt:
	$(GOCMD) tool goimports -w .
	$(GOCMD) tool gofumpt -w .

fix:
	$(GOCMD) fix ./...

vet:
	$(GOCMD) vet ./...

nilaway:
	$(GOCMD) tool nilaway -exclude-pkgs=github.com/khueue/armada/cmd ./...

check: fix fmt vet

build:
	@ mkdir -p $(BUILD_DIR)
	$(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME)

# Install to ~/.local/bin (no sudo required)
install-user: clean
	@ mkdir -p $(BUILD_DIR)
	$(GORELEASE) -o $(BUILD_DIR)/$(BINARY_NAME)
	@ mkdir -p ~/.local/bin
	@ cp $(BUILD_DIR)/$(BINARY_NAME) ~/.local/bin/$(BINARY_NAME)
	@ codesign -s - ~/.local/bin/$(BINARY_NAME)
	@ echo "$(BINARY_NAME) installed to ~/.local/bin"

clean:
	@ $(GOCMD) clean
	@ rm -rf $(BUILD_DIR)

test:
	$(GOTEST) -race ./...

cover:
	$(GOTEST) -count=1 -cover ./...

tidy:
	$(GOCMD) mod tidy

# Upgrades every dependency and tool, major versions excluded. The Go
# version is an UPGRADE_POINT in go.mod.
upgrade:
	$(GOCMD) get -u ./... tool
	$(GOCMD) mod tidy

# The screen over the example voyages, with a stand-in for claude.
# "make demo args=status" prints the tree instead.
DEMO_DIR=$(CURDIR)/$(BUILD_DIR)/demo

demo: build
	@ mkdir -p $(DEMO_DIR)/.armada
	@ git init -q $(DEMO_DIR)
	@ cp -R example/voyages $(DEMO_DIR)/.armada/
	@ cd $(DEMO_DIR) && PATH="$(CURDIR)/example:$$PATH" $(CURDIR)/$(BUILD_DIR)/$(BINARY_NAME) $(args)
