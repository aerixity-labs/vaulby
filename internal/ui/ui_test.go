package ui_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/testutil"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// lipgloss colors output when the test's stdout is a terminal; compare plain text.
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return ansi.ReplaceAllString(s, "") }

func TestEvent_MarshalJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		event ui.Event
		want  string
	}{
		{name: "flattens data next to type", event: ui.Event{Type: "done", Data: map[string]any{"vaults": 2, "items": 9}}, want: `{"type":"done","vaults":2,"items":9}`},
		{name: "no data", event: ui.Event{Type: "start"}, want: `{"type":"start"}`},
		{name: "type wins over a data key", event: ui.Event{Type: "result", Data: map[string]any{"type": "other"}}, want: `{"type":"result"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			data, err := json.Marshal(tt.event)
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(data))
		})
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	t.Run("reports the result of a successful step", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		got, err := ui.Run(ui.NewJSON(&out), "Working...",
			func() (int, error) { return 42, nil },
			func(int) (string, []string) { return "Worked", []string{"n=42"} })
		require.NoError(t, err)
		assert.Equal(t, 42, got)
		assert.Equal(t, []map[string]any{
			{"type": "task", "label": "Working..."},
			{"type": "step", "message": "Worked", "details": []any{"n=42"}},
		}, testutil.Events(t, out.String()))
	})

	t.Run("returns the error and skips done", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		boom := errors.New("boom")
		_, err := ui.Run(ui.NewJSON(&out), "Working...",
			func() (int, error) { return 0, boom },
			func(int) (string, []string) { panic("done must not run") })
		require.ErrorIs(t, err, boom)
		assert.Equal(t, []map[string]any{{"type": "task", "label": "Working..."}}, testutil.Events(t, out.String()))
	})
}

func TestDo(t *testing.T) {
	t.Parallel()

	t.Run("reports the step once it succeeds", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		require.NoError(t, ui.Do(ui.NewJSON(&out), "Working...", func() error { return nil }, "Worked", "a", "b"))
		assert.Equal(t, []map[string]any{
			{"type": "task", "label": "Working..."},
			{"type": "step", "message": "Worked", "details": []any{"a", "b"}},
		}, testutil.Events(t, out.String()))
	})

	t.Run("returns the error without a step", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer

		boom := errors.New("boom")
		require.ErrorIs(t, ui.Do(ui.NewJSON(&out), "Working...", func() error { return boom }, "Worked"), boom)
		assert.Equal(t, []map[string]any{{"type": "task", "label": "Working..."}}, testutil.Events(t, out.String()))
	})
}

func TestTimestamp(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "2026-03-14 09:05:07", ui.Timestamp(time.Date(2026, 3, 14, 9, 5, 7, 0, time.UTC)))
}

func TestJSON(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	r := ui.NewJSON(&out)
	r.Start("Vaulby setup")
	r.Step("Saved <vault> & more", "→ /a", "→ /b")
	r.Step("No details")
	r.Warn("Careful", "detail")
	r.Fail("op_failed", "It broke")
	r.End("summary is not sent")

	task := r.Task("Fetching...")
	task.Update("Fetching... 1/2")
	task.Done("Fetched")
	r.Task("Failing...").Fail("Failing...")
	r.Emit(ui.Event{Type: "vaults", Data: map[string]any{"vaults": []string{"A"}}})

	assert.Equal(t, []map[string]any{
		{"type": "start", "title": "Vaulby setup"},
		{"type": "step", "message": "Saved <vault> & more", "details": []any{"→ /a", "→ /b"}},
		{"type": "step", "message": "No details"},
		{"type": "warning", "message": "Careful", "details": []any{"detail"}},
		{"type": "error", "code": "op_failed", "message": "It broke"},
		{"type": "task", "label": "Fetching..."},
		{"type": "step", "message": "Fetched"},
		{"type": "task", "label": "Failing..."},
		{"type": "vaults", "vaults": []any{"A"}},
	}, testutil.Events(t, out.String()))

	// The app reads stdout line by line, and HTML characters are not escaped.
	assert.Contains(t, out.String(), "Saved <vault> & more")
}

func TestHuman_static(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	r := ui.NewHuman(&out, false)
	r.Start("Vaulby backup")
	task := r.Task("Fetching...")
	task.Update("Fetching... 50/100")
	task.Done("Fetched 100 items", "from 2 vaults")
	r.Task("Checking...").Fail("Checking...")
	r.Warn("Careful")
	r.Emit(ui.Event{Type: "done"})
	r.End("✔ Backup complete")

	// Without a TTY (the launchd log) there are no spinner frames or line rewrites.
	assert.NotContains(t, out.String(), "\r")
	assert.NotContains(t, out.String(), "\x1b[2K")
	assert.Equal(t, "┌  Vaulby backup\n│\n"+
		"◇  Fetched 100 items\n│  from 2 vaults\n│\n"+
		"■  Checking...\n│\n"+
		"▲  Careful\n│\n"+
		"└  ✔ Backup complete\n\n", plain(out.String()))
}

// slowWriter yields on every write, so unlocked writers would interleave.
type slowWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *slowWriter) Write(p []byte) (int, error) {
	time.Sleep(time.Millisecond)

	w.mu.Lock()
	defer w.mu.Unlock()

	return w.buf.Write(p)
}

func TestHuman_entriesDoNotInterleave(t *testing.T) {
	t.Parallel()

	var out slowWriter

	r := ui.NewHuman(&out, false)

	var wg sync.WaitGroup

	for _, vault := range []string{"a", "b"} {
		wg.Go(func() {
			for i := range 5 {
				r.Step(fmt.Sprintf("Saved %s%d", vault, i), "→ "+vault+"/json", "→ "+vault+"/csv")
			}
		})
	}

	wg.Wait()

	lines := strings.Split(plain(out.buf.String()), "\n")
	for i, line := range lines {
		if vault, ok := strings.CutPrefix(line, "◇  Saved "); ok {
			require.Greater(t, len(lines), i+3)
			assert.Equal(t, []string{"│  → " + vault[:1] + "/json", "│  → " + vault[:1] + "/csv", "│"}, lines[i+1:i+4])
		}
	}
}

func TestHuman_spinner(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	r := ui.NewHuman(&out, true)
	task := r.Task("Fetching...")
	task.Update("Fetching... 1/2")
	task.Done("Fetched")

	// Done stops the spinner before printing, so the step is the last thing written.
	assert.True(t, strings.HasSuffix(plain(out.String()), "\r\x1b[2K◇  Fetched\n│\n"), "%q", out.String())

	failing := r.Task("Failing...")
	failing.Fail("Failing...")
	failing.Fail("Failing...")
	assert.True(t, strings.HasSuffix(plain(out.String()), "■  Failing...\n│\n■  Failing...\n│\n"))
}

func TestColors(t *testing.T) {
	t.Parallel()

	for _, color := range []func(string) string{ui.Green, ui.Red, ui.Yellow} {
		assert.Equal(t, "text", plain(color("text")))
	}
}

func TestCount(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "1 vault", ui.Count(1, "vault", "vaults"))
	assert.Equal(t, "0 vaults", ui.Count(0, "vault", "vaults"))
	assert.Equal(t, "14 days", ui.Count(14, "day", "days"))
}
