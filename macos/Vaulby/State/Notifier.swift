import OSLog
import UserNotifications

/// Posts backup results. Permission is requested only when the person turns
/// notifications on.
enum Notifier {
  private nonisolated static let log = Logger.app("notifications")

  static func requestAuthorization() async -> Bool {
    do {
      return try await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])
    } catch {
      log.error("Notification permission failed: \(error.localizedDescription, privacy: .public)")
      return false
    }
  }

  static func post(run: LastRun) async {
    let content = UNMutableNotificationContent()
    switch run.outcome {
    case .success:
      content.title = "Backup complete"
      content.body = Format.backupSummary(
        vaults: run.vaults.count, items: run.vaults.reduce(0) { $0 + $1.items }, removed: run.removed?.count ?? 0)
    case .failed:
      content.title = "Backup failed"
      content.body = run.error?.message ?? "Open Vaulby to see the error."
      content.sound = .default
    case .skipped:
      return
    }
    let request = UNNotificationRequest(
      identifier: "run-\(run.finishedAt.timeIntervalSince1970)", content: content, trigger: nil)
    do {
      try await UNUserNotificationCenter.current().add(request)
    } catch {
      log.error("Notification failed: \(error.localizedDescription, privacy: .public)")
    }
  }
}
