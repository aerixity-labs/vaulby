// Package cli is Vaulby's command tree. Setup is the default command, so
// running `vaulby` alone is the complete onboarding.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/migrate"
	"github.com/aerixity-labs/vaulby/internal/setup"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// Exit codes.
const (
	ExitOK        = 0
	ExitError     = 1
	ExitCancelled = 130
)

// App holds what commands share. Tests swap Runner, the streams and Now.
type App struct {
	Version string
	Runner  execx.Runner
	Stdin   io.Reader
	Stdout  io.Writer
	Stderr  io.Writer
	Now     func() time.Time

	json bool
	out  ui.Reporter
}

// New returns an App wired to the host.
func New(version string) *App {
	return &App{
		Version: version, Runner: execx.OS{},
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Now: time.Now,
	}
}

// newReporter builds the output for the parsed --json flag.
func (a *App) newReporter() ui.Reporter {
	if a.json {
		return ui.NewJSON(a.Stdout)
	}

	return ui.NewHuman(a.Stdout, isTerminal(a.Stdout))
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)

	return ok && term.IsTerminal(int(f.Fd()))
}

// Command annotations: labelKey names a command in its failure summary, and
// readOnlyKey marks one that changes nothing, so it skips the migration.
const (
	labelKey    = "label"
	readOnlyKey = "readOnly"
)

func label(name string) map[string]string { return map[string]string{labelKey: name} }

func readOnly(name string) map[string]string {
	return map[string]string{labelKey: name, readOnlyKey: "true"}
}

// Command builds the command tree.
func (a *App) Command() *cobra.Command {
	root := &cobra.Command{
		Use:           "vaulby",
		Short:         "Automatic 1Password vault backups on macOS",
		Version:       a.Version,
		Args:          cobra.NoArgs,
		Annotations:   label("Setup"),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			a.out = a.newReporter()
			if cmd.Annotations[readOnlyKey] == "" {
				a.migrate(cmd.Context())
			}

			return config.LoadFile()
		},
		RunE: func(cmd *cobra.Command, _ []string) error { return a.runSetup(cmd.Context()) },
	}

	root.SetVersionTemplate("{{.Version}}\n")
	root.PersistentFlags().BoolVar(&a.json, "json", false, "write NDJSON events for the Vaulby app")
	root.SetIn(a.Stdin)
	root.SetOut(a.Stdout)
	root.SetErr(a.Stderr)

	root.AddCommand(
		a.setupCommand(), a.backupCommand(), a.statusCommand(), a.uninstallCommand(),
		a.historyCommand(), a.deleteCommand(), a.verifyTokenCommand(), a.showTokenCommand(), a.configureCommand(), a.installOpCommand(),
	)

	return root
}

// migrate moves a get-reflect setup over before anything reads the config. A
// failure leaves the old setup working, so it is only a warning.
func (a *App) migrate(ctx context.Context) {
	program, err := setup.Program()
	if err != nil {
		program = "" // A `go run` binary can't run the agent; migrate leaves the old one.
	}

	if err := migrate.Run(ctx, a.Runner, program); err != nil {
		a.out.Warn("Could not move the old get-reflect setup to Vaulby", err.Error())
	}
}

// Execute runs the CLI with args and returns the process exit code.
func (a *App) Execute(ctx context.Context, args []string) int {
	root := a.Command()
	root.SetArgs(args)

	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		return ExitOK
	}

	return a.report(cmd, err)
}

func (a *App) report(cmd *cobra.Command, err error) int {
	code := apperr.CodeOf(err)

	out := a.out
	if out == nil { // The command failed before PersistentPreRunE, e.g. on a bad flag.
		out = a.newReporter()
	}

	switch {
	case a.json:
		out.Fail(string(code), err.Error())
	case code == apperr.Cancelled:
		_, _ = fmt.Fprintln(a.Stderr, "Cancelled.")
	default:
		name := cmd.Annotations[labelKey]
		if name == "" {
			name = "Command"
		}

		out.Fail(string(code), err.Error())
		out.End(ui.Red("✖ " + name + " failed"))
	}

	if code == apperr.Cancelled {
		return ExitCancelled
	}

	return ExitError
}

// result sends a command's final data. In JSON mode it is one
// {"type":"result","data":…} line.
func result(out ui.Reporter, data any) {
	out.Emit(ui.Event{Type: "result", Data: map[string]any{"data": data}})
}
