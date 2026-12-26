package setup

import (
	"context"
	"fmt"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// hasHomebrew reports whether `brew` can be run.
func hasHomebrew(ctx context.Context, runner execx.Runner) bool {
	_, err := runner.Run(ctx, execx.Cmd{Name: "brew", Args: []string{"--version"}})

	return err == nil
}

// InstallOp installs the 1Password CLI with Homebrew.
func InstallOp(ctx context.Context, runner execx.Runner, out ui.Reporter) error {
	if !hasHomebrew(ctx, runner) {
		return apperr.New(apperr.BrewMissing,
			"Homebrew is not available to install the 1Password CLI. Install it from https://developer.1password.com/docs/cli/get-started/")
	}

	err := ui.Do(out, "Installing 1Password CLI (this can take a minute)...",
		func() error {
			_, err := runner.Run(ctx, execx.Cmd{Name: "brew", Args: []string{"install", "1password-cli"}})

			return err
		},
		"Installed 1Password CLI",
	)
	if err != nil {
		return apperr.Wrap(apperr.OpMissing, fmt.Errorf("brew install 1password-cli: %w", err))
	}

	return nil
}
