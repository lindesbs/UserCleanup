# Troubleshooting

## "User X is not in /etc/passwd but known to the system (LDAP, SSSD, NIS or winbind?)"

The account comes from a directory service. `userdel` cannot remove it and
neither can UserCleanup — remove it in the directory service, then run
`usercleanup check` to clean up what it left behind locally.

## "Plesk manages this server: remove users in the panel, not by hand"

A hosting panel owns its users. Removing one by hand leaves the panel's
database claiming an account that no longer exists. Remove it in the
panel. The generated script aborts here unless `FORCE=1` is set; only do
that if you know the panel does not manage this particular account.

## `plan` says there is no backup

`plan` refuses without one. Run `usercleanup backup <user>` first, or
point at an existing archive with `--backup <archive>`.

## `plan` refuses a system or service user

Intentional: UID < 1000 and service accounts (and the protected accounts
reported by `list` as "Protected") are never planned for removal. Remove
them with the package that created them.

## `plan -o file` fails although the file is "just old"

An existing file is never overwritten, because its content could be
swapped between your review and the run. Use a new name or delete the old
file yourself.

## MySQL: "not checked: ..." or the finding `mysql_unreachable`

Either no `mysql`/`mariadb` client is installed, the server is down, or
the credentials in that `~/.my.cnf` no longer work. Everything else still
works; only the databases of that login are missing from the output, from
the backup and from the generated commands — check them by hand before
removing the user.

## The finding `mysql_cnf_readable`

A `~/.my.cnf` holding a password is readable by everyone. Fix it
regardless of any cleanup: `chmod 600 ~/.my.cnf`.

## Sites appear under "Sites without a known owner"

Neither a suexec user, nor the document root's owner, nor a PHP-FPM pool
identified a user. Typical for static sites in `/var/www` owned by root.
Decide by hand; they are never removed with a user.

## A site or pool is marked "shared"

More than one account uses it. UserCleanup will not remove it with one of
them — the generated script lists the lines so you can edit the file
yourself.

## The script stops at the `lsattr` check

Immutable or append-only files are in the directories it would remove.
That check is never skipped, not even with `FORCE=1`: inspect the files
(`lsattr -R <dir>`), clear the attribute (`chattr -i <file>`) if the file
really should go, then run the script again.

## The script stops because the user is logged in

`who` shows a session. End it (or let it end) and run again, or set
`FORCE=1` if you are certain — removing the home of a live session loses
whatever that session was writing.

## `list` is slow

The MySQL queries and the text search over `/etc` are the expensive parts.
Limit the areas: `usercleanup list --only users,sites` skips the database
queries entirely. A single user (`usercleanup list bob`) is much faster
than the whole server.

## Output has no colors

Colors are disabled automatically when stdout is not a terminal (pipes,
cron, redirections). Use `--json` for machine-readable output.

## Things UserCleanup deliberately does not find

Application level data: entries in a web application's own database, API
tokens, external services, backups made by other tools, and anything
outside `/etc`, the home, `/var/www`, `/srv` and the user's own
directories. The `/etc` text search is the catch-all, and everything it
finds lands in the script as a comment.
