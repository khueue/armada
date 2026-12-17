__default:
	cat Makefile

.PHONY: build install-user clean test cover fmt fix vet check nilaway demo tidy upgrade release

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
# each time. In it the
# reviewer was told of its letter twelve minutes ago, and the closed voyage last
# changed on an earlier day.
# "make demo args=status" prints the tree instead.
DEMO_DIR=$(CURDIR)/$(BUILD_DIR)/demo
DEMO_VOYAGES=$(DEMO_DIR)/.armada/voyages
DEMO_REVIEW=261214-091042/voyage.json

demo: build
	@ rm -rf $(DEMO_VOYAGES)
	@ mkdir -p $(DEMO_DIR)/.armada
	@ git init -q $(DEMO_DIR)
	@ cp -R example/voyages $(DEMO_DIR)/.armada/
	@ cp example/governor.json $(DEMO_DIR)/.armada/
	@ cd $(DEMO_DIR) && $(CURDIR)/$(BUILD_DIR)/$(BINARY_NAME) init --no-ignore > /dev/null
	@ t=$$(( $$(date +%s) - 720 )); \
		told=$$(date -u -r $$t +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @$$t +%Y-%m-%dT%H:%M:%SZ); \
		sed "s/2026-12-14T22:00:00Z/$$told/" example/voyages/$(DEMO_REVIEW) > $(DEMO_VOYAGES)/$(DEMO_REVIEW)
	@ touch -t 202612031600 $(DEMO_VOYAGES)/261203-141526/voyage.json
	@ cd $(DEMO_DIR) && PATH="$(CURDIR)/example:$$PATH" $(CURDIR)/$(BUILD_DIR)/$(BINARY_NAME) $(args)

# Makes a release: tags main with the version and pushes the tag, as in
# "make release v=v1.0.0". A build takes its version from the tag, so there
# is nothing else to change. It refuses unless the checkout is a clean main
# that is the same as origin's, and the version is higher than every version
# tag both here and there, and runs the tests first. It also refuses a tag
# that Go would pass over: from v2 on, the module's path in go.mod must end in
# the major version. It is one script, and calls no other target: make runs a
# line that names $(MAKE) even under "make -n".
release:
	@ set -e; \
		fail() { echo "No release: $$1" >&2; exit 1; }; \
		printf '%s\n' "$$v" | grep -Eqx 'v(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}' \
			|| fail "give the version as v=v1.0.0"; \
		major=$${v%%.*}; \
		case "$$major" in v0|v1) ;; *) \
			grep -Eqx "module .*/$$major" go.mod \
				|| fail "the module's path in go.mod must end in /$$major first, or Go passes over the tag";; \
		esac; \
		[ "$$(git symbolic-ref -q --short HEAD)" = main ] || fail "the checkout is not on main"; \
		changes=$$(git status --porcelain) || fail "git status failed"; \
		[ -z "$$changes" ] || fail "the checkout has changes that are not committed"; \
		git fetch -q origin main || fail "could not fetch main from origin"; \
		commit=$$(git rev-parse HEAD); \
		[ "$$commit" = "$$(git rev-parse FETCH_HEAD)" ] || fail "main is not the same as origin's main"; \
		! git rev-parse -q --verify "refs/tags/$$v" > /dev/null || fail "the tag $$v exists"; \
		there=$$(git ls-remote --tags --refs origin) || fail "could not list origin's tags"; \
		there=$$(printf '%s\n' "$$there" | sed 's|.*refs/tags/||'); \
		! printf '%s\n' "$$there" | grep -Fqx "$$v" || fail "the tag $$v exists on origin"; \
		here=$$(git tag) || fail "could not list the tags"; \
		higher=$$(printf '%s\n' "$$here" "$$there" | awk -v top="$$v" ' \
			function above(a, b,  x, y, i) { \
				split(substr(a, 2), x, /[.-]/); split(substr(b, 2), y, /[.-]/); \
				for (i = 1; i <= 3; i++) if (x[i] + 0 != y[i] + 0) return x[i] + 0 > y[i] + 0; \
				return 0; \
			} \
			/^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$$/ && above($$0, top) { top = found = $$0 } \
			END { print found }'); \
		[ -z "$$higher" ] || fail "$$v is lower than $$higher, and later builds would pass over it"; \
		$(GOTEST) -race ./... || fail "the tests failed"; \
		git tag -a -m "Armada $$v" "$$v" "$$commit"; \
		git push -q origin "refs/tags/$$v" \
			|| { git tag -d "$$v" > /dev/null; fail "could not push the tag, and removed it here"; }; \
		echo "Released $$v"
