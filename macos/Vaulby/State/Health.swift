import Foundation

/// The first problem with a configured install, most urgent first. The popover's
/// banner and the status pill both read it.
enum Attention: Equatable {
  case lastRunFailed
  case cliMissing
  case scheduleOff
  case scheduleUnloaded
  case needsRepair
  case overdue

  /// nil when nothing needs attention. While a backup runs, the last run's failure is old news.
  init?(_ status: EngineStatus, isRunning: Bool = false, now: Date = .now) {
    let agent = status.agent
    if status.lastRun?.failed == true, !isRunning {
      self = .lastRunFailed
    } else if !status.op.installed {
      self = .cliMissing
    } else if !agent.installed {
      self = .scheduleOff
    } else if !agent.loaded {
      self = .scheduleUnloaded
    } else if !agent.programValid {
      self = .needsRepair
    } else if let schedule = status.schedule, let last = status.lastBackupDate,
      ScheduleMath.isOverdue(schedule, lastBackup: last, now: now)
    {
      self = .overdue
    } else {
      return nil
    }
  }
}

/// The installation's overall state, for the status pill and menu bar icon.
enum Health: Equatable {
  case unknown
  case unavailable
  case running
  case ok
  case notConfigured
  case failing
  case cliMissing
  case scheduleOff
  case needsRepair
  case overdue

  init(status: EngineStatus?, refreshError: EngineFailure?, isRunning: Bool, now: Date = .now) {
    if isRunning {
      self = .running
    } else if let status {
      self = Self.of(status, now: now)
    } else {
      self = refreshError == nil ? .unknown : .unavailable
    }
  }

  private static func of(_ status: EngineStatus, now: Date) -> Health {
    guard status.configured else { return .notConfigured }
    return switch Attention(status, now: now) {
    case .lastRunFailed: .failing
    case .cliMissing: .cliMissing
    case .scheduleOff, .scheduleUnloaded: .scheduleOff
    case .needsRepair: .needsRepair
    case .overdue: .overdue
    case nil: .ok
    }
  }

  var tone: Tone {
    switch self {
    case .ok: .success
    case .running, .unknown: .neutral
    case .failing: .destructive
    case .unavailable, .notConfigured, .cliMissing, .scheduleOff, .needsRepair, .overdue: .warning
    }
  }

  var text: String {
    switch self {
    case .unknown: "Checking…"
    case .unavailable: "Unavailable"
    case .running: "Backing up"
    case .ok: "Up to date"
    case .notConfigured: "Not set up"
    case .failing: "Last run failed"
    case .cliMissing: "CLI missing"
    case .scheduleOff: "Schedule off"
    case .needsRepair: "Needs repair"
    case .overdue: "Overdue"
    }
  }
}
