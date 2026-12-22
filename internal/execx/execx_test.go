package execx_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/execx"
)

// These run harmless system programs (echo, sh, printenv) to check the real
// runner. Tests of op, launchctl and brew use testutil.Runner instead.

func TestLookPath(t *testing.T) {
	t.Parallel()

	t.Run("finds a program on PATH", func(t *testing.T) {
		t.Parallel()

		path, err := execx.LookPath("sh")
		require.NoError(t, err)
		assert.FileExists(t, path)
	})

	t.Run("reports a missing program", func(t *testing.T) {
		t.Parallel()

		_, err := execx.LookPath("vaulby-no-such-program")
		require.ErrorIs(t, err, execx.ErrNotFound)
		assert.ErrorContains(t, err, "vaulby-no-such-program")
	})
}

func TestOS_Run(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cmd     execx.Cmd
		want    string
		wantErr string
	}{
		{name: "returns stdout", cmd: execx.Cmd{Name: "echo", Args: []string{"hello", "world"}}, want: "hello world\n"},
		{
			name: "passes arguments without a shell",
			cmd:  execx.Cmd{Name: "echo", Args: []string{"$HOME", "; rm -rf /", "`id`"}},
			want: "$HOME ; rm -rf / `id`\n",
		},
		{
			name: "appends Env to the environment",
			cmd:  execx.Cmd{Name: "sh", Args: []string{"-c", `printf %s "$VAULBY_TEST:${PATH:+path}"`}, Env: []string{"VAULBY_TEST=value"}},
			want: "value:path",
		},
		{
			name:    "carries stderr in the error",
			cmd:     execx.Cmd{Name: "sh", Args: []string{"-c", "echo '  went wrong  ' >&2; exit 3"}},
			wantErr: "sh: went wrong: exit status 3",
		},
		{
			name:    "names the command when stderr is empty",
			cmd:     execx.Cmd{Name: "sh", Args: []string{"-c", "exit 4"}},
			wantErr: "sh -c exit 4: exit status 4",
		},
		{
			name:    "reports a missing program",
			cmd:     execx.Cmd{Name: "vaulby-no-such-program"},
			wantErr: "vaulby-no-such-program: executable not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			out, err := execx.OS{}.Run(t.Context(), tt.cmd)
			if tt.wantErr != "" {
				assert.EqualError(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
		})
	}
}

func TestOS_Run_cancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := execx.OS{}.Run(ctx, execx.Cmd{Name: "sh", Args: []string{"-c", "sleep 5"}})
	assert.ErrorIs(t, err, context.Canceled)
}
