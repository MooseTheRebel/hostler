# Hostler

Control LXD containers and Multipass VMs from Go through one backend-neutral
API. Both backends are driven through their CLIs (`lxc` and `multipass`); the
runtime has no dependencies beyond the Go standard library.

## Python bindings

Python bindings are built using gopy. See [hostler-py] for details.

## Name

hostler

**NOUN**

1. A worker employed at an inn, hostelry, or stable to look after horses.

_Source: [wiktionary](https://en.wiktionary.org/wiki/hostler)_

## Backends

| Backend | Constant | CLI | Default image |
| --- | --- | --- | --- |
| LXD | `BackendLXD` (`"lxd"`) | `lxc` | `ubuntu:lts` |
| Multipass | `BackendMultipass` (`"multipass"`) | `multipass` | `lts` |

`Exec` runs as root on both backends. Launches retry with back-off
(0, 10, 30, 90 s) and delete anything a failed attempt created. `Launch`
refuses a `Name` that already exists (`instance already exists`) and never
touches that instance.

Instance names must match `^[a-z][a-z0-9-]*$`, be at most 63 characters, and
contain no trailing or doubled hyphen; an empty `Name` gets a random
`hostler-xxxx`. `Memory` and `Disk` take Multipass-style sizes such as `1G`;
on LXD a bare `K`/`M`/`G`/`T` suffix becomes `KiB`/`MiB`/`GiB`/`TiB`, and other
values are passed through unchanged. `CloudInit` gets a `#cloud-config` header
unless it already starts with a cloud-init user-data marker (`#cloud-config`,
`#cloud-config-archive`, `#!`, `#include`, `#cloud-boothook`,
`#part-handler`, `#upstart-job`, `## template:`), so YAML that opens with an
ordinary comment still gets the header.

hostler starts each `lxc`/`multipass` child in its own process group, so a
Ctrl-C sent to your program does not reach them; every call is bounded by a
timeout instead (`TimeoutSeconds` for launches, `WaitForCloudInit`'s argument,
and fixed limits for `Exec` and `Delete`). `TimeoutSeconds` bounds the wait
for an IPv4 address; Multipass's own boot and cloud-init wait
(`multipass launch --timeout`) gets at least 300 s, Multipass's default.

## Install

```sh
go get github.com/MooseTheRebel/hostler
```

## Go

```go
dir, err := os.MkdirTemp("", "hostler-keys-")
if err != nil {
    return err
}
defer os.RemoveAll(dir)
kp, err := hostler.GenerateKeyPair(dir, "ed25519")
if err != nil {
    return err
}
inst, err := hostler.Launch(&hostler.LaunchOptions{
    Backend:   hostler.BackendMultipass,
    CloudInit: hostler.CloudInitForUser("cloud-user", kp.PublicKey),
})
if err != nil {
    return err
}
defer inst.Delete()

if err := inst.WaitForCloudInit(600); err != nil {
    return err
}
line, err := inst.KnownHostsLine("ed25519")
if err != nil {
    return err
}

res, err := inst.Exec([]string{"id", "cloud-user"})
if err != nil {
    return err
}
if res.ExitCode != 0 {
    return fmt.Errorf("id exited %d: %s", res.ExitCode, res.Stderr)
}
fmt.Print(res.Stdout)
```

## Environment variables

- `HOSTLER_SUDO=0|1` forces whether `lxc` and `multipass` commands are
  prefixed with `sudo -n`. Unset, hostler uses `sudo -n` on Linux when the CLI
  fails without it but works with it.
- `HOSTLER_REQUIRE_BACKEND=lxd|multipass` (comma-separated) makes integration
  tests fail instead of skip when that backend is unavailable.

## Development

Requires [just](https://github.com/casey/just) and Homebrew; `just setup`
installs Go 1.26, pre-commit, and GoReleaser.

| Recipe | Purpose |
| --- | --- |
| `just test-unit` | Fast Go tests (`go test -short`) |
| `just test` | All Go tests, including real-backend integration tests |
| `just test-lxd` | Run the LXD Go suite in a throwaway Multipass VM |
| `just lint` | Run pre-commit (golangci-lint, codespell, zizmor) |
| `just ci` | Lint and unit tests |
| `just release-check` | Validate `.goreleaser.yaml` |
| `just release-snapshot` | Build a local, unpublished release into `dist/` |

### Releasing

Releases are automated with
[release-please](https://github.com/googleapis/release-please). Write commits
(or squash-merge PR titles) as [Conventional Commits](https://www.conventionalcommits.org/):
`fix:` bumps the patch version, `feat:` the minor, and `feat!:` or a
`BREAKING CHANGE:` footer the minor while below 1.0. release-please keeps a
release PR open with the next version and changelog; merging it tags the
release, publishes it on GitHub, and runs GoReleaser to attach the source
archive and checksums.

### Testing LXD locally

LXD does not run natively on macOS, so `just test-lxd` launches a disposable
`hostler-lxdtest-*` Multipass VM, installs LXD and Go in it, runs the Go LXD tests
with `HOSTLER_REQUIRE_BACKEND=lxd`, and deletes the VM on exit. Multipass VMs
can lose clock sync when the host sleeps; the script detects and corrects the
skew before running tests.

## License

MIT

[hostler-py]: https://github.com/MooseTheRebel/hostler-py
