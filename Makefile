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

# Runs the tests and fails when they cover less than COVER_MIN percent of
# the code's statements, counted over the whole module: a package counts as
# covered by whatever test runs it. The stand-ins are test tools and do not
# count. The total is taken from the profile itself, as "go tool cover -func"
# leaves out the commands, which are functions in variables.
COVER_MIN=93
COVER_DIR=$(BUILD_DIR)/cover
COVER_PKGS=$(shell $(GOCMD) list ./... | grep -v -e /internal/fake -e /internal/testkit | paste -sd, -)

cover:
	@ mkdir -p $(COVER_DIR)
	@ $(GOTEST) -count=1 -coverpkg=$(COVER_PKGS) -coverprofile=$(COVER_DIR)/coverage.out ./... \
		> $(COVER_DIR)/test.log 2>&1 || { cat $(COVER_DIR)/test.log; exit 1; }
	@ awk -v min=$(COVER_MIN) -v module="$$($(GOCMD) list -m)/" ' \
		NR > 1 { stmts[$$1] = $$2; if ($$3 > 0) hit[$$1] = 1 } \
		END { \
			for (block in stmts) { \
				file = block; sub(/:[^:]*$$/, "", file); file = substr(file, length(module) + 1); \
				all[file] += stmts[block]; total += stmts[block]; \
				if (!(block in hit)) { missed[file] += stmts[block]; miss += stmts[block] } \
			} \
			for (file in missed) printf "%3d of %3d statements not covered  %s\n", missed[file], all[file], file | "sort -k7"; \
			close("sort -k7"); \
			covered = total ? 100 * (total - miss) / total : 0; \
			printf "\nTotal coverage: %.1f%% of %d statements (minimum: %d%%)\n", covered, total, min; \
			if (covered < min) { print "FAIL: coverage is below the minimum"; exit 1 } \
		}' $(COVER_DIR)/coverage.out
	@ echo "Details: go tool cover -html=$(COVER_DIR)/coverage.out"

tidy:
	$(GOCMD) mod tidy

# Upgrades every dependency and tool, major versions excluded. The Go
# version is an UPGRADE_POINT in go.mod.
upgrade:
	$(GOCMD) get -u ./... tool
	$(GOCMD) mod tidy

# The screen over the example voyages and an example governor, with a
# stand-in for claude: the tree of the spec's example. The copy is made anew
# each time. In it the watch was told of its letter twelve minutes ago, the
# paused and the archived voyage last changed on earlier days, and the quick
# voyage's branch has a commit that main lacks.
# "make demo args=status" prints the tree instead.
DEMO_DIR=$(CURDIR)/$(BUILD_DIR)/demo
DEMO_VOYAGES=$(DEMO_DIR)/.armada/voyages
DEMO_REVIEW=261214-091042/voyage.json
DEMO_QUICK=readme-typo
DEMO_GIT=git -C $(DEMO_DIR) -c user.name=demo -c user.email=demo@example.com

demo: build
	@ rm -rf $(DEMO_VOYAGES)
	@ mkdir -p $(DEMO_DIR)/.armada
	@ git init -q $(DEMO_DIR)
	@ tree=$$($(DEMO_GIT) mktree </dev/null) && \
		first=$$($(DEMO_GIT) commit-tree -m first $$tree) && \
		$(DEMO_GIT) update-ref refs/heads/main $$first && \
		$(DEMO_GIT) update-ref refs/heads/$(DEMO_QUICK) $$($(DEMO_GIT) commit-tree -p $$first -m "Fix a typo in the readme" $$tree)
	@ cp -R example/voyages $(DEMO_DIR)/.armada/
	@ cp example/governor.json $(DEMO_DIR)/.armada/
	@ cd $(DEMO_DIR) && $(CURDIR)/$(BUILD_DIR)/$(BINARY_NAME) init --no-ignore > /dev/null
	@ t=$$(( $$(date +%s) - 720 )); \
		told=$$(date -u -r $$t +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @$$t +%Y-%m-%dT%H:%M:%SZ); \
		sed "s/2026-12-14T22:00:00Z/$$told/" example/voyages/$(DEMO_REVIEW) > $(DEMO_VOYAGES)/$(DEMO_REVIEW)
	@ touch -t 202612031600 $(DEMO_VOYAGES)/261203-141526/voyage.json
	@ touch -t 202612111620 $(DEMO_VOYAGES)/261211-151002/voyage.json
	@ cd $(DEMO_DIR) && PATH="$(CURDIR)/example:$$PATH" $(CURDIR)/$(BUILD_DIR)/$(BINARY_NAME) $(args)
