# Interactive interface (`usercleanup tui`)

```bash
sudo usercleanup tui          # alias: usercleanup ui
```

The TUI shows the same data as `list`, browsable per user. Like every
other part of UserCleanup it never deletes anything: it can create a
backup and write the generated commands to a file, nothing more.

## Screens

| Screen | Contents |
|---|---|
| List | all users; move with the cursor, `enter` opens the detail view |
| Detail | one user, split into tabs |
| Findings | the orphaned or broken entries of the whole server (`f`) |

## Detail tabs

`All`, `Account`, `Web`, `PHP`, `MySQL`, `systemd/cron`, `/etc`,
`Logrotate`, `Dirs`, `Plan` — the same areas as `list --only`, with `Plan`
showing the generated removal commands.

## Keys

| Key | Action |
|---|---|
| `↑`/`k`, `↓`/`j` | move in the list |
| `pgup`, `pgdown` | page in the list |
| `g`/`home`, `G`/`end` | first / last user |
| `enter`, `→`/`l` | open the selected user |
| `esc`, `backspace` | back to the list |
| `tab`, `→`/`l` | next tab (detail view) |
| `shift+tab`, `←`/`h` | previous tab |
| `1`…`0` | jump to tab 1–10 |
| `n`, `N` | next / previous user without leaving the tab |
| `f` | findings of the whole server |
| `b` | back up the selected user (asks for confirmation) |
| `p` | show the generated removal commands (`Plan` tab) |
| `w` | write those commands to `./remove-<username>.sh` (asks first, never overwrites an existing file) |
| `q`, `ctrl+c` | quit |

Confirmation prompts are answered with `y`; any other key cancels.

Within a tab the content scrolls with the usual viewport keys when it does
not fit on the screen.
