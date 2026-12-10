# UserCleanup documentation

UserCleanup inspects, backs up and generates reviewable shell commands for
removing user accounts on Debian and Ubuntu servers. It never deletes
anything itself.

| Document | Contents |
|---|---|
| [installation.md](installation.md) | Debian package, archive, build from source, upgrade and removal |
| [commands.md](commands.md) | Full CLI reference: every command, flag, exit status and JSON output |
| [collection.md](collection.md) | Which files and services are scanned, how entries are assigned to a user, MySQL handling, the list of findings |
| [removal.md](removal.md) | What the generated removal script does, step by step, how to run it safely and how to restore a backup |
| [tui.md](tui.md) | Interactive terminal interface: screens, tabs and key bindings |
| [workflow.md](workflow.md) | The recommended end-to-end procedure for retiring an account |
| [development.md](development.md) | Project layout, make targets, tests, release process |
| [troubleshooting.md](troubleshooting.md) | Common messages and what to do about them |

Planned features are tracked in [../ROADMAP.md](../ROADMAP.md).

## The safety model in one paragraph

Every command is read-only except `backup`, which only writes into the
backup directory, and `plan -o` / `report -o`, which only write the file
you name (and never overwrite an existing one). Removal happens only when
*you* run the generated script. The script itself refuses to run when a
hosting panel is installed, when the user is logged in, or when files in
the directories it would remove are immutable, and it verifies the backup
checksum before the first change.
