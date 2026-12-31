# Development tasks for hostler.
# Install `just`: https://github.com/casey/just
#
# Run `just` (or `just --list`) to see all available recipes.

set shell := ["bash", "-euo", "pipefail", "-c"]

# Go is pinned to the keg-only go@1.26 Homebrew formula, so every recipe that
# shells out to `go` must prepend its bin dir to PATH itself.

# Show available recipes
default:
    @just --list

# Install all tooling needed for local development (macOS and Linux, via Homebrew)
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    if ! command -v brew >/dev/null 2>&1; then
        echo "error: Homebrew is required. Install it from https://brew.sh, then re-run 'just setup'." >&2
        exit 1
    fi

    echo "==> Installing Go 1.26, pre-commit, just, goreleaser"
    brew install go@1.26 pre-commit just goreleaser

    echo "Setup complete."

# Run the fast Go unit tests
test-unit:
    #!/usr/bin/env bash
    set -euo pipefail
    export PATH="$(brew --prefix go@1.26)/bin:$PATH"
    go test -short ./...

# Run all tests, including integration tests against real backends
test:
    #!/usr/bin/env bash
    set -euo pipefail
    export PATH="$(brew --prefix go@1.26)/bin:$PATH"
    go test -timeout 45m ./...

# Run the LXD Go suite inside a throwaway Multipass VM
test-lxd:
    scripts/test-lxd-in-vm.sh

# Run all linters via pre-commit
lint:
    #!/usr/bin/env bash
    set -euo pipefail
    export PATH="$(brew --prefix go@1.26)/bin:$PATH"
    pre-commit run --all-files

# Run what CI runs locally: lint and unit tests
ci: lint test-unit

# Validate the GoReleaser config
release-check:
    goreleaser check

# Build a local release into dist/ without publishing
release-snapshot:
    goreleaser release --snapshot --clean
