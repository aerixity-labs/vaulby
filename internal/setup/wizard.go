package setup

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// ErrCancelled reports that the user left the wizard.
var ErrCancelled = apperr.New(apperr.Cancelled, "cancelled")

// Wizard is the CLI's interactive onboarding: it checks the environment, collects and
// live-verifies the settings, applies them and offers to run the first backup.
type Wizard struct {
	Runner execx.Runner
	Out    ui.Reporter
	// Backup runs the first backup once setup is applied.
	Backup func(ctx context.Context) error
	Now    func() time.Time
}

// Run walks through setup. The order and validation match the TypeScript wizard.
func (w Wizard) Run(ctx context.Context) error {
	w.Out.Start("Vaulby setup")

	if err := w.ensureOp(ctx); err != nil {
		return err
	}

	in, err := w.collect(ctx)
	if err != nil {
		return err
	}

	configured, err := config.FileExists()
	if err != nil {
		return err
	}

	if configured {
		overwrite, err := Confirm("Vaulby is already configured. Overwrite the existing configuration?", false)
		if err != nil {
			return err
		}

		if !overwrite {
			w.Out.End(ui.Yellow("✖ Setup cancelled. Your existing settings were not changed."))

			return nil
		}
	}

	result, err := Apply(ctx, w.Runner, w.Out, in)
	if err != nil {
		return err
	}

	details := []string{"Backups will be stored in: " + result.BackupPath, "Schedule: " + result.Schedule}
	if result.Retention != nil {
		details = append(details, "Old backups: removed after "+result.Retention.Describe())
	}

	w.Out.Step("Setup complete", append(details,
		"Installed agent: "+result.AgentPath,
		"",
		"Check status:            vaulby status",
		"Run a backup anytime:    vaulby backup",
		"View logs:               tail -f "+launchd.LogPath(),
	)...)

	runNow, err := Confirm("Run your first backup now?", true)
	if err != nil {
		return err
	}

	if !runNow {
		w.Out.End(ui.Green("✔ Ready to go") + " – " + ui.Timestamp(w.Now()))

		return nil
	}

	w.Out.End(ui.Green("✔ Setup complete") + ". Starting the first backup.")

	return w.Backup(ctx)
}

func (w Wizard) ensureOp(ctx context.Context) error {
	version, err := op.Client{Runner: w.Runner}.Version(ctx)
	if err == nil {
		w.Out.Step("1Password CLI detected", "op v"+version)

		return nil
	}

	if !hasHomebrew(ctx, w.Runner) {
		w.Out.Fail(string(apperr.BrewMissing),
			"1Password CLI (op) not found, and Homebrew is not available to install it.",
			"Install it manually, then re-run setup:",
			"https://developer.1password.com/docs/cli/get-started/")

		return apperr.New(apperr.OpMissing, "1Password CLI (op) is required")
	}

	install, err := Confirm("1Password CLI (op) not found. Install it now via Homebrew?", true)
	if err != nil {
		return err
	}

	if !install {
		w.Out.End(ui.Yellow("✖ Setup cancelled. Vaulby needs the 1Password CLI."))

		return ErrCancelled
	}

	return InstallOp(ctx, w.Runner, w.Out)
}

func (w Wizard) collect(ctx context.Context) (Input, error) {
	token, err := w.verifiedToken(ctx)
	if err != nil {
		return Input{}, err
	}

	backupPath, err := promptBackupPath()
	if err != nil {
		return Input{}, err
	}

	s, err := promptSchedule()
	if err != nil {
		return Input{}, err
	}

	return Input{Token: token, BackupPath: backupPath, Schedule: s, Retention: savedRetention()}, nil
}

// The wizard does not ask about retention (the app sets it), so it keeps the
// saved policy: running setup again must not turn removal off.
func savedRetention() *retention.Policy {
	if policy, ok := config.Retention(); ok {
		return &policy
	}

	return nil
}

// huh validates synchronously, so the live check runs after each submit and retries on failure.
func (w Wizard) verifiedToken(ctx context.Context) (string, error) {
	for {
		var token string

		err := run(huh.NewInput().
			Title("1Password service account token (starts with ops_):").
			EchoMode(huh.EchoModePassword).
			Value(&token).
			Validate(func(v string) error {
				if strings.TrimSpace(v) == "" {
					return errors.New("service account token is required")
				}

				return nil
			}))
		if err != nil {
			return "", err
		}

		token = strings.TrimSpace(token)
		if w.verifyToken(ctx, token) {
			return token, nil
		}

		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
}

func (w Wizard) verifyToken(ctx context.Context, token string) bool {
	task := w.Out.Task("Verifying token with 1Password...")

	vaults, err := op.Client{Runner: w.Runner, Token: token}.ListVaults(ctx)
	if err != nil {
		task.Fail("Could not verify the token")
		w.Out.Fail(string(apperr.TokenInvalid),
			"Check that the token is complete and the service account has vault access.")

		return false
	}

	task.Done("Token verified: access to "+ui.Count(len(vaults), "vault", "vaults"), VaultSummary(vaults))

	return true
}

// VaultSummary lists vault names, or explains that none are granted yet.
func VaultSummary(vaults []op.Vault) string {
	if len(vaults) == 0 {
		return "No vaults granted yet. Give the service account access to a vault, and the next backup includes it."
	}

	return strings.Join(op.VaultNames(vaults), ", ")
}

func promptBackupPath() (string, error) {
	choice := "default"

	if err := run(huh.NewSelect[string]().
		Title("Where should backups be stored?").
		Options(
			huh.NewOption("Default: iCloud Drive ("+config.DefaultBackupRoot()+")", "default"),
			huh.NewOption("Custom path", "custom"),
		).
		Value(&choice)); err != nil {
		return "", err
	}

	if choice == "default" {
		return config.DefaultBackupRoot(), nil
	}

	var custom string

	if err := run(huh.NewInput().
		Title("Enter the backup directory path:").
		Placeholder("~/Backups/1password").
		Value(&custom).
		Validate(func(v string) error {
			_, err := normalizeBackupPath(v)

			return err
		})); err != nil {
		return "", err
	}

	return normalizeBackupPath(custom)
}

func promptSchedule() (schedule.Schedule, error) {
	frequency := schedule.Daily

	if err := run(huh.NewSelect[schedule.Frequency]().
		Title("How often should the backup run?").
		Options(
			huh.NewOption("Every day", schedule.Daily),
			huh.NewOption("Every week", schedule.Weekly),
			huh.NewOption("Every month", schedule.Monthly),
		).
		Value(&frequency)); err != nil {
		return schedule.Schedule{}, err
	}

	units := map[schedule.Frequency]string{schedule.Daily: "days", schedule.Weekly: "weeks", schedule.Monthly: "months"}

	interval, err := promptNumber("Run every how many "+units[frequency]+"?", 1, 0, "1", "Enter a whole number of 1 or more")
	if err != nil {
		return schedule.Schedule{}, err
	}

	s := schedule.Schedule{Frequency: frequency, Interval: interval}

	switch frequency {
	case schedule.Weekly:
		s.Weekday = 1
		options := make([]huh.Option[int], len(schedule.Weekdays))

		for i, name := range schedule.Weekdays {
			options[i] = huh.NewOption(name, i)
		}

		if err := run(huh.NewSelect[int]().Title("Which day of the week?").Options(options...).Value(&s.Weekday)); err != nil {
			return schedule.Schedule{}, err
		}
	case schedule.Monthly:
		if s.Day, err = promptNumber("Which day of the month? (1-28)", 1, schedule.MaxMonthDay, "1",
			"Enter a day between 1 and 28"); err != nil {
			return schedule.Schedule{}, err
		}
	case schedule.Daily:
	}

	s.Hour, s.Minute, err = promptTime()

	return s, err
}

func promptNumber(title string, minimum, maximum int, initial, msg string) (int, error) {
	value := initial

	err := run(huh.NewInput().Title(title).Value(&value).Validate(func(v string) error {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < minimum || (maximum > 0 && n > maximum) {
			return errors.New(msg)
		}

		return nil
	}))
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(strings.TrimSpace(value))
}

func promptTime() (hour, minute int, err error) {
	value := "02:00"

	if err := run(huh.NewInput().Title("Time of day to run (24-hour HH:MM):").Value(&value).
		Validate(func(v string) error {
			if _, _, ok := schedule.ParseTime(v); !ok {
				return errors.New("enter a valid 24-hour time, e.g. 02:00")
			}

			return nil
		})); err != nil {
		return 0, 0, err
	}

	hour, minute, _ = schedule.ParseTime(value)

	return hour, minute, nil
}

// Confirm asks a yes/no question, starting on initial. Ctrl-C becomes ErrCancelled.
func Confirm(title string, initial bool) (bool, error) {
	value := initial
	err := run(huh.NewConfirm().Title(title).Affirmative("Yes").Negative("No").Value(&value))

	return value, err
}

// prompt shows a field on the terminal; tests replace it.
var prompt = huh.Run

func run(field huh.Field) error {
	err := prompt(field)
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrCancelled
	}

	if err != nil {
		return fmt.Errorf("prompt: %w", err)
	}

	return nil
}
