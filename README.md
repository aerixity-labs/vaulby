<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/vaulby-logo-on-dark.svg">
    <img src="docs/vaulby-logo-on-light.svg" alt="Vaulby" width="240">
  </picture>
</h1>

**1Password backups**

> Automatic, scheduled backups of your 1Password vaults, on your own Mac.

[![CI](https://github.com/aerixity-labs/vaulby/actions/workflows/ci.yml/badge.svg)](https://github.com/aerixity-labs/vaulby/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
![Platform: macOS](https://img.shields.io/badge/platform-macOS-lightgrey)

## What this does

Vaulby makes **automatic, scheduled backups of your 1Password vaults to local files**, so you keep your own copy of your passwords instead of relying only on 1Password's servers and on your account staying accessible.

It comes two ways, sharing one engine and one configuration:

- **The Vaulby app**: a menu bar app for macOS 14+ on Apple Silicon, with guided setup, live backup progress, history and notifications.
- **The `vaulby` CLI**: the same engine as a command-line tool, for scripting or if you prefer the terminal.

On the schedule you choose (daily, weekly or monthly, including intervals such as *every 2 weeks*), it signs in with a read-only 1Password Service Account, reads every item from each vault you've granted it, and saves two files per vault into a dated folder:

- **`backup.json`**: the complete data for every item (all fields, sections, URLs, tags, metadata), exactly as 1Password returns it.
- **`backup.csv`**: a flattened, tab-separated table of the common login fields (title, URL, username, password, one-time-password seed, notes), in the same column layout as 1Password's own CSV export.

By default the files go to your **iCloud Drive**. You can choose any other folder, such as an external drive.

### Why you might want it

- **Disaster recovery**: if you lose access to your 1Password account, you still have a readable, offline copy of your logins.
- **It runs itself**: macOS's scheduler (`launchd`) runs the backup in the background. The app doesn't need to be open.
- **Fully local**: no servers, no account, no analytics. Vaulby talks only to 1Password, through 1Password's own CLI.

### What you should know

The backup files contain your **actual passwords and TOTP secrets in plain text**. That's the point (they're a usable backup), but the destination folder is as sensitive as your vault. Vaulby writes files owner-only (`0600`) inside owner-only folders (`0700`). With the iCloud Drive default, the files also sync to Apple's cloud. Service accounts **cannot** read your Personal, Private, Employee or default Shared vaults, only custom vaults you explicitly grant.

## Install

### The app

Download `Vaulby-<version>-arm64.dmg` from the [latest release](https://github.com/aerixity-labs/vaulby/releases/latest), open it and drag Vaulby to Applications. On first launch it walks you through setup:

1. What Vaulby does and what stays on your Mac.
2. The 1Password CLI: detected, or installed with Homebrew in one click.
3. Your service account token, verified live with the vaults it can see.
4. Where backups go.
5. How often they run.
6. Notifications and Open at login (macOS asks for notification permission only if you turn them on).
7. Review, then save. Optionally run your first backup straight away.

You can walk through it again from **General → Run setup again** in the Vaulby window.

If a release is not notarized, macOS blocks the first launch. Open **System Settings → Privacy & Security** and choose **Open Anyway**. See [docs/macos-distribution.md](docs/macos-distribution.md).

### The CLI

```bash
brew install aerixity-labs/tap/vaulby
vaulby            # guided setup in the terminal
```

> Vaulby used to be called get-reflect, and its npm package (`npx get-reflect`) is retired. The first time the app or the `vaulby` command runs, it moves an existing get-reflect setup over: `~/.config/get-reflect` becomes `~/.config/vaulby`, the schedule is reinstalled as `com.user.vaulby` with the same times, and backups stay where they are.

### Create a service account

1. Go to **my.1password.com → Developer → Service Accounts**.
2. Create a service account (e.g. `backup-agent`).
3. Grant **read-only** access to each vault you want backed up.
4. Copy the token immediately; it's shown only once.

## The app

- **Menu bar**: status at a glance (up to date, backing up, needs attention), the next and last backup, vault count and size, where backups are saved, and **Back up now** with per-vault progress. The popover closes when an action opens a window, Finder or the log.
- **One window** with a sidebar:
  - **Backups**: every dated backup with its vaults and sizes, Open in Finder, and deleting a single backup (after a confirmation). Backups the next cleanup will remove are marked.
  - **Schedule**: turning automatic backups on or off, the destination, the schedule, and cleanup of old backups (on or off, and the age in days, weeks or months).
  - **Account**: the 1Password CLI and the service account (check access, replace the token).
  - **General**: open at login, notifications, run setup again.
  - **About**: the command-line tool and diagnostics (app and engine versions, log, config file).
- **Notifications** (optional): after scheduled backups that fail, and after successful ones if you turn that on.

App preferences live in the app's defaults. Everything that controls backups lives in the shared config file.

## CLI commands

| Command                     | What it does                                                        |
| --------------------------- | ------------------------------------------------------------------- |
| `vaulby` / `setup`     | Guided setup: prerequisites, token, destination, schedule, agent.   |
| `vaulby backup`        | Back up all vaults now (always runs, ignores the interval).         |
| `vaulby status`        | Scheduler state, backup root, last backup, interval, retention.     |
| `vaulby history`       | Past backups, newest first, with vaults and sizes.                  |
| `vaulby show-token`    | Print the saved service account token.                              |
| `vaulby delete <date>` | Permanently delete one dated backup, e.g. `2026-11-29`. Asks first. |
| `vaulby uninstall`     | Remove the scheduled agent (keeps config and all backup files).     |

Every command also accepts `--json`, which prints newline-delimited JSON events instead of text. The app uses this mode; see [docs/json-contract.md](docs/json-contract.md).

```
$ vaulby status
┌  Vaulby status
│
◇  Scheduler
│  Agent: loaded (com.user.vaulby)
│  Log: ~/Library/Logs/vaulby.log
│  Schedule: Every 2 weeks on Sunday at 03:00
│
◇  Backups
│  Root: ~/Library/Mobile Documents/com~apple~CloudDocs/Documents/security/vaulby-backups
│  Last backup: 2026-11-29
│  Interval gating: every 14 days
│
└  ✔ Status – 2026-12-21 10:00:00
```

## Interval schedules (e.g. every 2 weeks)

launchd's `StartCalendarInterval` is calendar-based and can't express "every other week". So the agent fires on the base cadence (e.g. weekly on the chosen day and time) with `--scheduled`, and the engine skips runs until `BACKUP_INTERVAL_DAYS` have passed since the last backup:

- The last backup date is read from the dated folders in your backup directory. There is no separate state file.
- Manual runs (`vaulby backup`, or **Back up now** in the app) always back up.
- `0` or unset means "run on every cadence".

Each run also writes `~/.config/vaulby/last-run.json` (outcome, vault counts, error), which the app reads for its status and notifications. It plays no part in the interval decision.

## Manual setup

Configuration lives in `~/.config/vaulby/config.env`:

```
OP_SERVICE_ACCOUNT_TOKEN=ops_...your_token...
BACKUP_PATH=/Volumes/Backup/1password      # optional, default: iCloud Drive
BACKUP_INTERVAL_DAYS=14                    # optional
BACKUP_RETENTION=3m                        # optional, off by default
```

`BACKUP_RETENTION` removes old backups after each successful backup: a number followed by `d` (days, up to 365), `w` (weeks, up to 104) or `m` (months, up to 60). Dated folders older than that are deleted permanently, but the newest backup is always kept. Leave it out to keep every backup.

Keep it owner-only (`chmod 700 ~/.config/vaulby && chmod 600 ~/.config/vaulby/config.env`). Then run `vaulby setup` for the scheduler, or manage launchd by hand:

```bash
launchctl list | grep vaulby          # is it loaded?
launchctl start com.user.vaulby       # run a scheduled backup now
tail -f ~/Library/Logs/vaulby.log     # watch the log
```

## Output structure

```
…/backups/
└── 2026-12-21/
    ├── my-vault/
    │   ├── backup.json    # full item data
    │   └── backup.csv     # flattened fields, tab-separated
    └── work-vault/
        ├── backup.json
        └── backup.csv
```

A second run on the same day adds a time suffix (e.g. `my-vault-143052`).

## CSV columns

| Column   | Source                          |
| -------- | ------------------------------- |
| Title    | Item title                      |
| Url      | Primary URL of the item         |
| Username | Field with purpose USERNAME     |
| Password | Field with purpose PASSWORD     |
| OTPAuth  | OTP field value (TOTP seed URI) |
| Favorite | Whether the item is a favorite  |
| Archived | Whether the item is archived    |
| Tags     | Semicolon-separated tags        |
| Notes    | Field with purpose NOTES        |

## How it works

The 1Password CLI has no `export` command, so Vaulby:

1. lists vaults with `op vault list --format json`,
2. lists each vault's items with `op item list --vault <id> --format json`,
3. fetches every item with `op item get`, at most 3 at a time across all vaults,
4. writes `backup.json` and `backup.csv` per vault.

Every `op` call uses `--cache` and runs as a direct subprocess with an argument list, never through a shell. The token is passed in the environment, never on the command line.

## Development

The engine is Go (`cmd/`, `internal/`); the app is SwiftUI (`macos/`), and bundles the engine.

```bash
go test ./...                       # engine tests
golangci-lint run                   # lint
go run ./cmd/vaulby status     # run any command from source

brew install xcodegen
xcodegen generate --spec macos/project.yml
xcodebuild test -project macos/Vaulby.xcodeproj -scheme Vaulby -destination 'platform=macOS,arch=arm64'

macos/scripts/build-dmg.sh          # signed (or ad-hoc) DMG in dist/
```

`lefthook install` sets up the pre-push hook (golangci-lint, which also checks formatting, and `go test -race`). Releases, signing and notarization are described in [docs/macos-distribution.md](docs/macos-distribution.md).

## License

[MIT](LICENSE) © Dmytro Bobryshev

Vaulby is an independent project. It is not made by or affiliated with 1Password. 1Password is a trademark of AgileBits Inc.
