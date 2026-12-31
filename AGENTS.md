# AGENTS.md

Guidance for AI coding agents working in this repository.

## What this is

hostler is a Go library that launches, inspects, execs into, and deletes
VMs by shelling out to appropriate CLIs.

## Commands

Go is pinned to Homebrew `go@1.26`; prefix Go commands with
`export PATH="$(brew --prefix go@1.26)/bin:$PATH"` (every `just` recipe does).

- `just test-unit`: `go test -short ./...`, no VMs.
- `just test`: Go unit + integration tests; launches real Multipass VMs (minutes).
- `just test-lxd`: Go LXD suite inside a throwaway Multipass VM (~5–10 min).
- `just lint`: pre-commit (golangci-lint, zizmor, codespell).
- `just release-check` / `just release-snapshot`: validate GoReleaser config /
  build an unpublished release into `dist/`.

## Releases

release-please owns versions, tags, `CHANGELOG.md`, and GitHub Release notes.
Commits on `main` must be [Conventional Commits] (`feat:`, `fix:`, `feat!:`);
squash-merge PRs so the PR title is the commit. Each push to `main` updates a
`chore(main): release X.Y.Z` PR; merging it tags `vX.Y.Z`, creates the
release, and runs GoReleaser to attach the source archive and checksums.
Don't push `v*` tags by hand or edit `.release-please-manifest.json`; force a
version with a `Release-As: X.Y.Z` commit footer.

## Rules

- **Public API must stay [gopy] friendly** for `[hostler-py]`: concrete structs,
  `string`, `int`, `bool`, `[]string`, `error`. No exported interfaces, maps,
  channels, funcs, or `time.Duration`; durations are `int` seconds. An API
  change usually needs a matching change in `hostler-py`'s pytest suite.
- **Errors** start with `hostler: ` and, for instance operations, name the
  backend and instance: `hostler: <backend>: <op> <name>: ...`.
- **Never destroy what hostler didn't create.** `Launch` refuses an existing
  name; failed attempts delete only what they created; `Delete` is idempotent.
- **No mocks or fake CLIs.** Parsing tests use real captured JSON; integration
  tests use real backends and skip when absent, unless
  `HOSTLER_REQUIRE_BACKEND=lxd,multipass` (comma-separated) makes skips fail.
- **Backend parity:** a behavior change in one backend usually needs the same
  change and test in the other.
- **Stdlib only.** go.mod has no requirements and there is no go.sum. Never
  import `github.com/canonical/lxd` (AGPL). gopy tooling belongs in `hostler-py`.
- Little to no code comments; match the surrounding style.

## Gotchas

- **Only touch instances named `hostler-*`.** Dev machines have other VMs.
  After any run that launches VMs, confirm `multipass list` shows no
  `hostler-*` leftovers.
- **Multipass exit codes overlap cloud-init's.** `multipass exec` on a missing
  instance exits 2, so `WaitForCloudInit` checks existence and `status:` in
  stdout before mapping exit codes.
- **Multipass cloud-init goes on stdin** (`--cloud-init -`). The Linux snap
  cannot read top-level dotfiles in `$HOME`, so don't reintroduce a temp file.
- **Multipass `--timeout`** is at least 300 s; `TimeoutSeconds` bounds the IPv4
  wait.
- **LXD sizes:** bare `K/M/G/T` are normalized to `KiB/MiB/GiB/TiB`.
- **`lxc list <name>` is a prefix filter;** parsers must match the exact name.
- **Clock drift:** Multipass VMs lose time sync when the Mac sleeps, which breaks
  TLS for snap/apt and looks like a stall. `test-lxd-in-vm.sh` corrects skew;
  if a run stalls, recreate the VM.
- **Long-running steps:** run them in the foreground with explicit timeouts
  (`gtimeout` on macOS). Never leave background polling loops running.

[gopy]: https://github.com/go-python/gopy
[hostler-py]: https://github.com/MooseTheRebel/hostler-py
[Conventional Commits]: https://www.conventionalcommits.org/
