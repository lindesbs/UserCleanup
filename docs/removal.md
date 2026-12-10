# The generated removal script

`usercleanup plan <user>` prints a shell script; it never runs it. The
script is meant to be read before it is run — it is the actual review
step, and it marks everything it is not sure about as a comment instead of
guessing.

```bash
usercleanup backup bob                 # required: plan refuses without one
usercleanup plan bob -o remove-bob.sh  # never overwrites an existing file
less remove-bob.sh                     # read it
DRY_RUN=1 sh remove-bob.sh             # run the checks, print what would change
sudo sh remove-bob.sh                  # do it
```

## Switches

| Variable | Effect |
|---|---|
| `DRY_RUN=1` | Run the safety checks and print the commands that would change something, without changing anything. |
| `FORCE=1` | Skip the checks that may be skipped (hosting panel, active login). The immutable-file check is never skipped. |

The script logs its start and exit status to syslog via
`logger -t usercleanup`.

## Steps

1. **Verify the backup** — the `.sha256` of the referenced archive is
   checked first. Then the preconditions: a hosting panel or an active
   login of the user (`who`) stops the script unless `FORCE=1`; immutable
   or append-only files (`lsattr`) in the directories to be removed always
   stop it.

2. **Per service, config first, then reload** — web servers, then PHP-FPM,
   then logrotate: files that contain only blocks of this user are
   removed (together with the `sites-enabled` symlink), then the service's
   config test runs and the service is reloaded.
   Blocks inside files shared with other users or sites, and the main
   `Caddyfile`, are *not* edited: they are listed with their line numbers
   for you to edit by hand, and the test and reload of that service are
   commented out too, so you do not reload a half-edited config.
   The same applies to `sudoers`, cron, `sshd` and `limits` drop-in files
   and to single lines in `/etc/sudoers`, `/etc/crontab`, `sshd_config`
   and `/etc/aliases` (validated with `visudo -c`, `sshd -t`,
   `newaliases`).

3. **Other files in `/etc`** that mention the user (from the text search)
   — always commented out, because UserCleanup does not know their syntax.

4. **MySQL** — `DROP DATABASE IF EXISTS` for the databases of the user's
   login and `DROP USER IF EXISTS` for the login itself, executed with
   root's own MySQL access (`mysql -e ...`, with `-h`/`-P` or `-S` taken
   from root's `~/.my.cnf`). Databases that are shared with another user,
   not contained in the backup, or only seen through a login with
   privileges on all databases, appear as comments only.

5. **Access outside the account** — done *before* `userdel`, while the name
   still resolves: SSH keys of the user in other accounts (commented `sed`
   commands), `setfacl -x` for ACL entries, `pdbedit -x` for Samba, basic
   auth logins (commented `htpasswd -D`), and `setquota ... 0 0 0 0` if
   user quotas are enabled.

6. **The account itself** — stop and remove the user's systemd units and
   timers (overrides of vendor units and root services that merely use the
   user's files are comments), disable lingering, stop the user's
   processes, remove the crontab, `userdel`, then remove the home
   directory — only if it is exactly `/home/<user>` and not shared with
   another account — and the directories outside the home owned by the
   user plus their temporary files, all with
   `rm -rf --one-file-system`. A directory that contains a mount point is
   only listed as a comment. On ZFS and btrfs a snapshot is taken before
   the deletion, in addition to the tar backup. Groups that are empty
   afterwards are listed for `groupdel`.

## Why so many comments

A commented command means "this is probably right, but UserCleanup cannot
prove it is safe": shared files, vendor units, shared databases, keys in
foreign accounts. Read the comment, decide, uncomment or do it by hand.
Running the script as-is never touches those.

## Restoring a backup

```bash
tar -xzpf /var/backups/usercleanup/<user>-<time>.tar.gz -C /
```

`-p` preserves permissions; owners are preserved because the archive was
written as root. The account itself is *not* recreated by `tar`: take the
`passwd`, `shadow`, `group`, `gshadow`, `subuid` and `subgid` entries from
`<user>-<time>.manifest.json` and put them back, keeping the original UID
and GID so that the restored files belong to the right account again.

The database dump, if there is one, is restored separately:

```bash
zcat /var/backups/usercleanup/<user>-<time>.mysql.sql.gz | mysql
```

Check the archive before relying on it:

```bash
cd /var/backups/usercleanup && sha256sum -c <user>-<time>.sha256
```

Shared `/etc` files in the archive (`/etc/crontab`, `/etc/aliases`, ...)
also hold entries of other users: restoring them wholesale would undo
later changes. The generated script therefore ends with a ready-made
restore line that excludes exactly those files, plus a `diff` command to
compare one of them by hand:

```bash
# Restore files:   tar -xzpf <archive> -C / --exclude=etc/crontab ...
tar -xzf <archive> -O etc/crontab | diff - /etc/crontab
```

Use the line from the script rather than the generic one above when you
still have it — it already knows which files were shared.
