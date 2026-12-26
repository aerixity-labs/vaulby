// Package backup fetches every item of every vault and writes backup.json and
// backup.csv under <backup root>/<YYYY-MM-DD>/<vault-slug>/, all vaults or none.
package backup

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/dated"
	"github.com/aerixity-labs/vaulby/internal/export"
	"github.com/aerixity-labs/vaulby/internal/fsutil"
	"github.com/aerixity-labs/vaulby/internal/jscompat"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// concurrency is the most `op item get` calls in flight, across all vaults.
const concurrency = 3

// Options select how a run behaves.
type Options struct {
	// Scheduled runs honor the interval gate; manual runs always back up.
	Scheduled bool
}

// Runner performs backups.
type Runner struct {
	Op  op.Client
	Out ui.Reporter
	Now func() time.Time
}

// VaultResult describes one saved vault.
type VaultResult struct {
	Name  string `json:"name"`
	Items int    `json:"items"`
	Dir   string `json:"dir"`
}

// Run backs up all vaults. For a scheduled run it returns early, without
// touching op, while the configured interval has not elapsed.
func (r *Runner) Run(ctx context.Context, opts Options) error {
	rec := LastRun{StartedAt: r.Now(), Scheduled: opts.Scheduled}
	err := r.run(ctx, opts, &rec)
	r.record(rec, err)

	return err
}

// record saves how the run ended for the app. A run that cannot be recorded
// still happened, so that is only a warning.
func (r *Runner) record(rec LastRun, err error) {
	rec.FinishedAt = r.Now()
	if err != nil {
		rec.Outcome = OutcomeFailed
		rec.Error = &RunError{Code: string(apperr.CodeOf(err)), Message: err.Error()}
	}

	if writeErr := WriteLastRun(rec); writeErr != nil {
		r.Out.Warn("Could not record the run for the Vaulby app", writeErr.Error())
	}
}

func (r *Runner) run(ctx context.Context, opts Options, rec *LastRun) error {
	r.Out.Start("Vaulby backup")

	if err := ui.Do(r.Out, "Loading configuration...",
		func() error { return apperr.Wrap(apperr.NotConfigured, config.Validate()) },
		"Loaded configuration", "Service account token verified",
	); err != nil {
		return err
	}

	if opts.Scheduled {
		due, err := r.gate()
		if err != nil {
			return err
		}

		if !due {
			rec.Outcome = OutcomeSkipped

			return nil
		}
	}

	if _, err := ui.Run(r.Out, "Checking 1Password CLI...",
		func() (string, error) { return r.Op.Version(ctx) },
		func(version string) (string, []string) { return "Checked 1Password CLI", []string{"op v" + version} },
	); err != nil {
		return err
	}

	vaults, err := ui.Run(r.Out, "Discovering vaults...",
		func() ([]op.Vault, error) { return r.Op.ListVaults(ctx) },
		func(vaults []op.Vault) (string, []string) {
			names := strings.Join(op.VaultNames(vaults), ", ")

			return "Discovered vaults", []string{fmt.Sprintf("Found %s: %s", ui.Count(len(vaults), "vault", "vaults"), names)}
		},
	)
	if err != nil {
		return err
	}

	r.Out.Emit(ui.Event{Type: "vaults", Data: map[string]any{"vaults": op.VaultNames(vaults)}})

	results, err := r.backupAll(ctx, vaults, rec.StartedAt)
	rec.Vaults = results

	if err != nil {
		return err
	}

	rec.Outcome = OutcomeSuccess
	items := 0

	for _, result := range results {
		items += result.Items
	}

	done := map[string]any{"vaults": len(results), "items": items, "durationMs": r.Now().Sub(rec.StartedAt).Milliseconds()}
	rec.Removed = r.prune()

	r.Out.Emit(ui.Event{Type: "done", Data: done})
	r.Out.End(ui.Green("✔ Backup complete") + " – " + ui.Timestamp(r.Now()))

	return nil
}

// Old backups are removed only after a successful backup, and never the newest, which the
// interval gate needs. A removal problem is only a warning: the backup is saved.
func (r *Runner) prune() []string {
	policy, ok := config.Retention()
	if !ok {
		return nil
	}

	now := r.Now()

	removed, err := retention.Prune(config.BackupRoot(), policy, now)
	if len(removed) > 0 {
		cutoff := policy.Cutoff(now)

		r.Out.Emit(ui.Event{Type: "pruned", Data: map[string]any{
			"dates": removed, "cutoff": cutoff.Format(dated.Layout),
		}})
		r.Out.Step(
			fmt.Sprintf("Removed %s older than %s", ui.Count(len(removed), "backup", "backups"), cutoff.Format("2 Jan 2006")),
			strings.Join(removed, ", "),
		)
	}

	if err != nil {
		r.Out.Warn("Could not remove old backups", err.Error())
	}

	return removed
}

// launchd fires at the base cadence (e.g. every Monday); "every 2 weeks" is enforced here
// by skipping until enough days have passed since the newest dated folder.
func (r *Runner) gate() (due bool, err error) {
	intervalDays := config.IntervalDays()

	last, ok, err := dated.Latest(config.BackupRoot())
	if err != nil {
		return false, apperr.Wrap(apperr.DestinationUnwritable, err)
	}

	if schedule.IsBackupDue(last, ok, intervalDays, r.Now()) {
		return true, nil
	}

	lastDate := last.Format(dated.Layout)
	r.Out.Emit(ui.Event{Type: "skipped", Data: map[string]any{
		"lastBackup": lastDate, "intervalDays": intervalDays,
		"nextDue": last.AddDate(0, 0, intervalDays).Format(dated.Layout),
	}})
	r.Out.End(fmt.Sprintf("%s – last backup %s, next due after %s", ui.Yellow("● Skipped"), lastDate, ui.Count(intervalDays, "day", "days")))

	return false, nil
}

// fetchProgress is shared by every vault of a run: the semaphore caps `op item
// get` calls across all of them, and one task line counts their items.
type fetchProgress struct {
	task    ui.Task
	sem     *semaphore.Weighted
	total   atomic.Int64
	fetched atomic.Int64
}

func (p *fetchProgress) report() {
	p.task.Update(fmt.Sprintf("Fetching items... %d/%d", p.fetched.Load(), p.total.Load()))
}

func (p *fetchProgress) listed(n int) {
	p.total.Add(int64(n))
	p.report()
}

// fetchedOne counts an item and redraws the label every 100 items, keeping the output quiet.
func (p *fetchProgress) fetchedOne() {
	if n := p.fetched.Add(1); n%100 == 0 {
		p.report()
	}
}

// backupAll saves every vault into a staging folder and moves them into the dated folder
// only when all of them succeeded, so a failed run leaves the earlier backups as they were.
func (r *Runner) backupAll(ctx context.Context, vaults []op.Vault, started time.Time) ([]VaultResult, error) {
	root := config.BackupRoot()

	if err := removeStaleStages(root, r.Now()); err != nil {
		r.Out.Warn("Could not remove an unfinished backup", err.Error())
	}

	stage, err := createStage(root, started)
	if err != nil {
		return nil, apperr.Wrap(apperr.DestinationUnwritable, err)
	}

	defer func() {
		if err := os.RemoveAll(stage); err != nil {
			r.Out.Warn("Could not remove an unfinished backup", err.Error())
		}
	}()

	vaultsStaged, err := r.fetchAll(ctx, vaults, stage)

	var results []VaultResult
	if err == nil {
		results, err = commit(root, started.Format(dated.Layout), r.Now(), vaultsStaged)
	}

	if err != nil {
		r.Out.Warn("Nothing was saved", "Earlier backups are unchanged.")

		return nil, err
	}

	for _, result := range results {
		jsonPath := filepath.Join(result.Dir, "backup.json")
		csvPath := filepath.Join(result.Dir, "backup.csv")

		r.Out.Step(fmt.Sprintf("Saved %s (%d items)", result.Name, result.Items), "→ "+jsonPath, "→ "+csvPath)
		r.Out.Emit(ui.Event{Type: "vaultSaved", Data: map[string]any{
			"vault": result.Name, "items": result.Items, "dir": result.Dir, "json": jsonPath, "csv": csvPath,
		}})
	}

	return results, nil
}

func (r *Runner) fetchAll(ctx context.Context, vaults []op.Vault, stage string) ([]staged, error) {
	g, ctx := errgroup.WithContext(ctx)
	results := make([]staged, len(vaults))
	progress := &fetchProgress{
		task: r.Out.Task(fmt.Sprintf("Fetching items from %s...", ui.Count(len(vaults), "vault", "vaults"))),
		sem:  semaphore.NewWeighted(concurrency),
	}

	for i, vault := range vaults {
		// Each goroutine writes only its own slot and folder; Wait orders the writes before the reads.
		g.Go(func() error {
			result, err := r.backupVault(ctx, vault, filepath.Join(stage, strconv.Itoa(i)), progress)
			if err != nil {
				return fmt.Errorf("%s: %w", vault.Name, err)
			}

			results[i] = result

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		progress.task.Fail("Backup failed")

		return nil, err
	}

	progress.task.Done(fmt.Sprintf("Fetched %s from %s",
		ui.Count(int(progress.fetched.Load()), "item", "items"), ui.Count(len(vaults), "vault", "vaults")))

	return results, nil
}

func (r *Runner) backupVault(ctx context.Context, vault op.Vault, dir string, progress *fetchProgress) (staged, error) {
	summaries, err := r.Op.ListItems(ctx, vault.ID)
	if err != nil {
		return staged{}, err
	}

	progress.listed(len(summaries))

	raw := make([]json.RawMessage, len(summaries))

	// The group's context ends when Wait returns, so cancellation is checked on ctx.
	g, gctx := errgroup.WithContext(ctx)

	var done atomic.Int64

	for i, summary := range summaries {
		if err := progress.sem.Acquire(gctx, 1); err != nil {
			break
		}

		g.Go(func() error {
			defer progress.sem.Release(1)

			item, err := r.Op.GetItem(gctx, summary.ID, vault.ID)
			if err != nil {
				return err
			}

			raw[i] = item

			progress.fetchedOne()
			r.Out.Emit(ui.Event{Type: "progress", Data: map[string]any{
				"vault": vault.Name, "done": done.Add(1), "total": len(summaries),
			}})

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return staged{}, err
	}

	if err := ctx.Err(); err != nil {
		return staged{}, apperr.Wrap(apperr.Cancelled, err)
	}

	if err := save(dir, raw); err != nil {
		return staged{}, err
	}

	return staged{vault: vault, items: len(raw), dir: dir}, nil
}

// save writes one vault's backup.json and backup.csv into a new owner-only dir.
func save(dir string, raw []json.RawMessage) error {
	rows := make([]export.Row, len(raw))

	for i, item := range raw {
		var parsed export.Item
		if err := json.Unmarshal(item, &parsed); err != nil {
			return apperr.Wrap(apperr.OpFailed, fmt.Errorf("parse item %d: %w", i, err))
		}

		rows[i] = export.Flatten(parsed)
	}

	jsonData, err := export.JSONArray(raw)
	if err != nil {
		return apperr.Wrap(apperr.OpFailed, err)
	}

	if err := os.Mkdir(dir, fsutil.DirMode); err != nil {
		return apperr.Wrap(apperr.DestinationUnwritable, fmt.Errorf("create %s: %w", dir, err))
	}

	if err := writeSecret(filepath.Join(dir, "backup.json"), jsonData); err != nil {
		return err
	}

	return writeSecret(filepath.Join(dir, "backup.csv"), []byte(export.ToTSV(rows)))
}

func writeSecret(path string, data []byte) error {
	return apperr.Wrap(apperr.DestinationUnwritable, fsutil.WriteOwnerOnly(path, data))
}

var (
	nonSlug    = regexp.MustCompile(`[^a-z0-9-]`)
	dashRun    = regexp.MustCompile(`-+`)
	edgeDashes = regexp.MustCompile(`^-|-$`)
)

// SanitizeVaultName lowercases a vault name and replaces every other
// character with a hyphen, collapsing runs and trimming the ends.
func SanitizeVaultName(name string) string {
	slug := nonSlug.ReplaceAllString(jscompat.ToLower(name), "-")
	slug = dashRun.ReplaceAllString(slug, "-")

	return edgeDashes.ReplaceAllString(slug, "")
}

// Dir creates <root>/<date>/<slug>; a name without Latin letters or digits uses the vault ID.
// When the folder exists, it tries -HHmmss, then -HHmmss-2 and so on, so each run owns one.
func Dir(root string, vault op.Vault, date string, now time.Time) (string, error) {
	slug := SanitizeVaultName(vault.Name)
	if slug == "" {
		slug = cmp.Or(SanitizeVaultName(vault.ID), "vault")
	}

	parent := filepath.Join(root, date)
	if err := os.MkdirAll(parent, fsutil.DirMode); err != nil {
		return "", fmt.Errorf("create %s: %w", parent, err)
	}

	base := filepath.Join(parent, slug)
	dir := base

	for n := 1; ; n++ {
		err := os.Mkdir(dir, fsutil.DirMode)
		if err == nil {
			return dir, nil
		}

		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("create %s: %w", dir, err)
		}

		dir = base + "-" + now.Format("150405")
		if n > 1 {
			dir += "-" + strconv.Itoa(n)
		}
	}
}
