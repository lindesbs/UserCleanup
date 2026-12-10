# UserCleanup

[![CI](https://github.com/lindesbs/UserCleanup/actions/workflows/ci.yml/badge.svg)](https://github.com/lindesbs/UserCleanup/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

UserCleanup is a CLI tool for cleaning up user accounts on Debian and Ubuntu
servers. It shows each user together with everything that belongs to them
(web server sites, PHP-FPM pools, logrotate, systemd, cron, sudoers, MySQL
databases and other files in `/etc`), finds orphaned or broken entries,
creates backups and generates the shell commands to remove a user.

**It never deletes anything itself.** The administrator reviews the
generated commands and runs them.

## Why

Removing a user with `userdel -r` leaves the server behind in pieces: an
Apache vhost pointing at a document root that no longer exists, a PHP-FPM
pool that keeps php-fpm from starting, a cron entry that a future user
with the same name would inherit, a database nobody dares to drop, an SSH
key still opening another account. UserCleanup finds all of it first,
backs it up, and hands you a script you can read before anything changes.

## Features

- List users with their Apache, nginx and Caddy sites, PHP-FPM pools,
  logrotate entries, systemd units, cron jobs and other files in `/etc`
- Find orphaned or broken entries (homes without a user, pools or sites of
  deleted users, missing document roots, ...)
- Show the MySQL/MariaDB databases and tables of a user's `~/.my.cnf` login
- Back up a user into a checksummed `tar.gz` with a JSON manifest (plus a
  `mysqldump` if the user has a MySQL login)
- Generate a reviewable shell script that removes a user and their entries
- Find access that outlives the account: SSH keys in other accounts'
  `authorized_keys`, ACL entries, Samba and basic auth logins, groups only
  the user is in, temporary files, mount points in the home
- `check` for monitoring (exit status 1 if there are findings), `activity`
  to see whether sites are still used (DNS, access log, certificate) and
  `report` for a Markdown record of a removal
- JSON output and filtering by area (`list --only`)
- Interactive terminal interface (`usercleanup tui`)

## Installation

Download the `.deb` for your architecture (`amd64`, `arm64`, `armhf`,
`i386`) and `SHA256SUMS` from the
[releases](https://github.com/lindesbs/UserCleanup/releases):

```bash
sha256sum -c --ignore-missing SHA256SUMS
sudo apt install ./usercleanup_<version>_amd64.deb
usercleanup --version
```

Archives for Linux and macOS, and building from source, are described in
[docs/installation.md](docs/installation.md).

## Quick start

```bash
sudo usercleanup list                 # everything, per user, plus the findings
sudo usercleanup list bob             # one user
sudo usercleanup list --only findings # just what is already broken
sudo usercleanup activity bob         # are bob's sites still used?

sudo usercleanup backup bob           # -> /var/backups/usercleanup/bob-<time>.tar.gz
sudo usercleanup plan bob -o remove-bob.sh
less remove-bob.sh                    # the review step
DRY_RUN=1 sh remove-bob.sh            # what would change
sudo sh remove-bob.sh                 # do it

sudo usercleanup check                # exit status 1 if anything is orphaned
sudo usercleanup tui                  # browse it all interactively
```

Run the commands as root so all files in `/etc` and in the homes can be
read; `backup` requires it (except with `--dry-run`).

The full procedure for retiring an account is in
[docs/workflow.md](docs/workflow.md).

## How it stays safe

- Only `backup` writes anything, and only into the backup directory;
  `plan -o` and `report -o` write the file you name, and `plan -o` never
  overwrites an existing one.
- `plan` requires an existing, checksummed backup and refuses system and
  service users.
- The generated script verifies the backup checksum before the first
  change, aborts when a hosting panel is installed or the user is logged
  in (`FORCE=1` overrides), and always aborts on immutable files.
- Everything that cannot be proven safe — shared config blocks, shared
  databases, vendor systemd units, SSH keys in foreign accounts — is
  printed as a comment for you to decide, never executed.
- Home directories are only removed when the home is exactly
  `/home/<user>` and not shared with another account; removals use
  `rm -rf --one-file-system`, and on ZFS or btrfs a snapshot is taken
  first.

## Documentation

| Document | Contents |
|---|---|
| [docs/installation.md](docs/installation.md) | Package, archive, source, upgrade, removal |
| [docs/commands.md](docs/commands.md) | Every command, flag, exit status and the JSON output |
| [docs/collection.md](docs/collection.md) | What is scanned, how entries are assigned, MySQL handling, all findings |
| [docs/removal.md](docs/removal.md) | The generated script step by step, and restoring a backup |
| [docs/tui.md](docs/tui.md) | Screens, tabs and key bindings of the TUI |
| [docs/workflow.md](docs/workflow.md) | Retiring an account, end to end |
| [docs/development.md](docs/development.md) | Layout, make targets, tests, release process |
| [docs/troubleshooting.md](docs/troubleshooting.md) | Common messages and what to do |

Planned features: [ROADMAP.md](ROADMAP.md).

## Development

```bash
make build    # -> bin/usercleanup
make lint     # gofmt check and go vet
make test     # unit tests
make dist     # archives, .deb packages and SHA256SUMS -> dist/
make help     # all targets
```

Requires Go 1.24 or later. Details, project layout and the release process
are in [docs/development.md](docs/development.md).

## License

UserCleanup is licensed under the MIT License, see [LICENSE](LICENSE).
