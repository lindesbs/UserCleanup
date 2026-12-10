# Installation

UserCleanup is a single static binary without runtime dependencies. The
optional helpers it calls (`mysql`/`mariadb`, `getfacl`, `pdbedit`,
`lsattr`) are only needed for the matching feature; if one is missing,
that area is reported as "not checked" instead of failing.

Supported targets: Linux `amd64`, `386`, `arm64`, `arm` (ARMv7/armhf) and
macOS `amd64`, `arm64`. The scanning features target Debian and Ubuntu
layouts; on macOS the binary builds and runs but finds little.

## Debian package (Debian, Ubuntu)

Download the `.deb` for your architecture (`amd64`, `arm64`, `armhf`,
`i386`) and `SHA256SUMS` from the
[releases](https://github.com/lindesbs/UserCleanup/releases):

```bash
sha256sum -c --ignore-missing SHA256SUMS
sudo apt install ./usercleanup_<version>_amd64.deb
usercleanup --version
```

The package installs:

| Path | Contents |
|---|---|
| `/usr/bin/usercleanup` | the binary |
| `/usr/share/doc/usercleanup/` | README and license |

Backups are not part of the package; they are created on demand in
`/var/backups/usercleanup`.

## Archive (Linux, macOS)

```bash
sha256sum -c --ignore-missing SHA256SUMS
tar -xzf usercleanup-linux-amd64-<version>.tar.gz
sudo install -m 0755 usercleanup-linux-amd64 /usr/local/bin/usercleanup
```

## From source

Requires Go 1.24 or later:

```bash
git clone https://github.com/lindesbs/UserCleanup.git
cd UserCleanup
make build            # -> bin/usercleanup
```

Build a package and install it on a server:

```bash
make deb
scp dist/usercleanup_<version>_amd64.deb user@server:/tmp/
ssh user@server sudo apt install /tmp/usercleanup_<version>_amd64.deb
```

A plain `go build ./cmd/usercleanup` also works; the binary then reports
the version `dev` because the version is injected by the Makefile via
`-ldflags "-X main.version=$(cat VERSION)"`.

## Upgrade

Install the newer package over the old one (`sudo apt install ./...deb`).
Nothing else is carried over: UserCleanup keeps no state and no
configuration file. Existing backups stay where they are.

## Removal

```bash
sudo apt remove usercleanup          # keeps /var/backups/usercleanup
sudo apt purge usercleanup           # same; backups are never package files
```

Backups in `/var/backups/usercleanup` are never removed by the package
manager. Delete them yourself once you no longer need them.

## Running it

Run `list`, `backup`, `plan`, `check`, `report` and `tui` as root, so all
files in `/etc` and in the homes can be read. `backup` requires root unless
`--dry-run` is given. As a normal user the commands still run but silently
miss everything they cannot read.
