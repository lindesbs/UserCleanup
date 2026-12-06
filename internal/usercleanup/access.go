package usercleanup

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// Paths and commands of the access checks; variables so tests can change them
var (
	mountInfoFile = "/proc/self/mountinfo"
	sshKeysDir    = "/etc/ssh/authorized_keys"
	aclDirs       = []string{"/var/www", "/srv"}
	tmpDirs       = []string{"/tmp", "/var/tmp", "/dev/shm"}
	getfaclBin    = "getfacl"
	pdbeditBin    = "pdbedit"
	getentBin     = "getent"
	// panelMarkers are paths that show a hosting panel manages the server
	panelMarkers = map[string]string{
		"/usr/local/psa":         "Plesk",
		"/usr/local/ispconfig":   "ISPConfig",
		"/var/www/froxlor":       "Froxlor",
		"/usr/local/cpanel":      "cPanel",
		"/usr/local/directadmin": "DirectAdmin",
		"/usr/local/hestia":      "HestiaCP",
		"/usr/local/vesta":       "VestaCP",
		"/home/clp":              "CloudPanel",
		"/www/server/panel":      "aaPanel",
	}
)

// KeyRef is an SSH key of the user found in the authorized_keys of another account
type KeyRef struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Account string `json:"account,omitempty"`
	Key     string `json:"-"` // base64 blob
}

// ACLEntry is a file with a POSIX ACL entry naming a user
type ACLEntry struct {
	Path    string `json:"path"`
	Access  bool   `json:"access"`  // user:<name>:...
	Default bool   `json:"default"` // default:user:<name>:...
}

// HtpasswdRef is a line of an htpasswd file used by a web site
type HtpasswdRef struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

// mount is a line of /proc/self/mountinfo
type mount struct {
	Point, FSType, Source string
	Options               []string // mount and super block options
}

// unescapeOctal decodes \040 style escapes of mountinfo and getfacl
func unescapeOctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// readMounts parses mountinfo; it is empty where /proc does not exist
func readMounts() []mount {
	data, err := os.ReadFile(mountInfoFile)
	if err != nil {
		return nil
	}
	var mounts []mount
	for _, line := range strings.Split(string(data), "\n") {
		before, after, ok := strings.Cut(line, " - ")
		left, right := strings.Fields(before), strings.Fields(after)
		if !ok || len(left) < 6 || len(right) < 2 {
			continue
		}
		m := mount{Point: unescapeOctal(left[4]), FSType: right[0], Source: unescapeOctal(right[1]),
			Options: strings.Split(left[5], ",")}
		if len(right) > 2 {
			m.Options = append(m.Options, strings.Split(right[2], ",")...)
		}
		mounts = append(mounts, m)
	}
	return mounts
}

// mountsUnder returns the mount points at or below dir
func mountsUnder(mounts []mount, dir string) []string {
	var points []string
	for _, m := range mounts {
		if isUnder(m.Point, dir) {
			points = appendUnique(points, m.Point)
		}
	}
	return points
}

// mountOf returns the mount that holds path
func mountOf(mounts []mount, path string) (mount, bool) {
	var best mount
	found := false
	for _, m := range mounts {
		if (m.Point == "/" || isUnder(path, m.Point)) && (!found || len(m.Point) >= len(best.Point)) {
			best, found = m, true
		}
	}
	return best, found
}

// hasUserQuota reports whether any file system has user quotas enabled
func hasUserQuota(mounts []mount) bool {
	for _, m := range mounts {
		for _, opt := range m.Options {
			if opt == "usrquota" || opt == "quota" || opt == "uquota" || strings.HasPrefix(opt, "usrjquota=") {
				return true
			}
		}
	}
	return false
}

// keyBlob returns the base64 key of an authorized_keys or .pub line
func keyBlob(line string) string {
	for _, field := range strings.Fields(line) {
		if strings.HasPrefix(field, "AAAA") && len(field) > 40 {
			return field
		}
	}
	return ""
}

// readKeys returns the keys of a file with their line numbers
func readKeys(path string) map[string]int {
	keys := make(map[string]int)
	data, err := os.ReadFile(path)
	if err != nil {
		return keys
	}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if blob := keyBlob(line); blob != "" {
			if _, ok := keys[blob]; !ok {
				keys[blob] = i + 1
			}
		}
	}
	return keys
}

// authorizedKeyFiles returns all authorized_keys files with their account
func authorizedKeyFiles(all map[string]*User) map[string]string {
	files := make(map[string]string)
	for _, user := range sortedUsers(all) {
		if user.HomeDir == "" || user.HomeDir == "/" {
			continue
		}
		for _, name := range []string{"authorized_keys", "authorized_keys2"} {
			path := filepath.Join(user.HomeDir, ".ssh", name)
			if files[path] != "" {
				files[path] += ", " + user.Username // shared home
			} else if exists(path) {
				files[path] = user.Username
			}
		}
	}
	entries, _ := os.ReadDir(sshKeysDir)
	for _, entry := range entries {
		files[filepath.Join(sshKeysDir, entry.Name())] = entry.Name()
	}
	return files
}

// sshKeyRefs returns where the keys of the user (from its authorized_keys
// and *.pub files) also grant access to other accounts
func (inv *Inventory) sshKeyRefs(user *User) []KeyRef {
	own := make(map[string]bool)
	if user.HomeDir != "" && user.HomeDir != "/" {
		paths, _ := filepath.Glob(filepath.Join(user.HomeDir, ".ssh", "*.pub"))
		paths = append(paths, filepath.Join(user.HomeDir, ".ssh", "authorized_keys"),
			filepath.Join(user.HomeDir, ".ssh", "authorized_keys2"))
		for _, path := range paths {
			for blob := range readKeys(path) {
				own[blob] = true
			}
		}
	}
	if len(own) == 0 {
		return nil
	}
	if inv.keyFiles == nil {
		inv.keyFiles = authorizedKeyFiles(inv.All)
	}
	var refs []KeyRef
	for file, account := range inv.keyFiles {
		if account == user.Username || isUnder(file, user.HomeDir) {
			continue
		}
		for blob, line := range readKeys(file) {
			if own[blob] {
				refs = append(refs, KeyRef{File: file, Line: line, Account: account, Key: blob})
			}
		}
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].File != refs[j].File {
			return refs[i].File < refs[j].File
		}
		return refs[i].Line < refs[j].Line
	})
	return refs
}

// parseGetfacl returns the ACL entries per user name (or UID if the user
// no longer exists) from "getfacl -R -s -p" output
func parseGetfacl(out []byte) map[string][]ACLEntry {
	result := make(map[string][]ACLEntry)
	path := ""
	index := make(map[string]int) // name + path -> position in result[name]
	for _, line := range strings.Split(string(out), "\n") {
		if rest, ok := strings.CutPrefix(line, "# file: "); ok {
			path = unescapeOctal(rest)
			continue
		}
		def := false
		if rest, ok := strings.CutPrefix(line, "default:"); ok {
			line, def = rest, true
		}
		parts := strings.Split(line, ":")
		if len(parts) < 3 || parts[0] != "user" || parts[1] == "" || path == "" {
			continue
		}
		name := parts[1]
		key := name + "\x00" + path
		i, ok := index[key]
		if !ok {
			result[name] = append(result[name], ACLEntry{Path: path})
			i = len(result[name]) - 1
			index[key] = i
		}
		if def {
			result[name][i].Default = true
		} else {
			result[name][i].Access = true
		}
	}
	return result
}

// collectACLs runs getfacl over aclDirs; without getfacl it finds nothing
// shortcut: walks all of aclDirs on every run, add a cache if that gets slow
func collectACLs() map[string][]ACLEntry {
	bin, err := exec.LookPath(getfaclBin)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, dir := range aclDirs {
		if exists(dir) {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	// Exit status is non-zero for single unreadable files; use what was printed
	out, _ := exec.Command(bin, append([]string{"-R", "-s", "-p", "--"}, dirs...)...).Output()
	return parseGetfacl(out)
}

// collectTmpFiles returns the topmost entries in tmpDirs per owner UID
func collectTmpFiles() map[uint32][]string {
	result := make(map[uint32][]string)
	for _, dir := range tmpDirs {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == dir {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			if !ok {
				return nil
			}
			result[st.Uid] = append(result[st.Uid], path)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		})
	}
	return result
}

// collectSamba returns the users of the Samba password database
func collectSamba() map[string]bool {
	users := make(map[string]bool)
	bin, err := exec.LookPath(pdbeditBin)
	if err != nil {
		return users
	}
	out, err := exec.Command(bin, "-L").Output()
	if err != nil {
		return users
	}
	for _, line := range strings.Split(string(out), "\n") {
		if name, _, ok := strings.Cut(line, ":"); ok && name != "" {
			users[name] = true
		}
	}
	return users
}

var authFileRe = regexp.MustCompile(`(?im)^\s*(?:AuthUserFile|auth_basic_user_file)\s+"?([^";\s]+)`)

// collectHtpasswd returns the lines of htpasswd files used by sites, per user name
func collectHtpasswd(sites []*Site) map[string][]HtpasswdRef {
	result := make(map[string][]HtpasswdRef)
	seen := make(map[string]bool)
	for _, site := range sites {
		if seen[site.File] {
			continue
		}
		seen[site.File] = true
		data := readTextFile(site.File)
		for _, m := range authFileRe.FindAllSubmatch(data, -1) {
			file := string(m[1])
			if seen[file] || !filepath.IsAbs(file) {
				continue
			}
			seen[file] = true
			content, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			for i, line := range bytes.Split(content, []byte("\n")) {
				if name, _, ok := strings.Cut(string(line), ":"); ok && name != "" {
					result[name] = append(result[name], HtpasswdRef{File: file, Line: i + 1})
				}
			}
		}
	}
	return result
}

// detectPanels returns the hosting panels installed on this server
func detectPanels() []string {
	var panels []string
	for path, name := range panelMarkers {
		if exists(path) {
			panels = appendUnique(panels, name)
		}
	}
	sort.Strings(panels)
	return panels
}

// emptyGroups returns the groups that only have the user as member (by
// membership or as primary group) and that userdel leaves behind because
// they are not named after the user
func emptyGroups(user *User, all map[string]*User) []string {
	var groupFile string
	for _, path := range accountFiles {
		if filepath.Base(path) == "group" {
			groupFile = path
		}
	}
	data, err := os.ReadFile(groupFile)
	if err != nil {
		return nil
	}
	var groups []string
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, ":")
		if len(parts) < 4 || parts[0] == user.Username {
			continue
		}
		gid, err := strconv.Atoi(parts[2])
		if err != nil || gid < 1000 {
			continue
		}
		var members []string
		for _, m := range strings.Split(parts[3], ",") {
			if m != "" {
				members = appendUnique(members, m)
			}
		}
		for _, other := range all {
			if other.GID == gid {
				members = appendUnique(members, other.Username)
			}
		}
		if len(members) == 1 && members[0] == user.Username {
			groups = append(groups, parts[0])
		}
	}
	sort.Strings(groups)
	return groups
}

// remoteAccount reports whether the system knows the user although it is
// not in the passwd file (LDAP, SSSD, NIS, winbind)
func remoteAccount(username string) bool {
	bin, err := exec.LookPath(getentBin)
	if err != nil {
		return false
	}
	return exec.Command(bin, "passwd", username).Run() == nil
}
