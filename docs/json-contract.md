# JSON contract

The Vaulby app drives the `vaulby` engine as a subprocess. With the
global `--json` flag, every command writes only newline-delimited JSON (one
object per line) to stdout. Anything else the engine writes goes to stderr.
Secrets are read from stdin, never from arguments.

The Swift mirror of these types is `macos/Vaulby/Engine/EngineModels.swift`.
Change both sides together.

## Exit codes

| Code | Meaning                          |
| ---- | -------------------------------- |
| 0    | Success                          |
| 1    | Failure; an `error` event says why |
| 130  | Cancelled (SIGINT or SIGTERM)    |

## Events

Every line has a `type`. Fields not listed are absent.

| `type`       | Fields                                              | Sent by                     |
| ------------ | --------------------------------------------------- | --------------------------- |
| `start`      | `title`                                             | commands with a timeline    |
| `task`       | `label`                                             | a long step starting        |
| `step`       | `message`, `details?` (string array)                | a step finishing            |
| `warning`    | `message`, `details?`                               | anything                    |
| `error`      | `code`, `message`, `details?`                       | any failure, last line      |
| `vaults`     | `vaults` (vault names)                              | `backup`                    |
| `progress`   | `vault`, `done`, `total`                            | `backup`, per item          |
| `vaultSaved` | `vault`, `items`, `dir`, `json`, `csv`              | `backup`, per vault, at end |
| `skipped`    | `lastBackup`, `intervalDays`, `nextDue`             | `backup --scheduled`        |
| `pruned`     | `dates` (removed backups, oldest first), `cutoff`   | `backup`, before `done`     |
| `done`       | `vaults` (count), `items`, `durationMs`             | `backup`                    |
| `result`     | `data`                                              | query commands, last line   |

A backup is all or nothing: `vaultSaved` arrives only after every vault was
fetched and moved into its dated folder. A failed or cancelled run saves nothing
and sends a `Nothing was saved` warning before its `error`.

Readers must ignore unknown `type`s and unknown fields.

### Error codes

`op_missing`, `token_invalid`, `not_configured`, `destination_unwritable`,
`op_failed`, `agent_failed`, `brew_missing`, `invalid_input`, `cancelled`,
`internal`.

## Commands

| Command                        | stdin                                  | `result.data`                         |
| ------------------------------ | -------------------------------------- | ------------------------------------- |
| `status --json`                | none                                   | status object (below)                 |
| `history --json`               | none                                   | backups, newest first                 |
| `verify-token --json`          | the token                              | `{vaults: [{id, name}]}`              |
| `verify-token --saved --json`  | none                                   | same, for the token in config.env     |
| `show-token --json`            | none                                   | `{token}`, the token in config.env    |
| `configure --json`             | `{token?, backupPath, schedule, retention}` | `{configPath, agentPath, backupPath, schedule, intervalDays, retention, program}` |
| `backup [--scheduled] --json`  | none                                   | none; events only                     |
| `install-op --json`            | none                                   | none; events only                     |
| `delete <date> --yes --json`   | none                                   | `{date, path}`                        |
| `uninstall --yes --json`       | none                                   | `{removed}`, false when nothing was installed |

`configure` without `token` keeps the saved one. It writes config.env, renders
the launchd plist and (re)installs the agent, pointing it at the running
engine binary. It also saves the schedule in config.env as
`BACKUP_SCHEDULE`, so the schedule survives `uninstall`.

`setup` is interactive and refuses `--json`. It keeps the saved retention
policy. `uninstall --json` and `delete --json` require `--yes`.

`delete` permanently removes one dated folder, `<backupRoot>/<date>`. A date
that is not `YYYY-MM-DD`, or has no real folder (a symlink does not count),
fails with `invalid_input`.

### Schedule

```json
{"frequency": "weekly", "interval": 2, "weekday": 0, "day": 1, "hour": 3, "minute": 0}
```

`frequency` is `daily`, `weekly` or `monthly`. `weekday` counts from 0 =
Sunday (launchd's numbering). `day` is 1–28.

### Retention

```json
{"count": 3, "unit": "months"}
```

or `null` for off, the default. `unit` is `days` (1-365), `weeks` (1-104) or
`months` (1-60). `configure` always takes the field: `null` turns retention
off. It is saved in config.env as `BACKUP_RETENTION=3m` (`d`, `w`, `m`).

After each successful backup, never after a failed or skipped one, the engine
deletes every dated folder directly under the backup root whose date is before
the cutoff: today's local date minus the period (Go's `AddDate`, so 3 months
before 31 May is 3 March). The newest dated folder is always kept. Symlinks,
files and other names are never touched. Deletion is permanent. A removal
error is a `warning`; the backup still succeeds.

`pruned.cutoff` is that cutoff as `YYYY-MM-DD`. The event is sent only when
something was removed, with a `step` for the timeline.

### Status

```json
{
  "version": "2.0.0",
  "configured": true,
  "configPath": "~/.config/vaulby/config.env",
  "op": {"installed": true, "version": "2.39.0"},
  "homebrew": true,
  "agent": {
    "label": "com.user.vaulby",
    "path": "~/Library/LaunchAgents/com.user.vaulby.plist",
    "installed": true,
    "loaded": true,
    "program": "/Applications/Vaulby.app/Contents/Helpers/vaulby",
    "programValid": true
  },
  "schedule": {"frequency": "weekly", "interval": 2, "weekday": 0, "day": 0, "hour": 3, "minute": 0},
  "scheduleText": "Every 2 weeks on Sunday at 03:00",
  "intervalDays": 14,
  "retention": {"count": 3, "unit": "months"},
  "retentionText": "3 months",
  "backupRoot": "…",
  "defaultBackupRoot": "…",
  "lastBackup": "2026-11-29",
  "lastRun": {
    "startedAt": "2026-11-29T03:00:00.123+01:00",
    "finishedAt": "2026-11-29T03:00:09.456+01:00",
    "scheduled": true,
    "outcome": "success",
    "vaults": [{"name": "Work", "items": 9, "dir": "…/2026-11-29/work"}],
    "removed": ["2026-08-02", "2026-08-16"]
  },
  "logPath": "~/Library/Logs/vaulby.log"
}
```

Paths are absolute in real output. `schedule` is parsed back from the
installed plist. With no agent installed (automatic backups off) it is the
schedule `configure` saved in config.env, and `null` when there is none, as
with a config.env written before `BACKUP_SCHEDULE` existed. `scheduleText`
describes `schedule` and is absent when it is `null`. `programValid` is
false when the agent runs something other than an executable `vaulby`
binary, such as the old Node.js CLI; the app then offers to repair it.
`lastRun.outcome` is `success`, `skipped` or `failed`, with `error: {code,
message}` when failed. `lastRun.removed` lists the backups retention removed
after that run and is absent when none were. `retention` is `null` and
`retentionText` absent when retention is off.

### History entry

```json
{
  "date": "2026-11-29",
  "path": "…/2026-11-29",
  "bytes": 2048,
  "vaults": [{"name": "work", "path": "…/2026-11-29/work", "bytes": 2048, "modified": "2026-11-29T03:00:05+01:00"}]
}
```

Times are RFC 3339, with or without fractional seconds.
