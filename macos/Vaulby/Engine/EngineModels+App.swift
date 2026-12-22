import Foundation

// What the app adds to the wire types: wording, limits and rules, kept apart from the contract.

nonisolated extension Frequency {
  /// The unit after a count, such as "week" or "weeks".
  func unit(count: Int) -> String {
    switch self {
    case .daily: count == 1 ? "day" : "days"
    case .weekly: count == 1 ? "week" : "weeks"
    case .monthly: count == 1 ? "month" : "months"
    }
  }

  /// The longest interval the editor offers: about a year in each unit.
  var maxInterval: Int {
    switch self {
    case .daily: 30
    case .weekly: 52
    case .monthly: 12
    }
  }
}

nonisolated extension EngineStatus {
  /// The day of the newest backup.
  var lastBackupDate: Date? { lastBackup.flatMap { ScheduleMath.backupDate($0) } }
}

nonisolated extension BackupRecord {
  /// The day the backup's folder is named after.
  var day: Date? { ScheduleMath.backupDate(date) }
}

nonisolated extension EngineFailure {
  /// What a person should read, by code.
  var title: String {
    switch code {
    case .opMissing: "1Password CLI not found"
    case .tokenInvalid: "The token was not accepted"
    case .notConfigured: "Vaulby is not set up yet"
    case .destinationUnwritable: "Can't write to the backup folder"
    case .opFailed: "1Password CLI failed"
    case .agentFailed: "Couldn't install the schedule"
    case .brewMissing: "Homebrew not found"
    case .cancelled: "Cancelled"
    default: "Vaulby couldn't finish"
    }
  }
}

nonisolated extension AgentStatus {
  /// The agent runs the engine inside a copy of this app, or `Contents/MacOS/get-reflect`
  /// from before the rename. Anything else is a command-line install the person chose.
  var runsAppEngine: Bool {
    guard let program else { return false }
    return program.contains(".app/Contents/Helpers/vaulby") || program.contains(".app/Contents/MacOS/get-reflect")
  }

  /// The schedule is off, not loaded, or points at a program that no longer runs.
  var needsRepair: Bool { !installed || !loaded || !programValid }

  /// Whether to repoint, silently, an agent that runs another copy of this app: when that copy
  /// is gone, or when this one is installed in Applications (taking over from GetReflect.app).
  func shouldRepoint(engine: String, bundle: URL, home: String) -> Bool {
    guard installed, runsAppEngine, let program, Self.resolved(program) != Self.resolved(engine) else { return false }
    let folder = bundle.standardizedFileURL.resolvingSymlinksInPath().deletingLastPathComponent().path
    return !programValid || folder == "/Applications" || folder == home + "/Applications"
  }

  private static func resolved(_ path: String) -> String {
    URL(fileURLWithPath: path).standardizedFileURL.resolvingSymlinksInPath().path
  }
}

extension LastRun {
  /// A run that was cancelled, by the user or by quitting, isn't a failure to warn about.
  var failed: Bool { outcome == .failed && error?.code != .cancelled }
}
