import Foundation
import Testing

@testable import Vaulby

/// An engine that answers each command with canned events instead of running a process.
nonisolated enum FakeEngine {
  /// Commands in `hanging` never finish on their own, like a backup still running.
  static func client(hanging: Set<String> = [], _ events: [String: [EngineEvent]] = [:]) -> EngineClient {
    EngineClient(executableURL: URL(fileURLWithPath: "/fake/vaulby")) { arguments, _ in
      AsyncThrowingStream { continuation in
        let command = arguments.first ?? ""
        for event in events[command] ?? [] { continuation.yield(event) }
        if hanging.contains(command) {
          // Holds the continuation until the consumer goes away.
          continuation.onTermination = { _ in _ = continuation }
        } else {
          continuation.finish()
        }
      }
    }
  }
}

/// Waits up to two seconds for `condition`, which the main actor's other work makes true.
func waitUntil(_ condition: () -> Bool, sourceLocation: SourceLocation = #_sourceLocation) async throws {
  for _ in 0..<200 where !condition() {
    try await Task.sleep(for: .milliseconds(10))
  }
  try #require(condition(), "timed out", sourceLocation: sourceLocation)
}

/// A backup folder's name for `date`, such as "2026-12-21".
nonisolated func folderName(_ date: Date, calendar: Calendar = .current) -> String {
  let parts = calendar.dateComponents([.year, .month, .day], from: date)
  return String(format: "%04d-%02d-%02d", parts.year!, parts.month!, parts.day!)
}

nonisolated enum TestStatus {
  /// A healthy install that backs up weekly and last did two days before `now`, changed by `change`.
  static func make(now: Date = .now, _ change: (inout EngineStatus) -> Void = { _ in }) -> EngineStatus {
    var status = EngineStatus(
      version: "1.2.0", configured: true, configPath: "/u/.config/vaulby/config.env",
      op: OpStatus(installed: true, version: "2.39.0"), homebrew: true,
      agent: AgentStatus(
        label: "com.user.vaulby", path: "/u/Library/LaunchAgents/com.user.vaulby.plist", installed: true,
        loaded: true, program: "/Applications/Vaulby.app/Contents/Helpers/vaulby", programValid: true),
      schedule: .make(.weekly, hour: 3), scheduleText: nil, intervalDays: 0, backupRoot: "/b",
      defaultBackupRoot: "/b", lastBackup: folderName(now.addingTimeInterval(-2 * 86_400)), lastRun: nil,
      logPath: "/u/Library/Logs/vaulby.log", retention: nil)
    change(&status)
    return status
  }
}

extension FakeEngine {
  /// `status` and `history` answers for an install whose last run was a scheduled failure at `finishedAt`.
  static func client(lastRunFinishedAt finishedAt: Date) -> EngineClient {
    let time = finishedAt.formatted(.iso8601)
    let status = """
      {"type":"result","data":{"version":"1.2.0","configured":true,"configPath":"/nonexistent/vaulby/config.env",
      "op":{"installed":true},"homebrew":true,"agent":{"label":"l","path":"p","installed":false,"loaded":false,
      "programValid":false},"intervalDays":0,"backupRoot":"/b","defaultBackupRoot":"/b",
      "lastRun":{"startedAt":"\(time)","finishedAt":"\(time)","scheduled":true,"outcome":"failed","vaults":[]},
      "logPath":"/l"}}
      """.replacingOccurrences(of: "\n", with: "")
    return client([
      "status": [.result(Data(status.utf8))],
      "history": [.result(Data(#"{"type":"result","data":[]}"#.utf8))],
    ])
  }
}
