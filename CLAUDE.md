# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

> **Stack at a glance:** Go engine and CLI (cobra, huh + lipgloss, testify) · SwiftUI menu bar app for macOS 14+ on Apple Silicon (Swift 6, XcodeGen) · macOS launchd · 1Password CLI (`op`) · golangci-lint · lefthook · GoReleaser · release-please.

**Naming:** everything is **Vaulby**: the app (`Vaulby.app`, bundle id `com.aerixity.Vaulby`), the `vaulby` CLI and Homebrew cask, the Go module `github.com/aerixity-labs/vaulby`, `~/.config/vaulby`, the launchd label `com.user.vaulby`, `~/Library/Logs/vaulby.log`, and the Xcode project, targets and Swift module. The product used to be called get-reflect (GetReflect.app): `internal/migrate` moves such a setup (config dir, agent, log) the first time any command runs, the app imports the old app's preferences once, and it takes over an agent that runs the old app's engine. Those are the only places the old names belong, plus the historical npm package `get-reflect`. Inside the app the engine is `Contents/Helpers/vaulby`; in `Contents/MacOS` it would collide with the app's `Vaulby` executable on a case-insensitive disk. Brand assets come from the Vaulby brand kit; sources are in `macos/scripts/icon/` and `macos/dmg/background.svg`.

Always load the `golang-how-to` skill for any Go task in this repository, and `write-swift` for any Swift task.

## Commands

| Command                                                   | Purpose                                                  |
| --------------------------------------------------------- | -------------------------------------------------------- |
| `go test -race ./...`                                     | All engine tests.                                        |
| `go test ./internal/export -run TestToTSV`                | One package / one test.                                  |
| `golangci-lint run`                                       | Lint (config in `.golangci.yml`).                        |
| `govulncheck ./...`                                       | Known vulnerabilities.                                   |
| `go run ./cmd/vaulby status [--json]`                | Read-only install/backup status.                         |
| `go run ./cmd/vaulby history [--json]`               | Read-only list of past backups.                          |
| `xcodegen generate --spec macos/project.yml`              | Generate `macos/Vaulby.xcodeproj` (not committed).   |
| `xcodebuild test -project macos/Vaulby.xcodeproj -scheme Vaulby -destination 'platform=macOS,arch=arm64'` | App tests. |
| `TEST_RUNNER_SNAPSHOT_DIR=<dir> xcodebuild test …`        | Also render every app screen to PNGs, light and dark.    |
| `macos/scripts/build-dmg.sh`                              | Build, sign (Developer ID or ad-hoc), package the DMG.   |

`golangci-lint run` also checks formatting (gofumpt, goimports). `lefthook install` sets up the pre-push hook (golangci-lint, `go test -race -shuffle=on`). Run those plus the app tests before declaring work done.

**⚠️ Side effects:** `vaulby backup` reads every vault item from the real 1Password service account and writes into the user's backup directory. `setup` and `configure` overwrite `~/.config/vaulby/config.env` and reinstall the launchd agent; `uninstall` removes it; `install-op` runs `brew install`. The app's **Back up now**, **Repair schedule**, the **Back up automatically** switch, **Save** and setup call the same commands. Don't run any of them against the real machine without asking. `delete` and a backup with cleanup on remove backup folders permanently; never run them against the real backup root. `status`, `history`, `verify-token` and `show-token` are read-only and skip the get-reflect migration (`show-token` prints the saved token; never paste its output anywhere).

## Architecture

### Engine (`cmd/`, `internal/`)

`cmd/vaulby/main.go` cancels a root context on SIGINT/SIGTERM and hands off to `internal/cli` (cobra). The root command loads `config.env` into the environment and, except for read-only commands, runs `migrate` before any subcommand; `setup` is the default command.

- `backup`: `backup.Runner`: validate config → interval gate (scheduled runs) → `op` check → list vaults → fetch items (one global semaphore of 3 across all vaults, errgroup per vault) → `export` writes `backup.json` (op's raw JSON, re-indented, never re-marshalled) and the TSV `backup.csv` into a hidden `.vaulby-partial-*` staging folder in the root; only when every vault succeeded are they moved into `<root>/<YYYY-MM-DD>/<vault-slug>/`, so a failed run saves nothing. Staging folders older than a day are crash leftovers and get removed. Every run writes `last-run.json`.
- `op`: wrappers around the `op` CLI; `--cache` on every call, the token only in the environment.
- `config`: the only place that reads configuration from the environment (`HOME` for paths is the exception); `envfile.go` renders and writes `config.env`, `Save` writes it and exports the values for the rest of the run.
- `dated`: the only reader of the backup root's `YYYY-MM-DD` folders (`Parse`, `List`, `Latest`); the interval gate, retention, history and status all go through it.
- `fsutil`: `WriteOwnerOnly` and the 0600/0700 modes for every file and directory the engine writes.
- `retention`: the cleanup policy (`BACKUP_RETENTION`, e.g. `3m`). After a successful backup it deletes dated folders older than the cutoff, never the newest one and never anything that isn't a strict `YYYY-MM-DD` directory. The app mirrors the rule in `RetentionMath` to mark backups the next run will remove.
- `history`: lists dated backups; `Delete` removes one (the `delete <date>` command).
- `schedule`: the schedule model, its wording, launchd calendar mapping, and the interval gate (`IsBackupDue`).
- `launchd`: `NewAgent` + `Build` for the plist, parse, `Install` (write and reload)/unload, loaded check.
- `setup`: `Apply` (non-interactive core shared by the wizard and `configure`), the huh wizard, Homebrew preflight. `Program()` decides what the agent runs: this binary, with a Homebrew Cellar path mapped to the stable `<prefix>/bin/vaulby`.
- `status`: the read-only status report.
- `ui`: the `Reporter` used by every command: a timeline for terminals, plain lines when stdout isn't a TTY (launchd logs must not fill with spinner frames, so keep the static task), NDJSON events with `--json`.
- `apperr`: stable error codes (`op_missing`, `token_invalid`, …) that become exit codes and `error` events.
- `jscompat`: JavaScript trim/lowercase/`Number()` rules, kept so the Go engine reads existing configs and names folders exactly as the TypeScript CLI did.

### JSON contract

The app talks to the engine only through `--json` (NDJSON on stdout, secrets on stdin). Its full description is `docs/json-contract.md`; the Swift mirror is `macos/Vaulby/Engine/EngineModels.swift`. Change the Go event/result shape, the doc and the Swift models together.

### App (`macos/`)

XcodeGen spec `macos/project.yml`. A build phase compiles the engine with `go build` into `Vaulby.app/Contents/Helpers/vaulby`; `EngineClient` runs it with `Process` and decodes NDJSON. `AppModel` (`@Observable`, main actor) holds status, history and the running backup, refreshes when the popover opens and when `~/.config/vaulby` changes (no polling), and on launch silently repoints an agent that runs the engine of another copy of the app: always when that copy is gone, and also while it still exists (the old `GetReflect.app`) when this copy is installed in an Applications folder. Development builds never take over a working schedule, and the app does nothing at launch when it is the unit tests' host. It only *offers* to repair an agent that runs something else (the Homebrew CLI, the old Node.js CLI).

- `DesignSystem/`: Aerixity tokens (colours as light/dark pairs from the website's OKLCH values, Inter / Source Serif 4 Italic bundled under OFL, SF Mono for commands, radii, pill buttons, motion curves) and the components built on them. The layout follows affectUI: a `Card` is a grey tray holding a header (icon tile, title, action), a white panel with one hairline, and an optional footer; no double borders. Use these, not system styles. Recolour text with `textRole(_:color:)`: a `.foregroundStyle` after `textRole` has no effect. On macOS 26 a plain colour `.background` takes the container's rounded shape; draw an explicit shape when it must be square.
- `Features/`: MenuBar (popover), Main (the one window: sidebar pages Backups, Schedule, Account, General, About), Setup (shown inside that window until setup ends), Shared. `WindowCoordinator` owns the single plain `NSWindow` (SwiftUI scenes open behind other apps in an `LSUIElement` app) and closes the popover before any popover action that opens a window, Finder or a web page (`leavePopover`).
- Not sandboxed (it must run `op`, write LaunchAgents and arbitrary destinations); hardened runtime; distribution notes in `docs/macos-distribution.md`.

### The interval-gating design (read before touching scheduling)

launchd's `StartCalendarInterval` cannot express "every N weeks". The workaround:

- `BACKUP_INTERVAL_DAYS` in `config.env` (`schedule.IntervalToDays`); launchd fires at the base cadence with `backup --scheduled`.
- `BACKUP_SCHEDULE` in `config.env` keeps the schedule itself, so turning the agent off and on again restores it; `status` prefers the installed agent's calendar.
- On scheduled runs, `schedule.FindLastBackupDate` derives the last backup **from the dated folder names in the backup root** and `IsBackupDue` skips the run until the interval has passed. `last-run.json` is a status record for the app only; it never decides gating.
- Manual runs always back up.
- The app computes "next backup" with the same rule (`ScheduleMath.nextBackup`).

### Generated plist

The plist is machine-specific, rendered by `launchd.Build` and written straight into `~/Library/LaunchAgents`. Change the generator in `internal/launchd`, never a plist by hand.

## Testing conventions

- The subprocess seam is `execx.Runner`. Tests use `testutil.Runner` (fake `op`, `launchctl`, `brew` responses and call recording), never real binaries.
- `testutil.SetupEnv` gives each test a temp `HOME` and the env vars it needs; tests that set env vars can't be parallel (the linter is configured for that).
- Golden files under `internal/*/testdata/parity/` were generated from the TypeScript implementation before it was removed. They pin behaviour existing users depend on (TSV bytes, folder names, plist contents, schedule wording, config parsing). Don't regenerate them from Go output; a diff there is a behaviour change to justify.
- Shared fixtures: `testutil.SampleItem`, `MakeItemSummary`. Extend them rather than inlining items.
- App tests use Swift Testing. `SnapshotTests` renders screens only when `SNAPSHOT_DIR` is set; it asserts nothing about pixels.

## Code rules

- **No shell execution.** Every subprocess goes through `execx` with an argument list. Secrets (the token) go through the environment or stdin, never argv, and are never logged; `op` output may contain secrets too.
- **File modes:** backup files and `config.env` are 0600 in 0700 directories, written only under the backup root or the config dir.
- **Errors:** wrap with `%w` and context; return `apperr` codes at the boundaries the app sees. Deliberate ignores carry a comment saying why it's safe (e.g. unloading an agent that isn't loaded).
- **Comments** explain rationale, caveats and workarounds only; never restate the code. **Every comment block is at most 2 lines** (Go, Swift, shell, YAML), written with `//` (or `#`), never `/* */`. Exported Go identifiers get doc comments within that limit.
- **Go style:** gofmt, golangci-lint clean; small packages under `internal/`; no globals except the documented test seams (`setup.executable`, `setup.prompt`).
- **Swift style:** Swift 6 language mode, main actor by default, `@concurrent` for work that must leave it; value types first; `Logger`, not `print`. Engine models are `nonisolated` and `Sendable`.
- **Dependencies:** prefer well-known libraries (cobra, huh, lipgloss, howett.net/plist, godotenv, x/sync) over hand-rolled utilities.
