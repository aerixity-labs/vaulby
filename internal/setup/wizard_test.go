package setup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/huh"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/testutil"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

func TestVerifiedToken_stopsWhenCancelled(t *testing.T) {
	prompts := 0
	previous := prompt
	prompt = func(huh.Field) error {
		prompts++
		if prompts > 1 {
			return errors.New("asked for the token again after cancellation")
		}

		return nil
	}

	t.Cleanup(func() { prompt = previous })

	ctx, cancel := context.WithCancel(t.Context())
	runner := testutil.NewRunner().Handle("op", nil, func(execx.Cmd) ([]byte, error) {
		cancel()

		return nil, context.Canceled
	})

	var out strings.Builder

	_, err := Wizard{Runner: runner, Out: ui.NewJSON(&out)}.verifiedToken(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, prompts)
}
