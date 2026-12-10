# Development

## Prerequisites

- Go 1.24 or later
- Make
- Docker (only for `test/test-debian.sh`)

`make deb` runs [nfpm](https://nfpm.goreleaser.com) via `go run`, so
nothing else has to be installed; nfpm needs Go 1.26, which the Go
toolchain downloads automatically if the installed version is older.

## Project layout

```
cmd/usercleanup/       entry point (package main), holds the version variable
internal/usercleanup/  application code and its unit tests (*_test.go)
test/                  test scripts outside of go test
  test-debian.sh       builds the Linux binary and opens a Debian container
  Dockerfile           Debian image used by test-debian.sh
  testenv/             sets up a disposable test server (see test/testenv/README.md)
packaging/nfpm.yaml    Debian package definition (name, maintainer, files)
docs/                  this documentation
.github/               CI and release workflows, version check script
bin/                   compiled binaries (generated, not in git)
dist/                  release archives and .deb packages (generated, not in git)
VERSION                release version, compiled into the binary
```

Source, tests and build output are kept apart: code in `cmd/` and
`internal/`, test scripts in `test/`, build products in `bin/` and
`dist/`. The unit tests live next to the code because Go requires that for
tests that use package internals.

### The source files

| File | Responsibility |
|---|---|
| `cli.go` | cobra commands, flags and all text output |
| `listfilter.go` | the `--only` areas and the filtering |
| `inventory.go` | collects everything server-wide, derives the findings |
| `users.go` | `/etc/passwd` and friends, protected and system users |
| `webservers.go` | Apache, nginx and Caddy site parsing |
| `services.go` | PHP-FPM pools and logrotate entries |
| `configs.go` | the text search over `/etc` |
| `etcrefs.go` | sudoers, cron, sshd, limits, aliases entries |
| `units.go` | systemd units, drop-ins, timers, user units, linger |
| `access.go` | SSH keys, ACLs, groups, Samba, basic auth, temporary files, mounts |
| `mysql.go` | `~/.my.cnf` logins, databases, tables, dumps |
| `activity.go` | DNS, access log and certificate check |
| `backup.go` | archive, manifest, checksums |
| `plan.go` | the generated removal script and the Markdown report |
| `tui.go` | the interactive interface (bubbletea) |

All system paths (`/home`, `/etc`, the backup directory, ...) are package
variables, which is what lets the unit tests redirect them into a
temporary directory.

## Make targets

```bash
make build         # current platform -> bin/usercleanup (default target)
make release       # all Linux and macOS targets -> bin/
make linux         # Linux amd64, 386, arm64, arm
make linux-amd64   # single architecture, also linux-386, linux-arm64, linux-arm
make macos         # macOS amd64 and arm64
make darwin-arm64  # single architecture, also darwin-amd64
make debian        # alias for linux, binaries only (also debian-amd64, ...)
make deb           # Debian packages for all Linux architectures -> dist/
make dist          # release + tar.gz archives, .deb packages and SHA256SUMS -> dist/
make lint          # gofmt check and go vet
make test          # unit tests (go test ./...)
make version       # print the version from VERSION
make clean         # remove bin/ and dist/
make deps          # go mod download and go mod tidy
make help          # list all targets
```

## Tests

### Unit tests

```bash
make test
```

The tests in `internal/usercleanup/*_test.go` point every system path into
a temporary directory, so they need neither root nor a Debian system and
run on macOS too.

### Debian container

```bash
./test/test-debian.sh
```

Callable from any directory. It cross-compiles
`bin/usercleanup-linux-amd64`, builds the image from `test/Dockerfile`,
and opens a shell in a container with the binary mounted at
`/app/usercleanup`. By hand:

```bash
make linux-amd64
docker build -t usercleanup-debian-test -f test/Dockerfile test
docker run --rm -it \
    -v "$(pwd)/bin/usercleanup-linux-amd64:/app/usercleanup" \
    usercleanup-debian-test
```

### Test server

`test/testenv/testenv.sh` creates users, sites, PHP-FPM pools, cron,
sudoers and systemd units with deliberate problem cases on a
**disposable** Debian or Ubuntu server, and removes them again. Details in
[../test/testenv/README.md](../test/testenv/README.md).

```bash
sudo ./test/testenv/testenv.sh setup
usercleanup list
sudo ./test/testenv/testenv.sh teardown
```

## Conventions

- `make lint` (gofmt + `go vet`) must be clean; CI runs it.
- Output is written through `io.Writer` parameters so tests can capture
  it.
- The tool must never delete anything: new removal logic belongs in the
  generated script, and anything that cannot be proven safe goes in as a
  comment.
- Shell scripts are checked with shellcheck in CI.

## Versioning and releases

The version lives in `VERSION` (`MAJOR.MINOR.PATCH`) and is compiled into
the binary via `-ldflags "-X main.version=..."`, so `usercleanup
--version` reports it; it is also the Debian package version.

`make dist` builds everything into `dist/`:

- `usercleanup-<os>-<arch>-<version>.tar.gz` for Linux (amd64, 386,
  arm64, arm) and macOS (amd64, arm64)
- `usercleanup_<version>_<arch>.deb` for Debian/Ubuntu (amd64, i386,
  arm64, armhf)
- `SHA256SUMS` over all of them

The Linux arm binary is built for ARMv7 (`GOARM=7`), matching Debian
`armhf`.

### GitHub Actions

| Workflow | Trigger | Does |
|---|---|---|
| CI (`.github/workflows/ci.yml`) | every push and pull request | `make lint`, `make test`, `make release`, `make deb`, installs and removes the amd64 package on the runner, shellcheck over the scripts in `test/` and `.github/scripts/` |
| Version bumped (job in CI) | pull requests into `main` | fails unless `VERSION` is higher than on `main` and no tag `v<VERSION>` exists yet (`.github/scripts/check-version.sh`) |
| Release (`.github/workflows/release.yml`) | every push to `main` | builds all platforms, tags `v<VERSION>`, publishes a GitHub release with the archives and packages from `dist/` |

### Releasing

1. Raise `VERSION` on `develop`.
2. Open a pull request from `develop` into `main`.
3. Merge it once CI is green — the release workflow tags and publishes.
