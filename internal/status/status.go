// Package status gathers a read-only snapshot of the installation: the
// scheduler, the 1Password CLI, the backup root and the last run.
package status

import (
	"context"
	"path/filepath"

	"github.com/aerixity-labs/vaulby/internal/backup"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/dated"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
)

// Status is the snapshot. Its JSON form is part of the app contract.
type Status struct {
	Version           string             `json:"version"`
	Configured        bool               `json:"configured"`
	ConfigPath        string             `json:"configPath"`
	Op                OpStatus           `json:"op"`
	Homebrew          bool               `json:"homebrew"`
	Agent             AgentStatus        `json:"agent"`
	Schedule          *schedule.Schedule `json:"schedule"`
	ScheduleText      string             `json:"scheduleText,omitempty"`
	IntervalDays      int                `json:"intervalDays"`
	Retention         *retention.Policy  `json:"retention"`
	RetentionText     string             `json:"retentionText,omitempty"`
	BackupRoot        string             `json:"backupRoot"`
	DefaultBackupRoot string             `json:"defaultBackupRoot"`
	LastBackup        string             `json:"lastBackup,omitempty"`
	LastRun           *backup.LastRun    `json:"lastRun"`
	LogPath           string             `json:"logPath"`
}

// OpStatus describes the 1Password CLI.
type OpStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
}

// AgentStatus describes the scheduled LaunchAgent.
type AgentStatus struct {
	Label     string `json:"label"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Loaded    bool   `json:"loaded"`
	// Program is the executable the agent runs.
	Program string `json:"program,omitempty"`
	// ProgramValid is false when the program is missing or is the retired Node.js CLI;
	// setup must run again to repoint the agent.
	ProgramValid bool `json:"programValid"`
}

// Collect builds the snapshot. Missing pieces are reported as absent, not as
// errors: status must work on a machine that was never set up.
func Collect(ctx context.Context, runner execx.Runner, version string) Status {
	s := Status{
		Version:           version,
		ConfigPath:        config.FilePath(),
		Agent:             AgentStatus{Label: launchd.Label, Path: launchd.AgentPath()},
		IntervalDays:      config.IntervalDays(),
		BackupRoot:        config.BackupRoot(),
		DefaultBackupRoot: config.DefaultBackupRoot(),
		LogPath:           launchd.LogPath(),
	}

	s.Configured, _ = config.FileExists()

	if policy, ok := config.Retention(); ok {
		s.Retention = &policy
		s.RetentionText = policy.Describe()
	}

	if v, err := (op.Client{Runner: runner}).Version(ctx); err == nil {
		s.Op = OpStatus{Installed: true, Version: v}
	}

	// Running `brew --version` takes most of a second; status only needs to know it exists.
	_, brewErr := execx.LookPath("brew")
	s.Homebrew = brewErr == nil

	if agent, ok, err := launchd.ReadInstalled(); err == nil && ok {
		s.Agent.Installed = true
		s.Agent.Loaded = launchd.IsLoaded(ctx, runner)

		if len(agent.ProgramArguments) > 0 {
			s.Agent.Program = agent.ProgramArguments[0]
			s.Agent.ProgramValid = programValid(agent.ProgramArguments[0])
		}

		sched := schedule.FromCalendarInterval(agent.StartCalendarInterval, s.IntervalDays)
		s.Schedule = &sched
	} else if sched, ok := config.Schedule(); ok {
		s.Schedule = &sched
	}

	if s.Schedule != nil {
		s.ScheduleText = schedule.Describe(*s.Schedule)
	}

	if last, ok, err := dated.Latest(s.BackupRoot); err == nil && ok {
		s.LastBackup = last.Format(dated.Layout)
	}

	if run, ok, err := backup.ReadLastRun(); err == nil && ok {
		s.LastRun = &run
	}

	return s
}

func programValid(program string) bool {
	return filepath.Base(program) == "vaulby" && execx.IsExecutable(program)
}
