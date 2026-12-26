package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/backup"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/history"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/setup"
	"github.com/aerixity-labs/vaulby/internal/status"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

func (a *App) setupCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "setup",
		Annotations: label("Setup"),
		Short:       "Guided onboarding (default): prerequisites, token, schedule",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runSetup(cmd.Context()) },
	}
}

func (a *App) runSetup(ctx context.Context) error {
	if a.json {
		return apperr.New(apperr.InvalidInput, "setup is interactive; use `configure --json` instead")
	}

	return setup.Wizard{
		Runner: a.Runner,
		Out:    a.out,
		Backup: func(ctx context.Context) error { return a.runBackup(ctx, backup.Options{}) },
		Now:    a.Now,
	}.Run(ctx)
}

func (a *App) backupCommand() *cobra.Command {
	var scheduled bool

	cmd := &cobra.Command{
		Use:         "backup",
		Annotations: label("Backup"),
		Short:       "Back up all vaults now",
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runBackup(cmd.Context(), backup.Options{Scheduled: scheduled})
		},
	}
	cmd.Flags().BoolVar(&scheduled, "scheduled", false, "honor the configured interval (used by launchd)")

	return cmd
}

func (a *App) runBackup(ctx context.Context, opts backup.Options) error {
	runner := backup.Runner{Op: op.Client{Runner: a.Runner}, Out: a.out, Now: a.Now}

	return runner.Run(ctx, opts)
}

func (a *App) statusCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "status",
		Annotations: readOnly("Status"),
		Short:       "Show scheduler state, backup root, and last backup",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runStatus(cmd.Context()) },
	}
}

func (a *App) runStatus(ctx context.Context) error {
	s := status.Collect(ctx, a.Runner, a.Version)
	if a.json {
		result(a.out, s)

		return nil
	}

	printStatus(a.out, s)
	a.out.End(ui.Green("✔ Status") + " – " + ui.Timestamp(a.Now()))

	return nil
}

func printStatus(out ui.Reporter, s status.Status) {
	out.Start("Vaulby status")

	agent := ui.Yellow("not installed")

	switch {
	case s.Agent.Loaded:
		agent = ui.Green("loaded")
	case s.Agent.Installed:
		agent = ui.Yellow("installed but not loaded")
	}

	details := []string{fmt.Sprintf("Agent: %s (%s)", agent, s.Agent.Label), "Log: " + s.LogPath}
	if s.ScheduleText != "" {
		details = append(details, "Schedule: "+s.ScheduleText)
	}

	out.Step("Scheduler", details...)

	if s.Agent.Installed && !s.Agent.ProgramValid {
		out.Warn("The scheduled agent points at a program that no longer works",
			"Program: "+s.Agent.Program, "Run: vaulby setup")
	}

	last := s.LastBackup
	if last == "" {
		last = "never"
	}

	gating := "none (runs on every scheduled fire)"
	if s.IntervalDays > 0 {
		gating = "every " + ui.Count(s.IntervalDays, "day", "days")
	}

	backups := []string{"Root: " + s.BackupRoot, "Last backup: " + last, "Interval gating: " + gating}
	if s.RetentionText != "" {
		backups = append(backups, "Old backups: removed after "+s.RetentionText)
	}

	out.Step("Backups", backups...)

	if !s.Configured {
		out.Step(ui.Yellow("Not configured yet"), "Run: vaulby setup")
	}
}

func (a *App) historyCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "history",
		Annotations: readOnly("History"),
		Short:       "List past backups, newest first",
		Args:        cobra.NoArgs,
		RunE:        func(*cobra.Command, []string) error { return a.runHistory() },
	}
}

func (a *App) runHistory() error {
	root := config.BackupRoot()

	backups, err := history.List(root)
	if err != nil {
		return apperr.Wrap(apperr.DestinationUnwritable, err)
	}

	if a.json {
		result(a.out, backups)

		return nil
	}

	printHistory(a.out, root, backups)

	return nil
}

func printHistory(out ui.Reporter, root string, backups []history.Backup) {
	out.Start("Vaulby history")

	if len(backups) == 0 {
		out.End("No backups yet in " + root)

		return
	}

	for _, b := range backups {
		lines := make([]string, len(b.Vaults))
		for i, v := range b.Vaults {
			lines[i] = fmt.Sprintf("%s  %s", v.Name, humanize.IBytes(uint64(max(v.Bytes, 0))))
		}

		out.Step(fmt.Sprintf("%s  (%s)", b.Date, humanize.IBytes(uint64(max(b.Bytes, 0)))), lines...)
	}

	out.End(ui.Count(len(backups), "backup", "backups") + " in " + root)
}

func (a *App) uninstallCommand() *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:         "uninstall",
		Annotations: label("Uninstall"),
		Short:       "Remove the scheduled agent (keeps config and backups)",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runUninstall(cmd.Context(), yes) },
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the confirmation")

	return cmd
}

func (a *App) runUninstall(ctx context.Context, yes bool) error {
	a.out.Start("Vaulby uninstall")

	agent := launchd.AgentPath()

	if !launchd.Installed() {
		result(a.out, map[string]any{"removed": false})
		a.out.End(ui.Green("✔ Nothing to uninstall") + ". No scheduled agent is installed.")

		return nil
	}

	proceed, err := a.confirmed(yes,
		"Remove the scheduled backup agent? (config and existing backups are kept)",
		"✖ Uninstall cancelled.", "pass --yes to uninstall without a prompt")
	if err != nil || !proceed {
		return err
	}

	if err := launchd.Uninstall(ctx, a.Runner); err != nil {
		return apperr.Wrap(apperr.AgentFailed, err)
	}

	result(a.out, map[string]any{"removed": true})
	a.out.Step("Removed scheduled agent", "→ "+agent, "Config and backups were left untouched.")
	a.out.End(ui.Green("✔ Uninstalled") + " – " + ui.Timestamp(a.Now()))

	return nil
}

func (a *App) deleteCommand() *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:         "delete <date>",
		Annotations: label("Delete"),
		Short:       "Permanently delete one dated backup",
		Args:        cobra.ExactArgs(1),
		RunE:        func(_ *cobra.Command, args []string) error { return a.runDelete(args[0], yes) },
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the confirmation")

	return cmd
}

func (a *App) runDelete(date string, yes bool) error {
	a.out.Start("Vaulby delete")

	root := config.BackupRoot()

	// Checked before asking, so nobody confirms a typo.
	if _, err := history.Find(root, date); err != nil {
		return deleteError(err)
	}

	proceed, err := a.confirmed(yes,
		fmt.Sprintf("Permanently delete the backup from %s? This cannot be undone.", date),
		"✖ Delete cancelled.", "pass --yes to delete without a prompt")
	if err != nil || !proceed {
		return err
	}

	path, err := history.Delete(root, date)
	if err != nil {
		return deleteError(err)
	}

	result(a.out, map[string]any{"date": date, "path": path})
	a.out.Step("Deleted backup "+date, "→ "+path)
	a.out.End(ui.Green("✔ Deleted") + " – " + ui.Timestamp(a.Now()))

	return nil
}

func deleteError(err error) error {
	if errors.Is(err, history.ErrInvalidDate) || errors.Is(err, history.ErrNotFound) {
		return apperr.Wrap(apperr.InvalidInput, err)
	}

	return apperr.Wrap(apperr.DestinationUnwritable, err)
}

// confirmed asks before a destructive command. The app cannot answer a prompt,
// so in JSON mode --yes is required.
func (a *App) confirmed(yes bool, title, cancelled, yesHint string) (bool, error) {
	if yes {
		return true, nil
	}

	if a.json {
		return false, apperr.New(apperr.InvalidInput, yesHint)
	}

	proceed, err := setup.Confirm(title, false)
	if err != nil {
		return false, err
	}

	if !proceed {
		a.out.End(ui.Yellow(cancelled))
	}

	return proceed, nil
}

func (a *App) verifyTokenCommand() *cobra.Command {
	var saved bool

	cmd := &cobra.Command{
		Use:         "verify-token",
		Annotations: readOnly("Token check"),
		Short:       "Check a service account token read from stdin (or the saved one) and list its vaults",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runVerifyToken(cmd.Context(), saved) },
	}
	cmd.Flags().BoolVar(&saved, "saved", false,
		"verify the token saved in config.env instead of reading one from stdin")

	return cmd
}

// --saved lets the app list what the saved token can read without ever
// holding the token: it was loaded from config.env before the command ran.
func (a *App) runVerifyToken(ctx context.Context, saved bool) error {
	var (
		token string
		err   error
	)

	if saved {
		token, err = savedToken()
	} else {
		token, err = readSecret(a.Stdin)
	}

	if err != nil {
		return err
	}

	vaults, err := op.Client{Runner: a.Runner, Token: token}.ListVaults(ctx)
	if err != nil {
		if apperr.CodeOf(err) == apperr.OpFailed {
			return apperr.Wrap(apperr.TokenInvalid, err)
		}

		return err
	}

	if vaults == nil {
		vaults = []op.Vault{}
	}

	result(a.out, map[string]any{"vaults": vaults})

	if !a.json {
		a.out.Step("Token verified: access to "+ui.Count(len(vaults), "vault", "vaults"), setup.VaultSummary(vaults))
	}

	return nil
}

// showTokenCommand prints the saved token for the app. It goes to stdout only,
// never to the log or another event.
func (a *App) showTokenCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "show-token",
		Annotations: readOnly(""),
		Short:       "Print the service account token saved in config.env",
		Args:        cobra.NoArgs,
		RunE:        func(*cobra.Command, []string) error { return a.runShowToken() },
	}
}

func (a *App) runShowToken() error {
	token, err := savedToken()
	if err != nil {
		return err
	}

	if a.json {
		result(a.out, map[string]any{"token": token})

		return nil
	}

	if _, err := fmt.Fprintln(a.Stdout, token); err != nil {
		return fmt.Errorf("write token: %w", err)
	}

	return nil
}

// maxStdin bounds what a command reads from stdin: a token or the configure settings.
const maxStdin = 64 << 10

func savedToken() (string, error) {
	token := config.Token()
	if strings.TrimSpace(token) == "" {
		return "", apperr.New(apperr.NotConfigured, "no saved token; run setup")
	}

	return token, nil
}

func readSecret(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxStdin))
	if err != nil {
		return "", fmt.Errorf("read stdin: %w", err)
	}

	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", apperr.New(apperr.InvalidInput, "pipe the token on stdin")
	}

	return token, nil
}

func (a *App) configureCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "configure",
		Annotations: label("Configure"),
		Short:       "Apply settings read as JSON from stdin (used by the Vaulby app)",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runConfigure(cmd.Context()) },
	}
}

func (a *App) runConfigure(ctx context.Context) error {
	var in setup.Input

	dec := json.NewDecoder(io.LimitReader(a.Stdin, maxStdin))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&in); err != nil {
		return apperr.Wrap(apperr.InvalidInput, fmt.Errorf("read settings from stdin: %w", err))
	}

	a.out.Start("Vaulby configure")

	res, err := setup.Apply(ctx, a.Runner, a.out, in)
	if err != nil {
		return err
	}

	result(a.out, res)
	a.out.End(ui.Green("✔ Configured") + " – " + res.Schedule)

	return nil
}

func (a *App) installOpCommand() *cobra.Command {
	return &cobra.Command{
		Use:         "install-op",
		Annotations: label("Install"),
		Short:       "Install the 1Password CLI with Homebrew",
		Args:        cobra.NoArgs,
		RunE:        func(cmd *cobra.Command, _ []string) error { return a.runInstallOp(cmd.Context()) },
	}
}

func (a *App) runInstallOp(ctx context.Context) error {
	a.out.Start("Install the 1Password CLI")

	if err := setup.InstallOp(ctx, a.Runner, a.out); err != nil {
		return err
	}

	version, err := op.Client{Runner: a.Runner}.Version(ctx)
	if err != nil {
		return err
	}

	result(a.out, map[string]any{"version": version})
	a.out.End(ui.Green("✔ Installed") + " – op " + version)

	return nil
}
