# BytePlus PostgreSQL CLI build and release targets.

BINARY := byteplus-postgresql-cli
PKG := github.com/byteplus-sdk/byteplus-postgresql-cli
MAIN := .
BIN_DIR := bin
DIST_DIR := dist
# Platforms built by `make build`, as <goos>/<goarch> pairs. CGO is disabled, so
# one host cross-compiles all of them. Each lands in
# dist/<binary>-<goos>-<goarch>; the host platform is also copied to
# dist/<binary> so existing scripts and docs keep working.
BUILD_PLATFORMS ?= darwin/arm64 darwin/amd64 linux/amd64 linux/arm64
SKILL_NAME := byteplus-postgresql
SKILL_DIR := skills/$(SKILL_NAME)
SKILL_ZIP := $(DIST_DIR)/$(SKILL_NAME).zip
# AgentBuddy publishing. Set SKILL_NAMESPACE to a namespace that grants deploy
# permission. The published version comes from the `version` field in SKILL.md.
SKILL_NAMESPACE ?=
BYTEDCLI ?= bytedcli

REMOTE_MCP_BINARY := remote-mcp
REMOTE_MCP_LINUX_ARCH ?= amd64
REMOTE_MCP_MACOS_ARCH ?= arm64
VEFAAS_PACKAGE_DIR ?= .tmp/vefaas-package
VEFAAS_PACKAGE_ZIP ?= .tmp/aidap-mcp.zip

# Full git describe, with the leading "v" stripped. On a tagged commit this is
# the clean version (v0.1.0 -> 0.1.0); between tags it carries the distance and
# commit (0.1.0-8-gc45ca44), so a local dev build is distinguishable from the
# published release at a glance. Before the first tag it falls back to
# 0.0.0-dev+<commit>, matching the sibling BytePlus CLIs.
VERSION ?= $(shell git describe --tags 2>/dev/null | sed 's/^v//')
ifeq ($(VERSION),)
VERSION := 0.0.0-dev+$(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
endif
LDFLAGS := -s -w -X $(PKG)/cmd.Version=$(VERSION)
REMOTE_MCP_LDFLAGS := -s -w -X main.Version=$(VERSION)
GOFLAGS := -trimpath -ldflags "$(LDFLAGS)"

.PHONY: all build zip skill skill-versions install test vet fmt lint tidy clean release test-npm release-assemble release-dry npm-release remote-mcp remote-mcp-linux remote-mcp-macos vefaas-package

all: build

build:
	@mkdir -p "$(DIST_DIR)"
	@set -e; \
	host_os=$$(go env GOOS); \
	host_arch=$$(go env GOARCH); \
	host_built=0; \
	for platform in $(BUILD_PLATFORMS); do \
		goos=$${platform%%/*}; \
		goarch=$${platform##*/}; \
		out="$(DIST_DIR)/$(BINARY)-$$goos-$$goarch"; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build $(GOFLAGS) -o "$$out" $(MAIN); \
		echo "built $$out"; \
		if test "$$goos" = "$$host_os" && test "$$goarch" = "$$host_arch"; then \
			cp "$$out" "$(DIST_DIR)/$(BINARY)"; \
			echo "built $(DIST_DIR)/$(BINARY) (host platform copy)"; \
			host_built=1; \
		fi; \
	done; \
	if test "$$host_built" -eq 0; then \
		CGO_ENABLED=0 go build $(GOFLAGS) -o "$(DIST_DIR)/$(BINARY)" $(MAIN); \
		echo "built $(DIST_DIR)/$(BINARY) (host platform)"; \
	fi; \
	echo "version: $(VERSION)"

zip:
	@test -f "$(SKILL_DIR)/SKILL.md" || { echo "Skill not found: $(SKILL_DIR)/SKILL.md"; exit 1; }
	@mkdir -p $(DIST_DIR)
	@rm -f "$(SKILL_ZIP)"
	@cd skills && zip -qr "../$(SKILL_ZIP)" "$(SKILL_NAME)"
	@echo "Skill exported to $(SKILL_ZIP)"

skill:
	@test -f "$(SKILL_DIR)/SKILL.md" || { echo "Skill not found: $(SKILL_DIR)/SKILL.md" >&2; exit 1; }
	@test -n "$(SKILL_NAMESPACE)" || { echo "SKILL_NAMESPACE is required for publishing" >&2; exit 1; }
	@name=$$(awk '/^name:/{print $$2; exit}' "$(SKILL_DIR)/SKILL.md"); \
	if test "$$name" != "$(SKILL_NAME)"; then \
		echo "SKILL.md name '$$name' does not match SKILL_NAME '$(SKILL_NAME)'" >&2; \
		exit 1; \
	fi
	@version=$$(awk '/^version:/{print $$2; exit}' "$(SKILL_DIR)/SKILL.md"); \
	if test -z "$$version"; then \
		echo "SKILL.md is missing a version field; AgentBuddy requires one" >&2; \
		exit 1; \
	fi
	@command -v "$(BYTEDCLI)" >/dev/null 2>&1 || { \
		echo "$(BYTEDCLI) is required; install @bytedance-dev/bytedcli or override BYTEDCLI" >&2; \
		exit 1; \
	}
	@echo "Publishing $(SKILL_NAME) $$version to $(SKILL_NAMESPACE) ..."
	"$(BYTEDCLI)" agentbuddy skill publish \
		--path "$(SKILL_DIR)" \
		--namespace "$(SKILL_NAMESPACE)" \
		--name "$(SKILL_NAME)"

skill-versions:
	@test -n "$(SKILL_NAMESPACE)" || { echo "SKILL_NAMESPACE is required for listing published versions" >&2; exit 1; }
	"$(BYTEDCLI)" agentbuddy skill version list \
		--namespace "$(SKILL_NAMESPACE)" \
		--name "$(SKILL_NAME)"

install:
	CGO_ENABLED=0 go install $(GOFLAGS) $(MAIN)

manifest:
	go run ./tools/genmanifest

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

lint: vet
	@test -z "$$(gofmt -l .)" || { echo "gofmt issues found"; gofmt -l .; exit 1; }

tidy:
	go mod tidy

clean:
	rm -rf $(BIN_DIR) $(DIST_DIR)

release:
	@mkdir -p $(DIST_DIR)
	@set -e; for platform in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build $(GOFLAGS) -o "$(DIST_DIR)/$(BINARY)-$$os-$$arch$$ext" $(MAIN); \
	done

test-npm:
	node --test scripts/install.test.mjs scripts/release.test.mjs

remote-mcp:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS="$(GOOS)" GOARCH="$(GOARCH)" go build -trimpath -ldflags "$(REMOTE_MCP_LDFLAGS)" -o "$(DIST_DIR)/$(REMOTE_MCP_BINARY)-$(GOOS)-$(GOARCH)" ./cmd/remote-mcp

remote-mcp-linux:
	$(MAKE) --no-print-directory remote-mcp GOOS=linux GOARCH=$(REMOTE_MCP_LINUX_ARCH)

remote-mcp-macos:
	$(MAKE) --no-print-directory remote-mcp GOOS=darwin GOARCH=$(REMOTE_MCP_MACOS_ARCH)

vefaas-package:
	@command -v zip >/dev/null 2>&1 || { echo "zip is required to create $(VEFAAS_PACKAGE_ZIP); install zip and retry." >&2; exit 1; }
	@rm -rf "$(VEFAAS_PACKAGE_DIR)" "$(VEFAAS_PACKAGE_ZIP)"
	@mkdir -p "$(VEFAAS_PACKAGE_DIR)"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(REMOTE_MCP_LDFLAGS)" -o "$(VEFAAS_PACKAGE_DIR)/aidap-mcp" ./cmd/remote-mcp
	@printf '%s\n' '#!/bin/sh' 'set -eu' '' '# cmd/remote-mcp reads the listen port from PORT only; it does not parse CLI flags.' 'PORT="$${PORT:-$${_BYTEFAAS_RUNTIME_PORT:-8000}}"' 'export PORT' 'exec ./aidap-mcp' > "$(VEFAAS_PACKAGE_DIR)/run.sh"
	@chmod +x "$(VEFAAS_PACKAGE_DIR)/aidap-mcp" "$(VEFAAS_PACKAGE_DIR)/run.sh"
	@cd "$(VEFAAS_PACKAGE_DIR)" && zip -q "../aidap-mcp.zip.tmp" aidap-mcp run.sh
	@mv "$(VEFAAS_PACKAGE_DIR)/../aidap-mcp.zip.tmp" "$(VEFAAS_PACKAGE_ZIP)"
	@echo "vefaas package: $(VEFAAS_PACKAGE_ZIP)"

release-dry:
	npm run release:assemble:dry

npm-release:
	npm run release:publish
