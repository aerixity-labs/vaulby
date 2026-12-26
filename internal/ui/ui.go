// Package ui renders output as a terminal timeline, as plain lines when stdout is not a
// terminal (the launchd log), or as NDJSON events for the macOS app (--json).
package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// Reporter receives everything a command wants to tell the user.
type Reporter interface {
	// Start opens a command's output.
	Start(title string)
	// Step records a finished step with optional detail lines.
	Step(msg string, details ...string)
	// Warn records a non-fatal problem.
	Warn(msg string, details ...string)
	// Fail records the error that ends the command.
	Fail(code, msg string, details ...string)
	// End closes the output with a summary line.
	End(msg string)
	// Task starts a step that takes time (a spinner on terminals).
	Task(label string) Task
	// Emit sends a structured event. Only the JSON reporter shows it.
	Emit(event Event)
}

// Task is a running step.
type Task interface {
	// Update changes the running label.
	Update(label string)
	// Done ends the step successfully.
	Done(msg string, details ...string)
	// Fail ends the step with an error label.
	Fail(label string)
}

// Event is one structured NDJSON record. Type names the event; Data holds its
// fields and is merged into the top-level object.
type Event struct {
	Type string
	Data map[string]any
}

// MarshalJSON flattens Data next to "type".
func (e Event) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(e.Data)+1)
	maps.Copy(out, e.Data)

	out["type"] = e.Type

	// The encoder's SetEscapeHTML does not reach a custom marshaler's own
	// output, so HTML escaping is turned off here as well.
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(out); err != nil {
		return nil, fmt.Errorf("encode %s event: %w", e.Type, err)
	}

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// Run wraps fn in a Task: the label shows while it runs, done describes the
// result, and a failure marks the label as failed.
func Run[T any](r Reporter, label string, fn func() (T, error), done func(T) (string, []string)) (T, error) {
	task := r.Task(label)

	result, err := fn()
	if err != nil {
		task.Fail(label)

		return result, err
	}

	msg, details := done(result)
	task.Done(msg, details...)

	return result, nil
}

// Do is Run for a step without a result: done and details describe it once fn
// succeeds.
func Do(r Reporter, label string, fn func() error, done string, details ...string) error {
	_, err := Run(r, label,
		func() (struct{}, error) { return struct{}{}, fn() },
		func(struct{}) (string, []string) { return done, details },
	)

	return err
}

// Timestamp formats t as "2006-01-02 15:04:05".
func Timestamp(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// Styles shared by the human reporters.
var (
	dim    = lipgloss.NewStyle().Faint(true)
	bold   = lipgloss.NewStyle().Bold(true)
	green  = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	red    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	yellow = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	gray   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

// Green colors s green. Green, Red and Yellow color summary fragments for End.
func Green(s string) string { return green.Render(s) }

// Red colors s red.
func Red(s string) string { return red.Render(s) }

// Yellow colors s yellow.
func Yellow(s string) string { return yellow.Render(s) }

// human writes the timeline. With animate false (no TTY), tasks print only
// their final line, so the launchd log holds no spinner frames.
type human struct {
	mu      sync.Mutex
	w       io.Writer
	animate bool
}

// NewHuman returns a timeline reporter writing to w.
func NewHuman(w io.Writer, animate bool) Reporter {
	return &human{w: w, animate: animate}
}

func (h *human) printf(format string, args ...any) {
	h.mu.Lock()
	defer h.mu.Unlock()

	_, _ = fmt.Fprintf(h.w, format, args...)
}

func (h *human) bar() string { return gray.Render("│") }

// entry prints one timeline entry: its icon and message, its detail lines and a spacer bar.
func (h *human) entry(icon, msg string, details []string) {
	var b strings.Builder

	fmt.Fprintf(&b, "%s  %s\n", icon, msg)

	for _, line := range details {
		fmt.Fprintf(&b, "%s  %s\n", h.bar(), dim.Render(line))
	}

	b.WriteString(h.bar() + "\n")
	h.printf("%s", b.String())
}

func (h *human) Start(title string) {
	h.printf("%s  %s\n%s\n", gray.Render("┌"), bold.Render(title), h.bar())
}

func (h *human) Step(msg string, details ...string) {
	h.entry(green.Render("◇"), msg, details)
}

func (h *human) Warn(msg string, details ...string) {
	h.entry(yellow.Render("▲"), yellow.Render(msg), details)
}

func (h *human) Fail(_, msg string, details ...string) {
	h.entry(red.Render("■"), red.Render(msg), details)
}

func (h *human) End(msg string) {
	h.printf("%s  %s\n\n", gray.Render("└"), msg)
}

// The timeline has no structured events.
func (h *human) Emit(Event) {}

func (h *human) Task(label string) Task {
	if !h.animate {
		return &staticTask{h: h}
	}

	t := &spinnerTask{h: h, label: label, stop: make(chan struct{}), stopped: make(chan struct{})}
	go t.spin()

	return t
}

// staticTask prints only the final step line: a spinner would fill the launchd log with frames.
type staticTask struct{ h *human }

func (t *staticTask) Update(string) {}

func (t *staticTask) Done(msg string, details ...string) { t.h.Step(msg, details...) }

func (t *staticTask) Fail(label string) { t.h.Fail("", label) }

type spinnerTask struct {
	h       *human
	mu      sync.Mutex
	label   string
	stop    chan struct{}
	stopped chan struct{}
	once    sync.Once
}

var frames = []string{"◒", "◐", "◓", "◑"}

func (t *spinnerTask) spin() {
	defer close(t.stopped)

	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()

	for i := 0; ; i++ {
		t.mu.Lock()
		label := t.label
		t.mu.Unlock()

		t.h.printf("\r\033[2K%s  %s", green.Render(frames[i%len(frames)]), label)

		select {
		case <-t.stop:
			t.h.printf("\r\033[2K")

			return
		case <-ticker.C:
		}
	}
}

func (t *spinnerTask) finish() {
	t.once.Do(func() { close(t.stop) })
	<-t.stopped
}

func (t *spinnerTask) Update(label string) {
	t.mu.Lock()
	t.label = label
	t.mu.Unlock()
}

func (t *spinnerTask) Done(msg string, details ...string) {
	t.finish()
	t.h.Step(msg, details...)
}

func (t *spinnerTask) Fail(label string) {
	t.finish()
	t.h.Fail("", label)
}

// jsonReporter writes one event object per line and nothing else, so the app
// can parse stdout line by line.
type jsonReporter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

// NewJSON returns an NDJSON reporter writing to w.
func NewJSON(w io.Writer) Reporter {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)

	return &jsonReporter{enc: enc}
}

func (j *jsonReporter) write(event Event) {
	j.mu.Lock()
	defer j.mu.Unlock()

	// A closed pipe means the app went away; there is no one left to tell.
	_ = j.enc.Encode(event)
}

func withDetails(data map[string]any, details []string) map[string]any {
	if len(details) > 0 {
		data["details"] = details
	}

	return data
}

func (j *jsonReporter) Start(title string) {
	j.write(Event{Type: "start", Data: map[string]any{"title": title}})
}

func (j *jsonReporter) Step(msg string, details ...string) {
	j.write(Event{Type: "step", Data: withDetails(map[string]any{"message": msg}, details)})
}

func (j *jsonReporter) Warn(msg string, details ...string) {
	j.write(Event{Type: "warning", Data: withDetails(map[string]any{"message": msg}, details)})
}

func (j *jsonReporter) Fail(code, msg string, details ...string) {
	j.write(Event{Type: "error", Data: withDetails(map[string]any{"code": code, "message": msg}, details)})
}

// End sends nothing: the summary is human text, and the result event carries the outcome.
func (j *jsonReporter) End(string) {}

func (j *jsonReporter) Emit(event Event) { j.write(event) }

func (j *jsonReporter) Task(label string) Task {
	j.write(Event{Type: "task", Data: map[string]any{"label": label}})

	return &jsonTask{j: j}
}

type jsonTask struct{ j *jsonReporter }

func (t *jsonTask) Update(string) {}

func (t *jsonTask) Done(msg string, details ...string) { t.j.Step(msg, details...) }

func (t *jsonTask) Fail(string) {}

// Count joins n and the singular or plural noun: "1 vault", "3 vaults".
func Count(n int, one, other string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}

	return fmt.Sprintf("%d %s", n, other)
}
