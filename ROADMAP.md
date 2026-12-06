# UserCleanup – Erweiterungs-Roadmap

Dieses Dokument sammelt alle geplanten und analysierten Erweiterungen für **UserCleanup** unter Wahrung der zentralen Design-Philosophie: *Das Tool inspiziert, sichert und generiert prüfbare Shell-Skripte – es löscht niemals selbstständig Produktivdaten.*

Status-Legende:
- `[x]` umgesetzt
- `[ ]` geplant

---

## 1. Cleanup-Workflow & Sicherheit

- [ ] **Quarantäne- / Deaktivierungs-Modus (`plan <user> --disable`)**
  - Generiert ein reversibles Deaktivierungsskript statt sofortiger Löschung: Account sperren (`usermod -L -e 1 -s /usr/sbin/nologin`), Webserver-Sites deaktivieren (`sites-enabled`-Symlinks entfernen bzw. Hinweise für geteilte Dateien), systemd-Units und Linger deaktivieren, laufende Prozesse beenden. Ideal für eine Karenzzeit vor der endgültigen Entfernung.
- [ ] **Backup & Bereinigungsplan für verwaiste Einträge (`--orphan`)**
  - Erweitert `backup` und `plan`, um bereits halb gelöschte Accounts (`Findings` wie `orphan_home`, `pool_user_missing`, `site_in_orphan_home`, `unit_user_missing`, `ref_user_missing`, `linger_user_missing`) inklusive zugehöriger Verzeichnisse und Konfigurationen zu sichern und bereinigen zu können.
- [ ] **Backup-Verifikation & Restore-Plan (`verify` / `restore-plan`)**
  - Prüft `.sha256` und `.manifest.json` eines Archivs und erzeugt aus dem Manifest ein vollständiges Restore-Skript (Account-Wiederherstellung, `tar`-Restore mit Ausschluss geteilter `/etc`-Dateien, Datenbank-Import, Service-Reloads).
- [ ] **Skript-Härtung & Backup-Drift-Warnung (`plan`)**
  - Expliziter Root-Check (`id -u`) im generierten Skript.
  - Gestaffeltes Prozess-Beenden (`TERM` → kurze Wartezeit → `KILL`) statt sofortigem `pkill -KILL`.
  - Warnung in `plan`, wenn das referenzierte Backup älter als 24 Stunden ist oder zwischenzeitlich neue Konfigurationsdateien entdeckt wurden.

## 2. Zusätzliche Dienste & Systemartefakte

- [ ] **Erweiterte Webserver-Parser (`webservers.go`)**
  - **nginx**: Auflösung von `upstream`-Blöcken für `fastcgi_pass`, Erfassung von `proxy_pass` auf Unix-Sockets/lokale Ports sowie `include`-Direktiven.
  - **Apache**: Verfolgung von `Include`/`IncludeOptional` innerhalb von Konfigurationen.
  - **Caddy**: Korrektes Parsen einzeiliger Site-Blöcke und verschachtelter `import`-Direktiven innerhalb von Site-Blöcken.
- [ ] **PostgreSQL-Unterstützung**
  - Analog zu `mysql.go`: Erkennung über `~/.pgpass` und System-Rollen, Abfrage von Datenbanken/Größen, Sicherung via `pg_dump`, sowie `DROP DATABASE` / `DROP OWNED BY` / `DROP ROLE` im Plan.
- [ ] **Let's Encrypt / Certbot-Zertifikate**
  - Abgleich von `Site.Names` mit `/etc/letsencrypt/renewal/*.conf` (inkl. Erkennung geteilter Multi-Domain-/SAN-Zertifikate) und optionales `certbot delete --cert-name ...` im Plan.
- [ ] **Rootless Docker / Podman & erweiterte systemd-Erkennung**
  - Unterstützung für `*.timer` und `*.socket` bei `userUnits` sowie System-Sockets (`/etc/systemd/system/*.socket`).
  - Erkennung von `~/.local/share/containers` / laufenden User-Containern vor dem Entfernen des Home-Verzeichnisses.
- [ ] **Mail-, SSH- & `at`-Erweiterungen**
  - Prüfung auf `/var/spool/cron/atjobs`, externe `AuthorizedKeysFile`-Pfade (z. B. `/etc/ssh/authorized_keys/%u`) und virtuelle Mail-Mappings (`/etc/postfix/virtual`, `/var/mail/vhosts`).

## 3. Analyse, Identifikation & Backup-Management

- [ ] **Inaktivitäts- & Account-Status-Analyse**
  - Auswertung von `lastlog`, Passwort-/Sperrstatus (`/etc/shadow`) und Änderungszeitpunkten im Home-Verzeichnis (`list --inactive-days N`), um ungenutzte Accounts zu identifizieren.
- [ ] **Speicherplatz-Ermittlung (`--sizes`)**
  - Optionale Berechnung der Größe von `HomeDir`, `Extra`-Verzeichnissen und Datenbanken für `list` und `tui`.
- [ ] **Backup-Ausschlüsse & Backup-Verwaltung (`backups` / `--exclude` / `--prune`)**
  - `--exclude`-Muster beim Backup (z. B. `node_modules`, `.cache`).
  - Unterbefehl `backups` zum Auflisten vorhandener Archive inkl. Größe, Status und Retention-Bereinigung.
- [ ] **Optionale Backup-Verschlüsselung**
  - Unterstützung für `age` oder GPG, um sensible Inhalte (`/etc/shadow`-Einträge, `~/.my.cnf`, SSH-Schlüssel) verschlüsselt abzulegen.

## 4. TUI, CLI & Betrieb

- [ ] **TUI-Ergonomie (`tui.go`)**
  - Live-Suche/Filterung (`/`) in der User-Liste.
  - Anzeige des Backup-Status (`[backup]`) direkt in der User-Übersicht.
  - Lade-/Fortschrittsindikator während eines laufenden Backups und Multi-Select für Batch-Backups.
- [ ] **Konfigurationsdatei (`/etc/usercleanup.conf`)**
  - Konfigurierbare `protected_users`, zusätzliche Webroot-Basispfade (z. B. `/srv/www`), sowie globale `/etc`-Ausschlusspfade.
- [ ] **Debian-Paket-Erweiterungen (`packaging/nfpm.yaml`)**
  - Auslieferung von Shell-Completions (`bash`, `zsh`, `fish`) und einer Manpage (`usercleanup.1`).

## 5. Sicherheit beim Löschen, Zugänge & Betrieb (umgesetzt)

- [x] **Mountpoints**: `rm -rf --one-file-system`; Verzeichnisse mit Mountpoints (Bind-Mounts) werden nur als Kommentar ausgegeben (`/proc/self/mountinfo`).
- [x] **Immutable/Append-only-Dateien**: `lsattr`-Vorabprüfung im Skript bricht vor jeder Änderung ab.
- [x] **SSH-Keys des Users in fremden `authorized_keys`** (inkl. root und `/etc/ssh/authorized_keys/*`), kommentierte `sed`-Befehle.
- [x] **ACL-Einträge** (`getfacl -R` über `/var/www`, `/srv`) → `setfacl -x` vor `userdel`; numerische Einträge gelöschter User als Finding `acl_user_missing`.
- [x] **Aktive Sessions** (`who`) und **Hosting-Panels** (Plesk, ISPConfig, Froxlor, cPanel, …) stoppen das Skript, außer mit `FORCE=1`.
- [x] **Gruppen**, in denen nur der User ist → kommentiertes `groupdel`.
- [x] **LDAP/SSSD/NIS**: Hinweis, wenn `getent` den User kennt, `/etc/passwd` aber nicht.
- [x] **Samba** (`pdbedit -x`, Finding `samba_user_missing`), **Basic-Auth** (`htpasswd -D`, kommentiert); FTP über die `/etc`-Textsuche.
- [x] **Temporäre Dateien** in `/tmp`, `/var/tmp`, `/dev/shm`; **Quotas** (`setquota … 0 0 0 0 -a`).
- [x] **`usercleanup activity`**: DNS der Site-Namen, letzter Access-Log-Schreibzugriff, Zertifikatsablauf.
- [x] **`usercleanup check`**: Findings mit Exit-Code 1 für Cron/Monitoring.
- [x] **Skript-Protokoll** per `logger -t usercleanup` (Start und Exit-Status) und **`DRY_RUN=1`**.
- [x] **ZFS-/btrfs-Snapshot** vor dem Löschen (zusätzlich zum tar-Backup; LVM nicht, da es eine Größe braucht).
- [x] **`usercleanup report`**: Markdown-Bericht (Account, Daten, Backup-Checksummen, Befehle).

## 6. Technische Härtung & Tests

- [ ] **Robustere Parser & schnellerer `/etc`-Scan**
  - Erhöhtes `bufio.Scanner`-Buffer-Limit (1 MiB) und Prüfung von `scanner.Err()` in den Konfigurations-Parsern.
  - Vorab-Ausschluss irrelevanter Verzeichnisse in `findUserConfigs` (z. B. `/etc/ssl/certs`, `/etc/ca-certificates`, `.git`).
- [ ] **Automatisierte Integrationstests**
  - Snapshot-Abgleich von `usercleanup list --json` gegen `test/testenv/testenv.sh` im Debian-Container.
