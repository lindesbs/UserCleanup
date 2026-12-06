package usercleanup

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// shellQuote quotes a string for POSIX sh
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// serviceChanges collects the commands for one service
type serviceChanges struct {
	title  string
	test   string
	reload string
	live   []string // commands for files that only belong to the user
	manual []string // comments for blocks in shared files
}

// serviceFor returns the key and an empty change set for a config block
func serviceFor(kind, version string) (string, *serviceChanges) {
	switch kind {
	case "apache":
		return kind, &serviceChanges{title: "Apache", test: "apache2ctl configtest", reload: "systemctl reload apache2"}
	case "nginx":
		return kind, &serviceChanges{title: "nginx", test: "nginx -t", reload: "systemctl reload nginx"}
	case "caddy":
		return kind, &serviceChanges{title: "Caddy",
			test:   "caddy validate --config " + shellQuote(filepath.Join(etcDir, "caddy", "Caddyfile")) + " --adapter caddyfile",
			reload: "systemctl reload caddy"}
	case "php":
		if version == "" {
			return "php", &serviceChanges{title: "PHP-FPM", test: "php-fpm -t", reload: "systemctl reload php-fpm"}
		}
		return "php" + version, &serviceChanges{title: "PHP-FPM " + version,
			test: "php-fpm" + version + " -t", reload: "systemctl reload php" + version + "-fpm"}
	case "sudoers":
		return kind, &serviceChanges{title: "sudo", test: "visudo -c"}
	case "cron":
		return kind, &serviceChanges{title: "System crontabs"}
	case "sshd":
		return kind, &serviceChanges{title: "SSH server", test: "sshd -t", reload: "systemctl reload ssh"}
	case "limits":
		return kind, &serviceChanges{title: "Resource limits"}
	case "aliases":
		return kind, &serviceChanges{title: "Mail aliases", test: "newaliases"}
	default:
		// Only a warning: errors of other entries (e.g. an su user that is
		// already gone) would otherwise stop the script halfway.
		conf := shellQuote(filepath.Join(etcDir, "logrotate.conf"))
		return "logrotate", &serviceChanges{title: "logrotate",
			test: "logrotate -d " + conf + " >/dev/null 2>&1 || echo \"WARNING: logrotate reports errors, check: logrotate -d " +
				strings.ReplaceAll(conf, "'", "") + "\" >&2"}
	}
}

// configChanges builds the per service commands to remove the user's
// sites, pools and logrotate entries
// The second result holds the files that are removed completely.
func configChanges(username string, inv *Inventory) ([]*serviceChanges, map[string]bool) {
	services := make(map[string]*serviceChanges)
	var order []string
	done := make(map[string]bool)

	add := func(kind, version, file string, line, endLine int, what, link, keep string, removable bool) {
		key, fresh := serviceFor(kind, version)
		svc := services[key]
		if svc == nil {
			svc = fresh
			services[key] = svc
			order = append(order, key)
		}
		if keep != "" {
			svc.manual = append(svc.manual, fmt.Sprintf("# %s lines %d-%d: %s is %s; keep it or move it to that user",
				shellQuote(file), line, endLine, what, keep))
			return
		}
		if removable {
			if done[file] {
				return
			}
			done[file] = true
			if link != "" {
				done[link] = true
				svc.live = append(svc.live, "rm -- "+shellQuote(link))
			}
			svc.live = append(svc.live, "rm -- "+shellQuote(file))
			return
		}
		lines := fmt.Sprintf("lines %d-%d", line, endLine)
		if line == endLine {
			lines = fmt.Sprintf("line %d", line)
		}
		svc.manual = append(svc.manual, fmt.Sprintf("# %s %s: %s (file is shared, remove or edit this by hand)",
			shellQuote(file), lines, what))
	}

	data := inv.For(username)
	for _, pool := range data.Pools {
		keep := ""
		if len(pool.UsedBy) > 0 {
			keep = "also used by " + strings.Join(pool.UsedBy, ", ")
		}
		add("php", pool.Version, pool.File, pool.Line, pool.EndLine, "pool ["+pool.Name+"]", "", keep,
			inv.dedicated(pool.File, username))
	}
	for _, site := range data.Sites {
		what := "site"
		if len(site.Names) > 0 {
			what += " " + strings.Join(site.Names, " ")
		}
		add(site.Server, "", site.File, site.Line, site.EndLine, what, site.EnabledLink, "",
			inv.dedicated(site.File, username))
	}
	for _, entry := range data.Logrotate {
		add("logrotate", "", entry.File, entry.Line, entry.EndLine, strings.Join(entry.Paths, " "), "", "",
			inv.dedicated(entry.File, username))
	}
	for _, ref := range data.Refs {
		add(ref.Kind, "", ref.File, ref.Line, ref.Line, ref.Text, "", "", inv.refRemovable(ref.File, username))
	}

	sort.SliceStable(order, func(i, j int) bool {
		// web servers first, so no site points to a removed pool
		rank := func(key string) int {
			switch {
			case key == "apache" || key == "nginx" || key == "caddy":
				return 0
			case strings.HasPrefix(key, "php"):
				return 1
			}
			return 2
		}
		return rank(order[i]) < rank(order[j])
	})
	result := make([]*serviceChanges, 0, len(order))
	for _, key := range order {
		result = append(result, services[key])
	}
	return result, done
}

// planForUser builds the commands for a user against a backup archive, or
// against the newest backup of the user if archive is empty. It returns
// the script and the archive used.
func planForUser(user *User, inv *Inventory, archive string) (string, string, error) {
	if reason := isProtected(user); reason != "" {
		return "", "", fmt.Errorf("refusing to generate delete commands: %s", reason)
	}
	if archive != "" {
		abs, err := filepath.Abs(archive)
		if err != nil {
			return "", "", fmt.Errorf("error resolving %s: %v", archive, err)
		}
		archive = abs
	} else {
		var err error
		if archive, err = latestBackup(user.Username, backupDir); err != nil {
			return "", "", fmt.Errorf("error looking for backups: %v", err)
		}
		if archive == "" {
			return "", "", fmt.Errorf("no backup of %s found in %s, run \"usercleanup backup %s\" first",
				user.Username, backupDir, user.Username)
		}
	}
	manifest, err := readManifest(archive)
	if err != nil {
		return "", "", fmt.Errorf("error reading manifest of %s: %v", archive, err)
	}
	script, err := buildDeletePlan(user, inv, archive, manifest)
	return script, archive, err
}

// buildDeletePlan returns a shell script with the commands to remove a
// user. Nothing is executed: the administrator reviews and runs it.
func buildDeletePlan(user *User, inv *Inventory, archivePath string, manifest *Manifest) (string, error) {
	if reason := isProtected(user); reason != "" {
		return "", fmt.Errorf("refusing to generate delete commands: %s", reason)
	}
	if manifest == nil || manifest.Username != user.Username {
		return "", fmt.Errorf("backup %s does not belong to %s", archivePath, user.Username)
	}

	var b strings.Builder
	// Text from the user (file names, ~/.my.cnf, database names) can hold
	// line breaks that would turn a comment into a command run as root
	breaks := strings.NewReplacer("\n", `\n`, "\r", `\r`)
	line := func(format string, args ...any) {
		b.WriteString(breaks.Replace(fmt.Sprintf(format, args...)) + "\n")
	}
	u := shellQuote(user.Username)
	hostname, _ := os.Hostname()
	step := 0
	section := func(title string, args ...any) {
		step++
		line("# %d. "+title, append([]any{step}, args...)...)
	}

	line("#!/bin/sh")
	line("# UserCleanup: commands to remove user %s", user.Username)
	line("# Generated %s on %s.", time.Now().Format(time.RFC3339), hostname)
	line("# usercleanup has not changed anything. Review every line, then run")
	line("# the commands yourself as root.")
	line("# Dry run: DRY_RUN=1 sh <file> runs the checks and only prints the changes.")
	line("# FORCE=1 skips the checks marked \"skip with FORCE=1\".")
	line("# Full log: sh -x <file> 2>&1 | tee remove-%s.log", user.Username)
	line("set -eu")
	line("target=%s", u)
	line("if [ -n \"${DRY_RUN:-}\" ]; then")
	line("\tfor cmd in %s; do", strings.Join(changingCommands, " "))
	line("\t\teval \"$cmd() { echo \\\"+ $cmd \\$*\\\"; }\"")
	line("\tdone")
	line("\techo \"Dry run: commands that change something are only printed\" >&2")
	line("fi")
	line("logger -t usercleanup \"remove $target: started${DRY_RUN:+ (dry run)}\" 2>/dev/null || true")
	line("trap 'logger -t usercleanup \"remove $target: exit status $?${DRY_RUN:+ (dry run)}\" 2>/dev/null || true' EXIT")
	line("")

	section("Verify the backup (%s)", filepath.Base(archivePath))
	if len(manifest.Skipped) > 0 {
		line("#    WARNING: %d entries were NOT backed up, see the manifest:", len(manifest.Skipped))
		for _, skipped := range manifest.Skipped {
			line("#      %s", skipped)
		}
	}
	line("(cd %s && sha256sum -c %s)", shellQuote(filepath.Dir(archivePath)),
		shellQuote(strings.TrimSuffix(filepath.Base(archivePath), ".tar.gz")+".sha256"))
	line("")

	data := inv.For(user.Username)
	home := filepath.Clean(user.HomeDir)
	homeOK, homeReason := homeIsRemovable(user, inv.All)
	homeOK = homeOK && exists(home)
	// Directories rm -rf may remove: no mount point may be inside
	var removeDirs []string
	for _, dir := range append([]string{home}, data.Dirs...) {
		if (dir != home || homeOK) && len(mountsUnder(inv.mounts, dir)) == 0 {
			removeDirs = append(removeDirs, dir)
		}
	}

	section("Checks before changing anything")
	if len(inv.Panels) > 0 {
		line("echo \"WARNING: %s manages this server; remove the user in the panel instead (skip with FORCE=1)\" >&2",
			strings.Join(inv.Panels, ", "))
		line("[ -n \"${FORCE:-}\" ] || exit 1")
	}
	line("if who | awk '{print $1}' | grep -qxF -- \"$target\"; then")
	line("\techo \"$target is logged in, see who (skip with FORCE=1)\" >&2")
	line("\t[ -n \"${FORCE:-}\" ] || exit 1")
	line("fi")
	if len(removeDirs) > 0 {
		quoted := make([]string, len(removeDirs))
		for i, dir := range removeDirs {
			quoted[i] = shellQuote(dir)
		}
		dirs := strings.Join(quoted, " ")
		line("# rm -rf stops halfway at immutable (chattr +i) or append-only (+a) files")
		line("if { lsattr -d -- %s; lsattr -Ra -- %s; } 2>/dev/null |", dirs, dirs)
		line("\tawk '$1 ~ /^[-a-zA-Z]+$/ && $1 ~ /[ia]/ && $NF !~ /\\/\\.\\.?$/ {print; f=1} END {exit !f}'; then")
		line("\techo \"Immutable or append-only files above: chattr -i -a them first\" >&2")
		line("\texit 1")
		line("fi")
	}
	line("")

	// A pool that stays because other sites use it still runs as this
	// user; after userdel php-fpm would refuse to start, taking down all
	// PHP sites. The script must not run until the admin resolved that.
	var blockers []*Pool
	for _, pool := range data.Pools {
		if len(pool.UsedBy) > 0 {
			blockers = append(blockers, pool)
		}
	}
	if len(blockers) > 0 {
		section("BLOCKER: PHP-FPM pools of %s are still used by other sites", user.Username)
		for _, pool := range blockers {
			line("#    %s lines %d-%d: pool [%s] runs as %s and is used by %s.", shellQuote(pool.File),
				pool.Line, pool.EndLine, pool.Name, pool.User, strings.Join(pool.UsedBy, ", "))
		}
		line("#    After userdel php-fpm would no longer start. First change user, group")
		line("#    and paths (error_log, open_basedir, chdir) of these pools to the other")
		line("#    user, or move those sites to another pool. Then delete these lines.")
		line("echo \"Blocked: PHP-FPM pool still used by other sites, see step %d\" >&2", step)
		line("exit 1")
		line("")
	}

	// Configs go first: a PHP-FPM pool or vhost of a deleted user stops
	// the whole service on its next reload.
	changes, removed := configChanges(user.Username, inv)
	for _, unit := range data.Units {
		if !unit.DropIn && unit.User == user.Username {
			removed[unit.File] = true
			if unit.Timer != "" {
				removed[unit.Timer] = true
			}
		}
	}
	for _, svc := range changes {
		section("%s configuration", svc.title)
		for _, cmd := range svc.manual {
			line("%s", cmd)
		}
		for _, cmd := range svc.live {
			line("%s", cmd)
		}
		prefix := ""
		if len(svc.live) == 0 {
			prefix = "# "
		}
		if svc.test != "" {
			line("%s%s", prefix, svc.test)
		}
		if svc.reload != "" {
			line("%s%s", prefix, svc.reload)
		}
		line("")
	}

	known := make(map[string]bool)
	for _, file := range data.Files() {
		known[file] = true
	}
	var others []string
	for _, config := range user.Configs {
		if !known[config] {
			others = append(others, config)
		}
	}
	if len(others) > 0 {
		section("Other files in %s that mention %s or %s", etcDir, user.Username, user.HomeDir)
		line("#    Found by text search only, so they may be shared with other users")
		line("#    or sites. Check each one and edit or remove it by hand.")
		for _, config := range others {
			line("# rm -- %s", shellQuote(config))
		}
		line("")
	}

	if len(data.MySQL) > 0 {
		section("MySQL databases and logins of %s", user.Username)
		mysqlPlan(line, user, data.MySQL, inv.MySQL, manifest, archivePath)
		line("")
	}

	if len(data.Units) > 0 {
		section("systemd units of %s", user.Username)
		live := false
		for _, unit := range data.Units {
			switch {
			case unit.DropIn:
				line("# %s overrides %s for this user; check and remove it by hand:", shellQuote(unit.File), unit.Name)
				line("# rm -- %s; systemctl daemon-reload; systemctl try-restart %s", shellQuote(unit.File), shellQuote(unit.Name))
			case unit.User != user.Username:
				line("# %s does not run as %s but uses its files (%s); adapt it by hand",
					shellQuote(unit.File), user.Username, strings.Join(unit.HomePaths(user), ", "))
			default:
				live = true
				if unit.Timer != "" {
					line("systemctl disable --now %s", shellQuote(filepath.Base(unit.Timer)))
					line("rm -- %s", shellQuote(unit.Timer))
				}
				line("systemctl disable --now %s", shellQuote(unit.Name))
				line("rm -- %s", shellQuote(unit.File))
			}
		}
		if live {
			line("systemctl daemon-reload")
		}
		line("")
	}

	if data.Linger || len(data.UserUnits) > 0 {
		section("systemd user services of %s", user.Username)
		for _, unit := range data.UserUnits {
			line("#    %s (removed with the home)", unit)
		}
		if data.Linger {
			line("loginctl disable-linger %s", u)
		}
		line("loginctl terminate-user %s || true", u)
		line("")
	}

	accessPlan(section, line, user, data, inv)

	section("Stop running processes of the user")
	line("pkill -KILL -u %s || true", u)
	line("")

	if _, err := os.Stat(filepath.Join(cronDir, user.Username)); err == nil {
		section("Remove the crontab")
		line("crontab -r -u %s", u)
		line("")
	}

	section("Remove the account (passwd, shadow, group entries)")
	line("userdel %s", u)
	for _, group := range data.EmptyGroups {
		line("#    Group %s now has no members; remove it if no files use it", group)
		line("#    (find / -xdev -group %s): groupdel %s", shellQuote(group), shellQuote(group))
	}
	line("")

	section("Remove the files of the user")
	snapshotPlan(line, user, inv.mounts, removeDirs)
	rmDir := func(dir string) {
		if points := mountsUnder(inv.mounts, dir); len(points) > 0 {
			line("#    %s holds mount points (%s); unmount them first,", dir, strings.Join(points, ", "))
			line("#    otherwise rm -rf deletes the data of the mounted file systems:")
			line("# rm -rf --one-file-system -- %s", shellQuote(dir))
			return
		}
		line("rm -rf --one-file-system -- %s", shellQuote(dir))
	}
	switch {
	case !exists(user.HomeDir):
		line("#    Home directory %s does not exist", user.HomeDir)
	case homeOK:
		rmDir(home)
	default:
		line("#    Home directory is not removed automatically: %s", homeReason)
		line("# rm -rf -- %s", shellQuote(user.HomeDir))
	}
	if _, err := os.Stat(filepath.Join(mailDir, user.Username)); err == nil {
		line("rm -f -- %s", shellQuote(filepath.Join(mailDir, user.Username)))
	}
	if len(data.Dirs) > 0 {
		line("#    Directories outside the home owned by %s (webroots, logs):", user.Username)
		for _, dir := range data.Dirs {
			rmDir(dir)
		}
	}
	if len(data.TmpFiles) > 0 {
		line("#    Temporary files of %s:", user.Username)
		for _, path := range data.TmpFiles {
			line("rm -rf --one-file-system -- %s", shellQuote(path))
		}
	}
	line("")

	// Shared files in the backup (e.g. /etc/crontab) also hold entries of
	// others; restoring them would undo later changes, so they are excluded
	var shared []string
	for _, config := range user.Configs {
		if !removed[config] && isUnder(config, etcDir) {
			shared = append(shared, config)
		}
	}
	excludes := ""
	for _, file := range shared {
		excludes += " --exclude=" + shellQuote(strings.TrimPrefix(file, "/"))
	}
	line("# Restore files:   tar -xzpf %s -C /%s", shellQuote(archivePath), excludes)
	if len(shared) > 0 {
		line("# Shared files are excluded above because they also hold entries of others;")
		line("# compare them by hand, e.g.: tar -xzf %s -O %s | diff - %s",
			shellQuote(archivePath), shellQuote(strings.TrimPrefix(shared[0], "/")), shellQuote(shared[0]))
	}
	for _, dump := range manifest.MySQL {
		line("# Restore databases %s: zcat %s | mysql", strings.Join(dump.Databases, ", "),
			shellQuote(filepath.Join(filepath.Dir(archivePath), dump.File)))
	}
	line("# Account entries: see account_lines in %s",
		strings.TrimSuffix(archivePath, ".tar.gz")+".manifest.json")
	return b.String(), nil
}

// mysqlPlan writes the commands to drop the databases and logins of the
// user's ~/.my.cnf files. Databases that other users reach, that are not
// in the backup, or that belong to a login with privileges on all
// databases are only listed as comments.
func mysqlPlan(line func(string, ...any), user *User, accounts, all []*MySQLAccount, manifest *Manifest, archivePath string) {
	line("#    Runs with the MySQL administrator login of root (unix socket or")
	line("#    /root/.my.cnf), not with ~/.my.cnf, which is removed with the home.")
	for _, acct := range accounts {
		line("#    %s: %s", acct.File, acct.Label())
		switch {
		case acct.Error != "":
			line("#    Not checked (%s); look at its databases by hand.", acct.Error)
			continue
		case acct.Global:
			line("#    This login has privileges on all databases, so none of them is")
			line("#    assigned to %s. Check by hand which ones are still needed:", user.Username)
			for _, db := range acct.Databases {
				line("# %s", acct.adminCommand("DROP DATABASE IF EXISTS "+sqlIdent(db.Name)+";"))
			}
			continue
		}
		for _, db := range acct.Databases {
			drop := acct.adminCommand("DROP DATABASE IF EXISTS " + sqlIdent(db.Name) + ";")
			switch {
			case len(db.SharedWith) > 0:
				line("#    %s is also used by %s; keep it or drop it by hand:", db.Name, strings.Join(db.SharedWith, ", "))
				line("# %s", drop)
			case !manifest.HasDatabase(acct.Endpoint(), db.Name):
				line("#    %s is not in %s; run \"usercleanup backup %s\" again first:",
					db.Name, filepath.Base(archivePath), user.Username)
				line("# %s", drop)
			default:
				line("%s", drop)
			}
		}
		account := acct.Account
		if account == "" {
			account = acct.User + "@localhost"
		}
		name, _, _ := strings.Cut(account, "@")
		drop := acct.adminCommand("DROP USER IF EXISTS " + sqlAccount(account) + ";")
		switch others := accountShared(acct, all); {
		case mysqlSystemAccounts[name]:
			line("#    %s is a system login and stays.", account)
		case len(others) > 0:
			line("#    The login %s is also used by %s; keep it or drop it by hand:", account, strings.Join(others, ", "))
			line("# %s", drop)
		default:
			line("%s", drop)
		}
	}
}

// changingCommands are replaced by echo in a dry run of the generated script
var changingCommands = []string{"rm", "systemctl", "loginctl", "pkill", "crontab", "userdel", "groupdel",
	"setfacl", "setquota", "pdbedit", "mysql", "newaliases", "zfs", "btrfs"}

// accessPlan writes the commands for access outside the account: SSH keys
// in other accounts, ACL entries, Samba, basic auth logins and quotas.
// They run before userdel, while the user name still resolves.
func accessPlan(section func(string, ...any), line func(string, ...any), user *User, data UserData, inv *Inventory) {
	quota := hasUserQuota(inv.mounts)
	if len(data.SSHKeys) == 0 && len(data.ACLs) == 0 && !data.Samba && len(data.Htpasswd) == 0 && !quota {
		return
	}
	u := shellQuote(user.Username)
	section("Access of %s outside the account", user.Username)
	if len(data.SSHKeys) > 0 {
		line("#    SSH keys of %s also open other accounts; remove them there unless", user.Username)
		line("#    someone else still uses the same key:")
		for _, ref := range data.SSHKeys {
			line("# %s line %d (%s): sed -i '\\#%s#d' %s", ref.File, ref.Line, ref.Account, ref.Key, shellQuote(ref.File))
		}
	}
	for _, acl := range data.ACLs {
		var entries []string
		if acl.Access {
			entries = append(entries, "u:"+user.Username)
		}
		if acl.Default {
			entries = append(entries, "d:u:"+user.Username)
		}
		line("setfacl -x %s -- %s", shellQuote(strings.Join(entries, ",")), shellQuote(acl.Path))
	}
	if data.Samba {
		line("pdbedit -x -u %s", u)
	}
	if len(data.Htpasswd) > 0 {
		line("#    Basic auth logins named %s; check whether they belong to this user:", user.Username)
		for _, ref := range data.Htpasswd {
			line("# %s line %d: htpasswd -D %s %s", ref.File, ref.Line, shellQuote(ref.File), u)
		}
	}
	if quota {
		line("setquota -u %s 0 0 0 0 -a || true", u)
	}
	line("")
}

// snapshotPlan writes a snapshot command for each ZFS or btrfs file system
// that holds a directory to remove; LVM needs a size and is left out
func snapshotPlan(line func(string, ...any), user *User, mounts []mount, dirs []string) {
	stamp := time.Now().Format("20060102-150405")
	done := make(map[string]bool)
	for _, dir := range dirs {
		m, ok := mountOf(mounts, dir)
		if !ok || done[m.Point] {
			continue
		}
		done[m.Point] = true
		name := "usercleanup-" + user.Username + "-" + stamp
		switch m.FSType {
		case "zfs":
			line("#    Snapshot of %s before the removal (zfs destroy it when no longer needed):", m.Point)
			line("zfs snapshot %s", shellQuote(m.Source+"@"+name))
		case "btrfs":
			line("#    Snapshot of %s before the removal (btrfs subvolume delete it later):", m.Point)
			line("btrfs subvolume snapshot -r %s %s", shellQuote(m.Point), shellQuote(filepath.Join(m.Point, "."+name)))
		}
	}
}
