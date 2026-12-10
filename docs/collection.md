# What UserCleanup collects

Everything below is read-only. UserCleanup parses the configuration files
of the services it knows, assigns each entry to a user, and additionally
does a plain text search over `/etc` for the user's name so that services
it does not parse are at least reported.

## Sources and assignment

| Source | Files | Assigned to a user by |
|---|---|---|
| Apache | `/etc/apache2/sites-available`, `sites-enabled`, `/etc/httpd/conf.d` | `SuexecUserGroup`/`AssignUserID`, `DocumentRoot` in the home, PHP-FPM socket of the user's pool |
| nginx | `/etc/nginx/sites-available`, `sites-enabled`, `conf.d` | `root` in the home, `fastcgi_pass` to the user's pool |
| Caddy | `/etc/caddy/Caddyfile` and its imports | `root` in the home, `php_fastcgi` to the user's pool |
| PHP-FPM | `/etc/php/*/fpm/pool.d`, `/etc/php-fpm.d` | `user =` of the pool |
| logrotate | `/etc/logrotate.conf`, `/etc/logrotate.d` | `su`/`create` user, log directory in the home or owned by the user |
| systemd | `/etc/systemd/system/*.service`, drop-ins `*.service.d/*.conf`, timers | `User=`, or `WorkingDirectory=`/`ExecStart=`/`EnvironmentFile=` in the home |
| systemd user services | `~/.config/systemd/user`, `/var/lib/systemd/linger` | home, linger file |
| sudo | `/etc/sudoers`, `/etc/sudoers.d` | user specifications, `User_Alias`, `Defaults:user` |
| cron | `/etc/crontab`, `/etc/cron.d`, `/var/spool/cron/crontabs/<user>` | user column of each job, file name |
| SSH | `/etc/ssh/sshd_config`, `sshd_config.d` | `AllowUsers`, `DenyUsers`, `Match User` |
| limits | `/etc/security/limits.conf`, `limits.d` | domain column |
| mail | `/etc/aliases`, `/var/mail/<user>` | alias name and local targets, spool file |
| MySQL/MariaDB | `~/.my.cnf` (`[client]`, `[mysql]`) | the login in the user's home; databases and tables it can see (`information_schema`) |
| SSH keys | `~/.ssh/*.pub` and `authorized_keys` of the user, `authorized_keys` of all other accounts, `/etc/ssh/authorized_keys/*` | the same key in another account |
| ACLs | `getfacl -R` over `/var/www` and `/srv` | `user:<name>` entries (numeric ones of deleted users are findings) |
| Groups | `/etc/group` | groups with no other member or primary user, not named after the user |
| Samba | `pdbedit -L` | user name |
| Basic auth | files of `AuthUserFile` / `auth_basic_user_file` in site configs | login with the user's name |
| Temporary files | `/tmp`, `/var/tmp`, `/dev/shm` | owner UID |
| Mounts | `/proc/self/mountinfo` | mount points in the home or the user's directories |
| Anything else | text search over `/etc` | the user's name appears in a line |

FTP logins (vsftpd `user_list`, pure-ftpd and proftpd password files) are
found by the text search rather than parsed.

## Sites, pools and ownership

A site belongs to the user of its PHP-FPM pool only if neither a suexec
user nor the owner of the document root identifies it. A pool that is used
by sites of other users is reported as `pool_shared` and is never removed
together with its owner.

Directories outside the home that the user owns (webroots below
`/var/www`, log directories) are backed up and removed with the user.
Sites that cannot be assigned to anybody are listed separately as "sites
without a known owner" — decide those by hand.

## MySQL / MariaDB

UserCleanup reads host, port, socket, user and password from the user's
`~/.my.cnf` and runs the `mysql` client (or `mariadb`) with a *temporary
option file that holds only those values*, so options such as `plugin-dir`
from the user's file are never applied while running as root. Passwords
are never printed.

- Table sizes are data length plus index length; row counts are estimates
  for InnoDB (from `information_schema`).
- A login with privileges on **all** databases (an admin login) is listed,
  but its databases are not assigned to the user, not dumped, and appear
  only as comments in the generated commands.
- A database that another user's `~/.my.cnf` can also reach is marked as
  shared and is never dropped automatically.
- If the server cannot be reached or no client is installed, this is shown
  as a note and recorded as the finding `mysql_unreachable`.

## Accounts from a directory service

If `list` cannot find a user but `getent passwd` can, the account comes
from LDAP, SSSD, NIS or winbind. `userdel` cannot remove it; UserCleanup
says so and stops.

## Hosting panels

If Plesk, ISPConfig, Froxlor, cPanel or a similar panel is installed,
`list` prints a warning and the generated commands abort unless `FORCE=1`
is set — the panel owns its users and must remove them itself, otherwise
its database and the system drift apart.

## Findings

Findings are orphaned or broken entries: things that are already wrong on
the server, independent of any removal you plan. `usercleanup check` exits
with status 1 when there are any.

| Kind | Meaning |
|---|---|
| `orphan_home` | a directory in `/home` with no matching account |
| `pool_user_missing` | PHP-FPM pool runs as a missing user; php-fpm will not start |
| `pool_chdir_missing` | the pool's `chdir` does not exist |
| `pool_shared` | the pool of one user is also used by another user's site |
| `site_in_orphan_home` | document root lies in an orphaned home |
| `site_root_missing` | document root does not exist |
| `site_user_missing` | site runs as a missing user |
| `site_pool_missing` | no PHP-FPM pool listens on the socket or port the site uses |
| `logrotate_user_missing` | logrotate entry names a missing user; logrotate will fail |
| `logrotate_in_orphan_home` | rotated path lies in an orphaned home |
| `logrotate_path_missing` | the directory of the rotated path does not exist |
| `unit_user_missing` | systemd unit runs as a missing user |
| `unit_in_orphan_home` | systemd unit uses files in an orphaned home |
| `ref_user_missing` | sudoers, cron, sshd, limits, aliases, logrotate or PHP entry for a missing user — a new user with that name would inherit it |
| `linger_user_missing` | lingering enabled for a missing user |
| `acl_user_missing` | ACL entry for a UID without an account — a new user with that UID would inherit the access |
| `samba_user_missing` | Samba account without a system account |
| `mysql_unreachable` | the login from a `~/.my.cnf` failed or no client is installed |
| `mysql_cnf_readable` | a `~/.my.cnf` is readable by everyone although it holds a password |

Each finding carries the file (and line, where there is one) plus a one
line explanation, in text output and in `--json`.
