import Foundation

// Mirrors of the engine's `--json` contract (docs/json-contract.md); field names match
// the Go structs, so change both sides together.

nonisolated enum Frequency: String, Codable, CaseIterable, Sendable {
  case daily, weekly, monthly

  var unitDays: Int {
    switch self {
    case .daily: 1
    case .weekly: 7
    case .monthly: 28
    }
  }
}

nonisolated struct Schedule: Codable, Equatable, Sendable {
  var frequency: Frequency
  var interval: Int
  var weekday: Int
  var day: Int
  var hour: Int
  var minute: Int

  static let `default` = Schedule(frequency: .weekly, interval: 1, weekday: 0, day: 1, hour: 2, minute: 0)
}

nonisolated enum RetentionUnit: String, Codable, CaseIterable, Sendable {
  case days, weeks, months

  /// The engine's limits: about a year in days, two years in weeks, five in months.
  var maxCount: Int {
    switch self {
    case .days: 365
    case .weeks: 104
    case .months: 60
    }
  }
}

/// Remove backups older than `count` `unit`s after each successful backup.
nonisolated struct Retention: Codable, Equatable, Sendable {
  var count: Int
  var unit: RetentionUnit

  static let `default` = Retention(count: 3, unit: .months)
}

nonisolated struct OpStatus: Decodable, Equatable, Sendable {
  var installed: Bool
  var version: String?
}

nonisolated struct AgentStatus: Decodable, Equatable, Sendable {
  var label: String
  var path: String
  var installed: Bool
  var loaded: Bool
  var program: String?
  var programValid: Bool
}

nonisolated enum RunOutcome: String, Decodable, Sendable {
  case success, skipped, failed
}

nonisolated struct VaultResult: Decodable, Equatable, Sendable {
  var name: String
  var items: Int
  var dir: String
}

nonisolated struct RunError: Decodable, Equatable, Sendable {
  var code: EngineFailure.Code
  var message: String
}

nonisolated struct LastRun: Decodable, Equatable, Sendable {
  var startedAt: Date
  var finishedAt: Date
  var scheduled: Bool
  var outcome: RunOutcome
  var vaults: [VaultResult]
  var error: RunError?
  /// Dates of the old backups this run removed.
  var removed: [String]?
}

nonisolated struct EngineStatus: Decodable, Equatable, Sendable {
  var version: String
  var configured: Bool
  var configPath: String
  var op: OpStatus
  var homebrew: Bool
  var agent: AgentStatus
  var schedule: Schedule?
  var scheduleText: String?
  var intervalDays: Int
  var backupRoot: String
  var defaultBackupRoot: String
  var lastBackup: String?
  var lastRun: LastRun?
  var logPath: String
  /// nil when old backups are kept.
  var retention: Retention?
}

nonisolated struct VaultFolder: Decodable, Equatable, Sendable, Identifiable {
  var name: String
  var path: String
  var bytes: Int64
  var modified: Date

  var id: String { path }
}

nonisolated struct BackupRecord: Decodable, Equatable, Sendable, Identifiable {
  var date: String
  var path: String
  var bytes: Int64
  var vaults: [VaultFolder]

  var id: String { path }
}

nonisolated struct Vault: Decodable, Equatable, Sendable, Identifiable {
  var id: String
  var name: String
}

nonisolated struct VaultList: Decodable, Sendable {
  var vaults: [Vault]
}

nonisolated struct SavedToken: Decodable, Sendable {
  var token: String
}

nonisolated struct ConfigureInput: Encodable, Sendable {
  var token: String?
  var backupPath: String
  var schedule: Schedule
  var retention: Retention?

  private enum CodingKeys: String, CodingKey { case token, backupPath, schedule, retention }

  // `retention` is always written: the engine reads null as "keep every backup".
  func encode(to encoder: any Encoder) throws {
    var container = encoder.container(keyedBy: CodingKeys.self)
    try container.encodeIfPresent(token, forKey: .token)
    try container.encode(backupPath, forKey: .backupPath)
    try container.encode(schedule, forKey: .schedule)
    try container.encode(retention, forKey: .retention)
  }
}

nonisolated struct DeleteResult: Decodable, Equatable, Sendable {
  var date: String
  var path: String
}

nonisolated struct ConfigureResult: Decodable, Equatable, Sendable {
  var configPath: String
  var agentPath: String
  var backupPath: String
  var schedule: String
  var intervalDays: Int
  /// The saved cleanup policy; nil keeps every backup.
  var retention: Retention?
  var program: String
}

/// An error the engine reported, with its stable code.
nonisolated struct EngineFailure: Error, Equatable, Sendable, LocalizedError {
  var code: Code
  var message: String

  /// The engine's stable error codes and the app's own. Unknown codes still decode.
  nonisolated struct Code: RawRepresentable, Hashable, Codable, Sendable {
    let rawValue: String

    init(rawValue: String) { self.rawValue = rawValue }

    static let opMissing = Code(rawValue: "op_missing")
    static let tokenInvalid = Code(rawValue: "token_invalid")
    static let notConfigured = Code(rawValue: "not_configured")
    static let destinationUnwritable = Code(rawValue: "destination_unwritable")
    static let opFailed = Code(rawValue: "op_failed")
    static let agentFailed = Code(rawValue: "agent_failed")
    static let brewMissing = Code(rawValue: "brew_missing")
    static let invalidInput = Code(rawValue: "invalid_input")
    static let cancelled = Code(rawValue: "cancelled")
    static let `internal` = Code(rawValue: "internal")
    static let engineMissing = Code(rawValue: "engine_missing")
    static let engineLaunch = Code(rawValue: "engine_launch")
  }

  var errorDescription: String? { message }

  static let missingEngine = EngineFailure(
    code: .engineMissing, message: "The backup engine is missing from the app. Reinstall Vaulby.")

  static func launch(_ error: any Error) -> EngineFailure {
    EngineFailure(code: .engineLaunch, message: "Could not start the backup engine: \(error.localizedDescription)")
  }
}

nonisolated extension EngineFailure {
  /// Any error as a failure to show; an `EngineFailure` passes through unchanged.
  init(_ error: any Error) {
    self = error as? EngineFailure ?? EngineFailure(code: .internal, message: error.localizedDescription)
  }
}
