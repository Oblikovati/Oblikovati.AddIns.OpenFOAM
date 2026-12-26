# Local gate and builds of Oblikovati Flow. `make gate` runs every check.
export GOTOOLCHAIN := go1.27.0
export CGO_ENABLED := 0
# The workspace go.work one level up does not list this module.
export GOWORK := off

COVER_MIN := 80
MARKDOWNLINT := markdownlint-cli2@0.25.0
ACTIONLINT := github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
BUILD_TOOL := go run ./tools/build

# The host finds a library by the extension of its system.
LIB_EXT := $(or $(patsubst windows,dll,$(filter windows,$(shell go env GOOS))),$(patsubst darwin,dylib,$(filter darwin,$(shell go env GOOS))),so)
LIB := build/oblikovati-flow.$(LIB_EXT)
WASM := build/oblikovati-flow.wasm

.PHONY: gate header build symbols build-wasm cross install test test-race test-wasm test-solvers test-live cover lint dup spdx docs-lint actionlint rehearse

gate: spdx lint dup test cover symbols build-wasm cross test-wasm docs-lint actionlint ## Run every local check

# The header comes from the API version of go.mod each time, so an old copy cannot stay.
header: ## Copy the C header of the add-in ABI from the API module
	$(BUILD_TOOL) header

build: ## Build the library for the desktop, and fail if it does not export a function of the ABI
	$(BUILD_TOOL) library

symbols: build ## The build has this check in it

build-wasm: ## Build the module for the browser
	GOOS=js GOARCH=wasm go build -o $(WASM) .

cross: ## Compile the engine for the browser, and all packages with their tests for Windows and macOS
	GOOS=js GOARCH=wasm go build ./flow/...
	GOOS=windows go vet ./...
	GOOS=darwin go vet ./...

install: build ## Copy the add-in to a folder: ADDINS_DIR=<folder>
	@test -n "$(ADDINS_DIR)" || { echo "install: ADDINS_DIR is empty, expected the add-in folder of the desktop"; exit 1; }
	mkdir -p "$(ADDINS_DIR)"
	install -m 0755 $(LIB) "$(ADDINS_DIR)/"
	install -m 0644 manifest.json icon.svg "$(ADDINS_DIR)/"

test: ## Run the unit tests (no network, no OpenFOAM, no container)
	go test -count=1 ./...

test-race: header ## Run the unit tests with the race detector, which needs cgo
	CGO_ENABLED=1 go test -race -count=1 ./...

test-wasm: ## Run the refusal of a solve in the browser build (needs Node.js)
	GOOS=js GOARCH=wasm go test -count=1 -exec "$$(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
		-run TestASystemWithoutProcesses ./flow/foamrun

# FLOW_RUNTIME is the label of an installation. Without it the tests fail and print the
# labels of this computer. FLOW_WINDOW=2512, for example, permits a development check
# with a version outside the tested window. Such a run is no evidence for the window.
SOLVER_LIMIT ?= 60m
test-solvers: export FLOW_RUNTIME ?=
test-solvers: export FLOW_WINDOW ?=
test-solvers: ## Run the tests that start OpenFOAM: FLOW_RUNTIME="<label>" [FLOW_WINDOW=<API number>] [SOLVER_LIMIT=60m]
	go test -tags solvers -count=1 -v -timeout $(SOLVER_LIMIT) ./solvertest/...

# FLOW_DESKTOP is the desktop program. The tests start one window for each test and need a
# display. FLOW_RUNTIME is for the tests that solve. FLOW_LIVE_OUT gets the pictures.
test-live: export FLOW_DESKTOP ?=
test-live: export FLOW_RUNTIME ?=
test-live: export FLOW_LIVE_OUT ?= $(CURDIR)/build/live
test-live: build ## Run the tests in the desktop: FLOW_DESKTOP=<program> FLOW_RUNTIME="<label>" [FLOW_LIVE_OUT=<folder>]
	go test -tags live -count=1 -v -timeout 30m ./livetest/...

cover: ## Fail if the coverage of ./flow/... or of ./tools/... is below $(COVER_MIN) %
	@mkdir -p build; for tree in flow tools; do \
		go test -count=1 -coverprofile=build/cover-$$tree.out ./$$tree/... && \
		go tool cover -func=build/cover-$$tree.out | awk -v min=$(COVER_MIN) -v tree=$$tree \
			'/^total:/ { sub("%", "", $$3); total = $$3 } \
			END { printf "cover: %s %% of ./%s/..., expected at least %s %%\n", total, tree, min; exit !(total + 0 >= min) }' \
		|| exit 1; \
	done

# The second run sees the files of the browser build. No program starts there, so the three
# linters that look for unused code and constant answers would refuse the code of the runner.
lint: header ## Run golangci-lint (includes vet, formatting and duplication)
	CGO_ENABLED=1 golangci-lint run ./...
	GOOS=js GOARCH=wasm golangci-lint run --tests=false --disable staticcheck,unparam,unused . ./flow/...

dup: ## Fail if 3 % or more of the Go lines are duplicated
	$(BUILD_TOOL) dup

spdx: ## Verify the GPL-3.0-or-later SPDX header on every Go file
	python3 scripts/add-spdx-headers.py --check

docs-lint: ## Lint the Markdown files
	npx --yes $(MARKDOWNLINT) "**/*.md" "#.superpowers/**"

# Without shellcheck and pyflakes the result is the same on each computer: they run only where a
# person has installed them.
actionlint: ## Check the workflows of GitHub Actions
	go run $(ACTIONLINT) -shellcheck= -pyflakes=

rehearse: ## Do all steps of a release on this computer and send nothing. It only reads from GitHub
	$(BUILD_TOOL) release rehearse
