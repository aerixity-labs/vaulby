package op_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

func client(runner *testutil.Runner) op.Client {
	return op.Client{Runner: runner}
}

// Ported from tests/services/op-cli.test.ts (execOp).
func TestClient_Exec(t *testing.T) {
	t.Parallel()

	t.Run("appends --cache and passes no environment without a token", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", nil, `{"result": true}`)

		out, err := client(runner).Exec(t.Context(), "vault", "list", "--format", "json")
		require.NoError(t, err)
		assert.JSONEq(t, `{"result": true}`, string(out))

		calls := runner.Calls()
		require.Len(t, calls, 1)
		assert.Equal(t, "op", calls[0].Name)
		assert.Equal(t, []string{"vault", "list", "--format", "json", "--cache"}, calls[0].Args)
		assert.Empty(t, calls[0].Env)
	})

	t.Run("does not modify the caller's arguments", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", nil, "")
		args := make([]string, 2, 8)
		copy(args, []string{"vault", "list"})

		_, err := client(runner).Exec(t.Context(), args...)
		require.NoError(t, err)
		assert.Equal(t, []string{"vault", "list"}, args[:2])
		assert.Equal(t, make([]string, 6), args[2:cap(args)], "--cache must not be written into spare capacity")
	})

	t.Run("fails on a non-zero exit", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Fail("op", nil, errors.New("command failed"))

		_, err := client(runner).Exec(t.Context(), "vault", "list")
		require.ErrorContains(t, err, "command failed")
		assert.Equal(t, apperr.OpFailed, apperr.CodeOf(err))
	})

	t.Run("passes a token override through the child environment, never argv", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", nil, "[]")

		_, err := op.Client{Runner: runner, Token: "ops_test"}.Exec(t.Context(), "vault", "list")
		require.NoError(t, err)

		calls := runner.Calls()
		require.Len(t, calls, 1)
		assert.Equal(t, []string{"vault", "list", "--cache"}, calls[0].Args)
		assert.Equal(t, []string{"OP_SERVICE_ACCOUNT_TOKEN=ops_test"}, calls[0].Env)
		assert.NotContains(t, calls[0].Args, "ops_test")
	})

	t.Run("explains how to install op when the binary is missing", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Fail("op", nil, fmt.Errorf("op: %w", execx.ErrNotFound))

		_, err := client(runner).Exec(t.Context(), "vault", "list")
		require.ErrorContains(t, err, "brew install 1password-cli")
		require.ErrorIs(t, err, execx.ErrNotFound)
		assert.Equal(t, apperr.OpMissing, apperr.CodeOf(err))
	})

	t.Run("reports cancellation", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Fail("op", nil, context.Canceled)

		_, err := client(runner).Exec(t.Context(), "vault", "list")
		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, apperr.Cancelled, apperr.CodeOf(err))
	})
}

func TestClient_Version(t *testing.T) {
	t.Parallel()

	t.Run("runs op --version without --cache and trims the output", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", []string{"--version"}, "2.30.0\n")

		version, err := client(runner).Version(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "2.30.0", version)
		assert.Equal(t, []string{"op --version"}, runner.Lines())
	})

	t.Run("explains how to install op when the binary is missing", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Fail("op", nil, fmt.Errorf("op: %w", execx.ErrNotFound))

		_, err := client(runner).Version(t.Context())
		require.ErrorContains(t, err, "1Password CLI (op) not found. Install it with: brew install 1password-cli")
		assert.Equal(t, apperr.OpMissing, apperr.CodeOf(err))
	})
}

// Ported from tests/services/op-cli.test.ts (listVaults).
func TestClient_ListVaults(t *testing.T) {
	t.Parallel()

	t.Run("parses the JSON output", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", []string{"vault", "list"},
			`[{"id":"v1","name":"Personal"},{"id":"v2","name":"Work","content_version":7}]`)

		vaults, err := client(runner).ListVaults(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []op.Vault{{ID: "v1", Name: "Personal"}, {ID: "v2", Name: "Work"}}, vaults)
		assert.Equal(t, []string{"op vault list --format json --cache"}, runner.Lines())
	})

	t.Run("rejects output that is not JSON", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", nil, "[ERROR] nope")

		_, err := client(runner).ListVaults(t.Context())
		require.ErrorContains(t, err, "parse op vault list output")
		assert.Equal(t, apperr.OpFailed, apperr.CodeOf(err))
	})

	t.Run("returns no vaults on failure", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Fail("op", nil, errors.New("401"))

		vaults, err := client(runner).ListVaults(t.Context())
		require.Error(t, err)
		assert.Nil(t, vaults)
	})
}

// Ported from tests/services/op-cli.test.ts (listItems).
func TestClient_ListItems(t *testing.T) {
	t.Parallel()

	runner := testutil.NewRunner().Respond("op", []string{"item", "list"},
		string(testutil.MustJSON(t, []any{testutil.MakeItemSummary("i1", "Item 1")})))

	items, err := client(runner).ListItems(t.Context(), "vault-123")
	require.NoError(t, err)
	assert.Equal(t, []op.ItemSummary{{ID: "i1", Title: "Item 1"}}, items)
	assert.Equal(t, []string{"op item list --vault vault-123 --format json --cache"}, runner.Lines())
}

// Ported from tests/services/op-cli.test.ts (getItem).
func TestClient_GetItem(t *testing.T) {
	t.Parallel()

	t.Run("passes the item and vault IDs and returns op's bytes untouched", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", []string{"item", "get"}, string(testutil.SampleItem()))

		item, err := client(runner).GetItem(t.Context(), "item-1", "vault-1")
		require.NoError(t, err)
		assert.Equal(t, string(testutil.SampleItem()), string(item))
		assert.Equal(t, []string{"op item get item-1 --vault vault-1 --format json --cache"}, runner.Lines())
	})

	t.Run("rejects output that is not JSON", func(t *testing.T) {
		t.Parallel()

		runner := testutil.NewRunner().Respond("op", nil, `{"id":`)

		_, err := client(runner).GetItem(t.Context(), "item-1", "vault-1")
		require.ErrorContains(t, err, "invalid JSON for item item-1")
		assert.Equal(t, apperr.OpFailed, apperr.CodeOf(err))
	})
}

func TestVaultNames(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"Personal", "Work"}, op.VaultNames([]op.Vault{{ID: "1", Name: "Personal"}, {ID: "2", Name: "Work"}}))

	// The app's "vaults" event needs [], not null.
	names := op.VaultNames(nil)
	assert.NotNil(t, names)
	assert.Empty(t, names)
}
