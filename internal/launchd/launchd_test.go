package launchd_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

var plistAgent = launchd.Agent{
	Label: "com.user.vaulby",
	ProgramArguments: []string{
		"/opt/homebrew/bin/node",
		"/opt/homebrew/lib/node_modules/get-reflect/dist/cli.js",
		"backup",
		"--scheduled",
	},
	WorkingDirectory:      "/Users/test",
	EnvironmentVariables:  map[string]string{"PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"},
	StartCalendarInterval: map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0},
	StandardOutPath:       "/Users/test/Library/Logs/vaulby.log",
	StandardErrorPath:     "/Users/test/Library/Logs/vaulby.log",
}

func buildAndParse(t *testing.T, in launchd.Agent) launchd.Agent {
	t.Helper()

	data, err := launchd.Build(in)
	require.NoError(t, err)

	agent, err := launchd.Parse(data)
	require.NoError(t, err)

	return agent
}

func TestPaths(t *testing.T) {
	t.Setenv("HOME", "/Users/test")

	assert.Equal(t, "/Users/test/Library/LaunchAgents/com.user.vaulby.plist", launchd.AgentPath())
	assert.Equal(t, "/Users/test/Library/Logs/vaulby.log", launchd.LogPath())
}

func TestNewAgent(t *testing.T) {
	t.Setenv("HOME", "/Users/test")

	interval := map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0}
	assert.Equal(t, launchd.Agent{
		Label:                 "com.user.vaulby",
		ProgramArguments:      []string{"/opt/homebrew/bin/vaulby", "backup", "--scheduled"},
		WorkingDirectory:      "/Users/test",
		EnvironmentVariables:  map[string]string{"PATH": "/usr/bin:/bin"},
		StartCalendarInterval: interval,
		StandardOutPath:       "/Users/test/Library/Logs/vaulby.log",
		StandardErrorPath:     "/Users/test/Library/Logs/vaulby.log",
	}, launchd.NewAgent("/opt/homebrew/bin/vaulby", interval, "/usr/bin:/bin"))
}

// Ported from tests/setup/launchd.test.ts (buildPlist), through a parse round trip.
func TestBuild(t *testing.T) {
	t.Parallel()

	t.Run("builds a plist with the injected values", func(t *testing.T) {
		t.Parallel()

		agent := buildAndParse(t, plistAgent)
		assert.Equal(t, "com.user.vaulby", agent.Label)
		assert.Equal(t, "/Users/test", agent.WorkingDirectory)
		assert.Equal(t, plistAgent.ProgramArguments, agent.ProgramArguments)
		assert.Equal(t, map[string]string{"PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"}, agent.EnvironmentVariables)
		assert.Equal(t, "/Users/test/Library/Logs/vaulby.log", agent.StandardOutPath)
		assert.Equal(t, "/Users/test/Library/Logs/vaulby.log", agent.StandardErrorPath)
	})

	t.Run("renders the calendar interval it is given", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0}, buildAndParse(t, plistAgent).StartCalendarInterval)
	})

	t.Run("omits Weekday and Day for a daily interval", func(t *testing.T) {
		t.Parallel()

		agent := plistAgent
		agent.StartCalendarInterval = map[string]int{"Hour": 6, "Minute": 30}
		assert.Equal(t, map[string]int{"Hour": 6, "Minute": 30}, buildAndParse(t, agent).StartCalendarInterval)
	})

	t.Run("escapes XML-special characters so the document still parses", func(t *testing.T) {
		t.Parallel()

		agent := plistAgent
		agent.WorkingDirectory = "/Users/a&b/<dir>"
		assert.Equal(t, "/Users/a&b/<dir>", buildAndParse(t, agent).WorkingDirectory)
	})

	t.Run("writes an XML plist ending in a newline", func(t *testing.T) {
		t.Parallel()

		data, err := launchd.Build(plistAgent)
		require.NoError(t, err)
		assert.Contains(t, string(data), "<?xml")
		assert.Contains(t, string(data), "<key>StartCalendarInterval</key>")
		assert.Equal(t, byte('\n'), data[len(data)-1])
	})
}

func TestParse(t *testing.T) {
	t.Parallel()

	_, err := launchd.Parse([]byte("not a plist"))
	assert.ErrorContains(t, err, "parse plist")
}

// The goldens are plists the TypeScript buildPlist wrote for the same options. The XML text
// differs (indentation, key order), so both are compared after parsing.
func TestBuild_parity(t *testing.T) {
	t.Parallel()

	var cases []struct {
		Name    string `json:"name"`
		Options struct {
			Label            string         `json:"label"`
			ProgramArguments []string       `json:"programArguments"`
			WorkingDir       string         `json:"workingDir"`
			CalendarInterval map[string]int `json:"calendarInterval"`
			LogPath          string         `json:"logPath"`
			PathEnv          string         `json:"pathEnv"`
		} `json:"options"`
	}
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "cases.json"), &cases)
	require.NotEmpty(t, cases)

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()

			want, err := launchd.Parse(testutil.ReadFile(t, filepath.Join("testdata", "parity", c.Name+".plist")))
			require.NoError(t, err)

			o := c.Options
			got := buildAndParse(t, launchd.Agent{
				Label:                 o.Label,
				ProgramArguments:      o.ProgramArguments,
				WorkingDirectory:      o.WorkingDir,
				EnvironmentVariables:  map[string]string{"PATH": o.PathEnv},
				StartCalendarInterval: o.CalendarInterval,
				StandardOutPath:       o.LogPath,
				StandardErrorPath:     o.LogPath,
			})
			assert.Equal(t, want, got)
		})
	}
}

// Ported from tests/setup/launchd.test.ts (installAgent).
func TestInstall(t *testing.T) {
	t.Run("writes the plist into LaunchAgents, tightens its mode and reloads it", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		dest := filepath.Join(home, "Library", "LaunchAgents", "com.user.vaulby.plist")

		// A stale, world-readable agent from an earlier install.
		require.NoError(t, os.MkdirAll(filepath.Dir(dest), 0o755))
		require.NoError(t, os.WriteFile(dest, []byte("old"), 0o600))
		require.NoError(t, os.Chmod(dest, 0o644))

		runner := testutil.NewRunner().Respond("launchctl", nil, "")

		got, err := launchd.Install(t.Context(), runner, plistAgent)
		require.NoError(t, err)

		want, err := launchd.Build(plistAgent)
		require.NoError(t, err)
		assert.Equal(t, dest, got)
		assert.Equal(t, want, testutil.ReadFile(t, dest))
		assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, dest))
		assert.Equal(t, []string{"launchctl unload " + dest, "launchctl load " + dest}, runner.Lines())
	})

	t.Run("creates LaunchAgents when missing", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		runner := testutil.NewRunner().Respond("launchctl", nil, "")

		dest, err := launchd.Install(t.Context(), runner, plistAgent)
		require.NoError(t, err)
		assert.FileExists(t, dest)
	})

	t.Run("tolerates a failing unload (agent not loaded yet) and still loads", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		runner := testutil.NewRunner().
			Fail("launchctl", []string{"unload"}, errors.New("Could not find specified service")).
			Respond("launchctl", []string{"load"}, "")

		dest, err := launchd.Install(t.Context(), runner, plistAgent)
		require.NoError(t, err)
		assert.Equal(t, []string{"launchctl unload " + dest, "launchctl load " + dest}, runner.Lines())
	})

	t.Run("fails when load fails", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		runner := testutil.NewRunner().
			Respond("launchctl", []string{"unload"}, "").
			Fail("launchctl", []string{"load"}, errors.New("Load failed: 5: Input/output error"))

		_, err := launchd.Install(t.Context(), runner, plistAgent)
		require.ErrorContains(t, err, "load agent")
		assert.ErrorContains(t, err, "Input/output error")
	})
}

func TestUninstall(t *testing.T) {
	t.Run("unloads and removes an installed agent", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		runner := testutil.NewRunner().Respond("launchctl", nil, "")
		dest, err := launchd.Install(t.Context(), runner, plistAgent)
		require.NoError(t, err)

		// launchctl fails when the agent is not loaded; removal still happens.
		runner = testutil.NewRunner().Fail("launchctl", []string{"unload"}, errors.New("not loaded"))

		assert.True(t, launchd.Installed())
		require.NoError(t, launchd.Uninstall(t.Context(), runner))
		assert.NoFileExists(t, dest)
		assert.False(t, launchd.Installed())
		assert.Equal(t, []string{"launchctl unload " + dest}, runner.Lines())
	})

	t.Run("no agent is not an error", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		runner := testutil.NewRunner().Fail("launchctl", []string{"unload"}, errors.New("not loaded"))

		require.NoError(t, launchd.Uninstall(t.Context(), runner))
		assert.False(t, launchd.Installed())
	})
}

func TestReadInstalled(t *testing.T) {
	t.Run("not installed", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		_, ok, err := launchd.ReadInstalled()
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("reads the installed agent", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		_, err := launchd.Install(t.Context(), testutil.NewRunner().Respond("launchctl", nil, ""), plistAgent)
		require.NoError(t, err)

		agent, ok, err := launchd.ReadInstalled()
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, plistAgent.ProgramArguments, agent.ProgramArguments)
	})

	t.Run("a corrupt agent is an error", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		require.NoError(t, os.MkdirAll(filepath.Dir(launchd.AgentPath()), 0o700))
		require.NoError(t, os.WriteFile(launchd.AgentPath(), []byte("garbage"), 0o600))

		_, ok, err := launchd.ReadInstalled()
		require.Error(t, err)
		assert.False(t, ok)
	})
}

func TestIsLoaded(t *testing.T) {
	t.Parallel()

	loaded := testutil.NewRunner().Respond("launchctl", []string{"list", launchd.Label}, "{}")
	assert.True(t, launchd.IsLoaded(t.Context(), loaded))
	assert.Equal(t, []string{"launchctl list com.user.vaulby"}, loaded.Lines())

	notLoaded := testutil.NewRunner().Fail("launchctl", nil, errors.New("Could not find service"))
	assert.False(t, launchd.IsLoaded(t.Context(), notLoaded))
}
