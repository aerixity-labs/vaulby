package apperr_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
)

func TestCodes(t *testing.T) {
	t.Parallel()

	// The macOS app matches on these strings: they must never change.
	tests := []struct {
		code apperr.Code
		want string
	}{
		{apperr.OpMissing, "op_missing"},
		{apperr.TokenInvalid, "token_invalid"},
		{apperr.NotConfigured, "not_configured"},
		{apperr.DestinationUnwritable, "destination_unwritable"},
		{apperr.OpFailed, "op_failed"},
		{apperr.AgentFailed, "agent_failed"},
		{apperr.BrewMissing, "brew_missing"},
		{apperr.InvalidInput, "invalid_input"},
		{apperr.Cancelled, "cancelled"},
		{apperr.Internal, "internal"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, string(tt.code))
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()

	t.Run("nil stays nil", func(t *testing.T) {
		t.Parallel()

		assert.NoError(t, apperr.Wrap(apperr.OpFailed, nil))
	})

	t.Run("keeps the message and the chain", func(t *testing.T) {
		t.Parallel()

		base := errors.New("boom")
		err := apperr.Wrap(apperr.OpFailed, base)

		require.EqualError(t, err, "boom")
		require.ErrorIs(t, err, base)
		assert.Equal(t, apperr.OpFailed, apperr.CodeOf(err))
	})
}

func TestNew(t *testing.T) {
	t.Parallel()

	err := apperr.New(apperr.InvalidInput, "bad input")
	require.EqualError(t, err, "bad input")
	assert.Equal(t, apperr.InvalidInput, apperr.CodeOf(err))
}

func TestCodeOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want apperr.Code
	}{
		{name: "plain error is internal", err: errors.New("x"), want: apperr.Internal},
		{name: "nil is internal", err: nil, want: apperr.Internal},
		{name: "wrapped by fmt", err: fmt.Errorf("ctx: %w", apperr.New(apperr.OpMissing, "x")), want: apperr.OpMissing},
		{name: "outermost code wins", err: apperr.Wrap(apperr.TokenInvalid, apperr.New(apperr.OpFailed, "x")), want: apperr.TokenInvalid},
		{name: "context cancellation", err: fmt.Errorf("op: %w", context.Canceled), want: apperr.Cancelled},
		{name: "cancellation beats any code", err: apperr.Wrap(apperr.AgentFailed, context.Canceled), want: apperr.Cancelled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, apperr.CodeOf(tt.err))
		})
	}
}
