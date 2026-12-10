# Retiring an account, end to end

A procedure that keeps you able to undo every step until the last one.

## 1. See what the account owns

```bash
sudo usercleanup list bob
```

Read it fully. Pay attention to:

- **enabled systemd units** — "Runs enabled services: check before
  removing this user" means something productive may still run;
- **shared** pools, sites and databases — they belong to more than one
  account and will not be removed automatically;
- **SSH keys that also open other accounts** — removing the account does
  not remove that access;
- **directories outside the home** — they will be removed with the user.

## 2. Check whether the sites are still used

```bash
sudo usercleanup activity bob
```

DNS pointing elsewhere plus an access log untouched for months is a good
sign the site has moved away. Behind a CDN or NAT, DNS says nothing —
judge by the log instead.

## 3. Back it up

```bash
sudo usercleanup backup bob
sudo usercleanup backup bob --dry-run    # to see what it would contain first
```

Verify the archive before you rely on it:

```bash
cd /var/backups/usercleanup && sha256sum -c bob-<time>.sha256
```

## 4. Generate the commands and read them

```bash
sudo usercleanup plan bob -o remove-bob.sh
less remove-bob.sh
```

Everything commented out is a decision left to you — shared files, vendor
units, foreign SSH keys, shared databases. Handle those by hand, now or
later.

## 5. Dry run, then run

```bash
DRY_RUN=1 sh remove-bob.sh
sudo sh remove-bob.sh
```

The script verifies the backup checksum, refuses to continue when a
hosting panel is installed or the user is logged in (unless `FORCE=1`),
and always stops on immutable files.

## 6. Keep a record

```bash
sudo usercleanup report bob -o report-bob.md
```

Account, inventory, backup checksums and the executed commands in one
Markdown file — useful for customer records and data protection
documentation. Generate it before the removal if you want the inventory in
it to be complete.

## 7. Verify afterwards

```bash
sudo usercleanup check
```

Exit status 0 means nothing orphaned was left behind. Keep this in cron to
catch half-removed accounts in the future:

```cron
30 4 * * * /usr/bin/usercleanup check
```

## If something went wrong

Restore from the archive — see
[removal.md](removal.md#restoring-a-backup). The account entries are in
the `.manifest.json`; restore them with the original UID and GID so the
unpacked files belong to the right user again.
