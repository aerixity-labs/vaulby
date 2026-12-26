package setup

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/testutil"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

func TestHasHomebrew(t *testing.T) {
	t.Parallel()

	present := testutil.NewRunner().Respond("brew", []string{"--version"}, "Homebrew 4.5.0\n")
	assert.True(t, hasHomebrew(t.Context(), present))
	assert.Equal(t, []string{"brew --version"}, present.Lines())

	missing := testutil.NewRunner().Fail("brew", nil, fmt.Errorf("brew: %w", execx.ErrNotFound))
	assert.False(t, hasHomebrew(t.Context(), missing))
}

func TestInstallOp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		runner    *testutil.Runner
		wantCode  apperr.Code
		wantLines []string
	}{
		{
			name: "installs with Homebrew",
			runner: testutil.NewRunner().
				Respond("brew", []string{"--version"}, "Homebrew 4.5.0\n").
				Respond("brew", []string{"install", "1password-cli"}, ""),
			wantLines: []string{"brew --version", "brew install 1password-cli"},
		},
		{
			name:      "refuses without Homebrew",
			runner:    testutil.NewRunner().Fail("brew", nil, fmt.Errorf("brew: %w", execx.ErrNotFound)),
			wantCode:  apperr.BrewMissing,
			wantLines: []string{"brew --version"},
		},
		{
			name: "reports a failed install",
			runner: testutil.NewRunner().
				Respond("brew", []string{"--version"}, "Homebrew 4.5.0\n").
				Fail("brew", []string{"install"}, errors.New("network down")),
			wantCode:  apperr.OpMissing,
			wantLines: []string{"brew --version", "brew install 1password-cli"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			err := InstallOp(t.Context(), tt.runner, ui.NewJSON(&out))
			if tt.wantCode == "" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apperr.CodeOf(err))
			}

			assert.Equal(t, tt.wantLines, tt.runner.Lines())
		})
	}
}

func TestVaultSummary(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "No vaults granted yet. Give the service account access to a vault, and the next backup includes it.", VaultSummary(nil))
	assert.Equal(t, "Personal, Work", VaultSummary([]op.Vault{{ID: "1", Name: "Personal"}, {ID: "2", Name: "Work"}}))
}
