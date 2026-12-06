package usercleanup

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = "AAAAC3NzaC1lZDI1NTE5AAAAIJuFakeKeyForUserCleanupTestsOnly0123456789"

func TestParseMountsAndACLs(t *testing.T) {
	setupFS(t)
	write(t, mountInfoFile, `22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw,usrjquota=aquota.user,jqfmt=vfsv1
30 22 0:40 / /home/web/my\040data rw - nfs srv:/data rw
31 22 0:41 / /srv rw - zfs tank/srv rw,xattr
`)
	mounts := readMounts()
	if len(mounts) != 3 || mounts[1].Point != "/home/web/my data" || mounts[2].Source != "tank/srv" {
		t.Fatalf("mounts = %+v", mounts)
	}
	if got := mountsUnder(mounts, "/home/web"); len(got) != 1 || got[0] != "/home/web/my data" {
		t.Errorf("mountsUnder = %v", got)
	}
	if m, _ := mountOf(mounts, "/srv/www/x"); m.Point != "/srv" {
		t.Errorf("mountOf = %+v", m)
	}
	if m, _ := mountOf(mounts, "/var/www"); m.Point != "/" {
		t.Errorf("mountOf root = %+v", m)
	}
	if !hasUserQuota(mounts) || hasUserQuota(mounts[1:]) {
		t.Error("hasUserQuota")
	}

	acls := parseGetfacl([]byte(`# file: /var/www/shared\040dir
# owner: root
user::rwx
user:web:rwx
group::r-x
default:user:web:r-x

# file: /srv/old
user:61999:rwx
`))
	if e := acls["web"]; len(e) != 1 || e[0].Path != "/var/www/shared dir" || !e[0].Access || !e[0].Default {
		t.Errorf("acls[web] = %+v", e)
	}
	if len(acls["61999"]) != 1 {
		t.Errorf("acls = %+v", acls)
	}
}

func TestAccessInventoryAndPlan(t *testing.T) {
	root := setupFS(t)
	webHome := filepath.Join(homeDir, "webmaster")
	other := filepath.Join(homeDir, "web")
	write(t, filepath.Join(webHome, ".ssh/id_ed25519.pub"), "ssh-ed25519 "+testKey+" wm@laptop\n")
	write(t, filepath.Join(other, ".ssh/authorized_keys"), "# keys\nssh-ed25519 "+testKey+" wm@laptop\n")
	write(t, filepath.Join(etcDir, "group"), "webmaster:x:61001:\ndevs:x:62000:webmaster\nteam:x:62001:webmaster,web\n")
	write(t, filepath.Join(root, "tmp/wm-cache/x"), "x")
	write(t, mountInfoFile, "22 1 8:1 / / rw - btrfs /dev/sda1 rw,usrquota\n"+
		"30 22 0:40 / "+webHome+"/data rw - nfs srv:/data rw\n")
	htpasswd := filepath.Join(root, "htpasswd")
	write(t, htpasswd, "admin:$apr1$x\nwebmaster:$apr1$y\n")
	write(t, filepath.Join(etcDir, "apache2/sites-available/wm.conf"), "<VirtualHost *:80>\n  ServerName wm.example.org\n"+
		"  DocumentRoot "+webHome+"/public\n  AuthUserFile "+htpasswd+"\n  CustomLog ${APACHE_LOG_DIR}/wm.log combined\n</VirtualHost>\n")

	users, _ := readPasswdFile(true)
	inv := collectInventory(users)
	tmp := inv.tmpFiles[uint32(os.Getuid())]
	if len(tmp) != 1 || tmp[0] != filepath.Join(root, "tmp/wm-cache") {
		t.Errorf("tmpFiles = %v", inv.tmpFiles)
	}
	inv.tmpFiles = map[uint32][]string{61001: tmp}
	inv.acls = map[string][]ACLEntry{"webmaster": {{Path: "/var/www/shared", Access: true}, {Path: webHome + "/x", Access: true}}}
	inv.samba = map[string]bool{"webmaster": true}
	data := inv.For("webmaster")

	if len(data.SSHKeys) != 1 || data.SSHKeys[0].Account != "shared, web" || data.SSHKeys[0].Line != 2 {
		t.Errorf("SSHKeys = %+v", data.SSHKeys)
	}
	if len(data.EmptyGroups) != 1 || data.EmptyGroups[0] != "devs" {
		t.Errorf("EmptyGroups = %v", data.EmptyGroups)
	}
	if len(data.TmpFiles) != 1 || data.TmpFiles[0] != filepath.Join(root, "tmp/wm-cache") {
		t.Errorf("TmpFiles = %v", data.TmpFiles)
	}
	if len(data.Mounts) != 1 || len(data.ACLs) != 1 || len(data.Htpasswd) != 1 || data.Htpasswd[0].Line != 2 {
		t.Errorf("Mounts = %v, ACLs = %v, Htpasswd = %v", data.Mounts, data.ACLs, data.Htpasswd)
	}
	if site := inv.Sites[0]; len(site.Logs) != 1 || site.Logs[0] != "/var/log/apache2/wm.log" {
		t.Errorf("site logs = %v", site.Logs)
	}

	inv.Panels = []string{"Plesk"}
	script, err := buildDeletePlan(users["webmaster"], inv, "/b/webmaster-20261018-090000.tar.gz", &Manifest{Username: "webmaster"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Plesk manages this server",
		"grep -qxF -- \"$target\"",
		"sed -i '\\#" + testKey + "#d' '" + filepath.Join(other, ".ssh/authorized_keys") + "'",
		"setfacl -x 'u:webmaster' -- '/var/www/shared'\n",
		"pdbedit -x -u 'webmaster'\n",
		"htpasswd -D '" + htpasswd + "' 'webmaster'",
		"setquota -u 'webmaster' 0 0 0 0 -a || true\n",
		"groupdel 'devs'",
		// the home holds a mount point, so it must not be removed
		"# rm -rf --one-file-system -- '" + webHome + "'",
		"rm -rf --one-file-system -- '" + filepath.Join(root, "tmp/wm-cache") + "'\n",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("plan misses %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "\nrm -rf --one-file-system -- '"+webHome+"'") || strings.Contains(script, webHome+"/x") {
		t.Errorf("plan removes a home with a mount point or touches ACLs inside it:\n%s", script)
	}
	if strings.Index(script, "setfacl") > strings.Index(script, "\nuserdel ") {
		t.Error("ACLs must be removed before userdel")
	}
	var snap strings.Builder
	snapshotPlan(func(f string, a ...any) { snap.WriteString(fmt.Sprintf(f, a...) + "\n") }, users["webmaster"],
		[]mount{{Point: "/", FSType: "btrfs"}, {Point: "/srv", FSType: "zfs", Source: "tank/srv"}}, []string{"/home/x", "/srv/a", "/srv/b"})
	if got := snap.String(); !strings.Contains(got, "btrfs subvolume snapshot -r '/' '/.usercleanup-webmaster-") ||
		strings.Count(got, "zfs snapshot 'tank/srv@usercleanup-webmaster-") != 1 {
		t.Errorf("snapshots:\n%s", got)
	}
	if err := exec.Command("sh", "-n", "-c", script).Run(); err != nil {
		t.Errorf("generated script has a syntax error: %v", err)
	}
}

func TestSiteHost(t *testing.T) {
	for name, want := range map[string]string{
		"example.org": "example.org", "https://example.org:8443": "example.org", "example.org:443": "example.org",
		"*.example.org": "", "_": "", "~^www\\.": "", ":80": "", "127.0.0.1": "", "localhost": "",
	} {
		if got := siteHost(name); got != want {
			t.Errorf("siteHost(%q) = %q, want %q", name, got, want)
		}
	}
}
