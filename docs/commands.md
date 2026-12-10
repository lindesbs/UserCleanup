# Command reference

```
usercleanup [command] [flags]
```

| Command | Purpose | Writes anything? |
|---|---|---|
| [`list`](#list) | Users with everything that belongs to them, plus findings | no |
| [`check`](#check) | Findings only, exit status 1 if there are any | no |
| [`activity`](#activity) | Is a site still used? DNS, access log, certificate | no |
| [`backup`](#backup) | Archive of a user with manifest and checksum | backup directory |
| [`plan`](#plan) | The shell commands that would remove the user | only with `-o` |
| [`report`](#report) | Markdown record of account, backup and commands | only with `-o` |
| [`tui`](#tui) | Interactive browser over all of the above | backup, `-o` file |

## Global flags

| Flag | Default | Meaning |
|---|---|---|
| `-b`, `--backup-dir <dir>` | `/var/backups/usercleanup` | Absolute backup directory. Must not be inside a user's home, otherwise the backup would be removed with the user. |
| `-s`, `--system-users` | off | Include system users (UID < 1000) in `list`. |
| `--version` | | Print the version and exit. |
| `-h`, `--help` | | Help for `usercleanup` or for a command. |

## list

```
usercleanup list [username] [--only <areas>] [--json] [-s]
```

Without a username it lists all non-system users, then the sites that
could not be assigned to any user, then the orphaned or broken entries.
With a username only that user is shown (even a system user, and even if
the selected areas are empty for them).

Printed per user: account data (UID/GID, home, shell, whether a login is
possible, whether the account is protected), web sites with their document
root, PHP backend and config file including line range, PHP-FPM pools,
systemd units and timers, systemd user services and linger, the crontab,
MySQL databases and tables, entries in `/etc`, directories outside the
home, mount points, temporary files, SSH keys that also open other
accounts, ACL entries, groups only this user is in, Samba and basic auth
logins, logrotate entries, and other files in `/etc` that mention the name.

### `--only <areas>`

Comma separated, repeatable. Users with nothing in the selected areas are
left out (unless a username was given), which makes `--only` a fast way to
answer one question across the whole server.

| Area | Shows |
|---|---|
| `users` | account data: UID/GID, home, shell, login |
| `sites` | web sites of all servers |
| `apache` | Apache sites |
| `nginx` | nginx sites |
| `caddy` | Caddy sites |
| `php` | PHP-FPM pools |
| `systemd` | systemd units, user units and linger |
| `cron` | crontab and cron entries in `/etc` |
| `etc` | all entries in `/etc` (sudoers, cron, sshd, limits, aliases) |
| `sudoers` | sudoers entries |
| `sshd` | sshd entries |
| `limits` | limits entries |
| `aliases` | mail aliases |
| `logrotate` | logrotate entries |
| `mysql` | MySQL databases and tables of the login in `~/.my.cnf` |
| `dirs` | directories outside the home, mount points and temporary files |
| `access` | SSH keys in other accounts, ACL entries, groups, Samba and basic auth logins |
| `files` | other files in `/etc` that mention the user |
| `unowned` | sites without a known owner |
| `findings` | orphaned or broken entries |

An unknown area is an error listing all valid ones. Shell completion for
`--only` is registered, so `usercleanup list --only <TAB>` works wherever
cobra completions are installed.

Leaving out `mysql` (and `findings`) skips the database queries entirely,
which is the slow part on a busy server.

```bash
usercleanup list --only users            # accounts only
usercleanup list --only mysql            # databases and tables
usercleanup list --only apache,php       # Apache sites and their pools
usercleanup list --only findings         # orphaned or broken entries
usercleanup list bob --only systemd,cron
```

### `--json`

Prints the same data as one JSON object, indented two spaces:

```jsonc
{
  "users": [ { /* account fields and the selected areas */ } ],
  "unowned_sites": [ /* only in the overview, when sites are selected */ ],
  "findings":      [ /* only in the overview, with --only findings or unfiltered */ ],
  "panels":        [ "Plesk" ]            // omitted when no panel was found
}
```

`unowned_sites` and `findings` are omitted when a username was given,
because they are properties of the server and not of one user.

## check

```
usercleanup check [--json]
```

Prints the orphaned or broken entries, like `list --only findings`, and
exits with status 1 if there are any, 0 if not. Made for cron mails and
monitoring (Icinga, Nagios):

```bash
30 4 * * * /usr/bin/usercleanup check
```

## activity

```
usercleanup activity [username]
```

For each site (of a user, or of all users) it shows whether the site's
names still resolve to this server, when its access log was last written,
and when its TLS certificate expires. Use it to tell a retired site from
an idle one before you remove anything.

Behind NAT, a load balancer or a CDN the names resolve to other addresses
although the site is served here — the output says where a name points so
you can judge that yourself.

## backup

```
usercleanup backup <username> [--dry-run] [-b <dir>]
```

Requires root unless `--dry-run` is given. Writes into the backup
directory (created with mode `0700`):

| File | Contents |
|---|---|
| `<user>-<time>.tar.gz` | home, config files, crontab, mail spool, directories outside the home — owners and permissions preserved |
| `<user>-<time>.manifest.json` | what was saved, plus the `passwd`, `shadow`, `group`, `gshadow`, `subuid` and `subgid` entries of the account |
| `<user>-<time>.sha256` | checksums of the archive and the dump |
| `<user>-<time>.mysql.sql.gz` | `mysqldump` of the databases of the user's `~/.my.cnf` login, if there is one |

`--dry-run` only prints what would be saved and writes nothing.

Restore: see [removal.md](removal.md#restoring-a-backup).

## plan

```
usercleanup plan <username> [-o <file>] [--backup <archive>]
```

Alias: `usercleanup delete` — it still only prints commands.

Prints a shell script that would remove the user. Nothing is executed. A
backup must exist; the newest archive of that user in the backup directory
is used unless `--backup` names one. System and service users are refused.

| Flag | Meaning |
|---|---|
| `-o`, `--output <file>` | Write to this file (mode `0600`) instead of stdout. An existing file is never overwritten, so nobody can swap the script between review and run. |
| `--backup <archive>` | Reference this archive instead of the newest one. |

```bash
usercleanup plan bob -o remove-bob.sh
less remove-bob.sh                 # review it — this is the actual safety step
DRY_RUN=1 sh remove-bob.sh         # print what would change
sudo sh remove-bob.sh              # run it
```

What the script does, step by step, and the `DRY_RUN` / `FORCE` switches:
[removal.md](removal.md).

## report

```
usercleanup report <username> [-o <file>] [--backup <archive>]
```

Writes a Markdown report: the account, everything that belongs to it, the
backup with its checksums and the generated commands. Intended as a record
of a removal for customers or data protection documentation. Unlike
`plan -o`, an existing file *is* overwritten.

## tui

```
usercleanup tui          # alias: usercleanup ui
```

Interactive interface over the same data. See [tui.md](tui.md).

## Exit status

| Status | Meaning |
|---|---|
| 0 | success; for `check`: no findings |
| 1 | an error (message on stderr), or `check` found orphaned or broken entries |
