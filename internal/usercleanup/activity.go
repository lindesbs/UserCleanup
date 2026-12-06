package usercleanup

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/fatih/color"
)

// lookupHost resolves a host name; a variable so tests need no DNS
var lookupHost = func(name string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return net.DefaultResolver.LookupHost(ctx, name)
}

// siteHost returns the host part of a server name, or "" for names that
// cannot be resolved (wildcards, regexes, "_", ports only, IPs)
func siteHost(name string) string {
	if _, rest, ok := strings.Cut(name, "://"); ok {
		name = rest
	}
	name, _, _ = strings.Cut(name, "/")
	if host, _, err := net.SplitHostPort(name); err == nil {
		name = host
	}
	if name == "" || name == "_" || name == "localhost" || strings.ContainsAny(name, "*~^$ ") || net.ParseIP(name) != nil {
		return ""
	}
	return name
}

// localAddrs returns the addresses of this server's interfaces
func localAddrs() map[string]bool {
	local := make(map[string]bool)
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok {
			local[ipnet.IP.String()] = true
		}
	}
	return local
}

// dnsState tells whether name points to this server
func dnsState(name string, local map[string]bool) string {
	ips, err := lookupHost(name)
	if err != nil || len(ips) == 0 {
		return "does not resolve"
	}
	for _, ip := range ips {
		if local[ip] {
			return "points here"
		}
	}
	return "points elsewhere (" + strings.Join(ips, ", ") + ")"
}

// lastWrite returns the newest modification time of the logs and their
// first rotation (.1), so a freshly rotated empty log does not hide traffic
func lastWrite(logs []string) (time.Time, string) {
	var newest time.Time
	file := ""
	for _, log := range logs {
		for _, path := range []string{log, log + ".1"} {
			if info, err := os.Stat(path); err == nil && info.ModTime().After(newest) {
				newest, file = info.ModTime(), path
			}
		}
	}
	return newest, file
}

// certExpiry returns the expiry of the first certificate in a PEM file
func certExpiry(path string) (time.Time, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return time.Time{}, fmt.Errorf("no certificate found")
		}
		if block.Type == "CERTIFICATE" {
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return time.Time{}, err
			}
			return cert.NotAfter, nil
		}
	}
}

// ago describes the distance between t and now in days
func ago(t, now time.Time) string {
	days := int(now.Sub(t).Hours() / 24)
	switch {
	case days > 0:
		return fmt.Sprintf("%d days ago", days)
	case days < 0:
		return fmt.Sprintf("in %d days", -days)
	}
	return "today"
}

// printActivity shows for each site whether its names point to this server,
// when its access log was last written and when its certificate expires
func printActivity(w io.Writer, sites []*Site, now time.Time) {
	local := localAddrs()
	warn := color.New(color.FgYellow)
	for _, site := range sites {
		state := "enabled"
		if !site.Enabled {
			state = "disabled"
		}
		fmt.Fprintf(w, "%s (%s)", siteLabel(site), state)
		if len(site.Owners) > 0 {
			fmt.Fprintf(w, " [%s]", strings.Join(site.Owners, ", "))
		}
		fmt.Fprintln(w)
		for _, name := range site.Names {
			if host := siteHost(name); host != "" {
				dns := dnsState(host, local)
				out := fmt.Fprintf
				if dns != "points here" {
					out = warn.Fprintf
				}
				out(w, "    dns %s: %s\n", host, dns)
			}
		}
		if t, file := lastWrite(site.Logs); file != "" {
			fmt.Fprintf(w, "    last log write: %s (%s) %s\n", t.Format("2006-01-02 15:04"), ago(t, now), file)
		} else if len(site.Logs) > 0 {
			warn.Fprintf(w, "    access log missing: %s\n", strings.Join(site.Logs, ", "))
		}
		for _, cert := range site.Certs {
			expiry, err := certExpiry(cert)
			switch {
			case err != nil:
				warn.Fprintf(w, "    certificate %s: %v\n", cert, err)
			case expiry.Before(now):
				warn.Fprintf(w, "    certificate expired %s (%s) %s\n", expiry.Format("2006-01-02"), ago(expiry, now), cert)
			default:
				fmt.Fprintf(w, "    certificate expires %s (%s) %s\n", expiry.Format("2006-01-02"), ago(expiry, now), cert)
			}
		}
	}
}

// buildReport returns a Markdown report of a user: account and everything
// that belongs to it, the backup and the generated commands. It documents
// a removal, e.g. for customers or data protection records.
func buildReport(user *User, inv *Inventory, archive string) string {
	var b bytes.Buffer
	operator := os.Getenv("SUDO_USER")
	if operator == "" {
		operator = os.Getenv("USER")
	}
	hostname, _ := os.Hostname()
	fmt.Fprintf(&b, "# UserCleanup report: %s\n\n", user.Username)
	fmt.Fprintf(&b, "- Host: %s\n- Date: %s\n- Operator: %s\n- usercleanup: %s\n", hostname,
		time.Now().Format(time.RFC3339), operator, appVersion)
	if len(inv.Panels) > 0 {
		fmt.Fprintf(&b, "- Hosting panel: %s\n", strings.Join(inv.Panels, ", "))
	}

	noColor := color.NoColor
	color.NoColor = true
	defer func() { color.NoColor = noColor }()
	b.WriteString("\n## Account and data\n\n```\n")
	printUserInfo(&b, user, inv.For(user.Username), listFilter{})
	b.WriteString("```\n")

	script, used, err := planForUser(user, inv, archive)
	b.WriteString("\n## Backup\n\n")
	if used != "" {
		fmt.Fprintf(&b, "Archive: `%s`\n", used)
		if sums, err := os.ReadFile(strings.TrimSuffix(used, ".tar.gz") + ".sha256"); err == nil {
			fmt.Fprintf(&b, "\n```\n%s```\n", sums)
		}
		if manifest, err := readManifest(used); err == nil && len(manifest.Skipped) > 0 {
			b.WriteString("\nNot backed up:\n\n")
			for _, skipped := range manifest.Skipped {
				fmt.Fprintf(&b, "- %s\n", skipped)
			}
		}
	}
	b.WriteString("\n## Commands to remove the user\n\n")
	if err != nil {
		fmt.Fprintf(&b, "Not generated: %v\n", err)
	} else {
		fmt.Fprintf(&b, "```sh\n%s```\n", script)
	}
	return b.String()
}
