import Foundation

/// The engine's cleanup rule, so the app can show what the next backup will
/// remove. Keep it identical to internal/retention.
nonisolated enum RetentionMath {
  /// Backups dated before this day are removed. An overflowing day rolls into the next
  /// month (31 May minus 3 months is 3 March), as Go's AddDate does.
  static func cutoff(_ retention: Retention, now: Date, calendar: Calendar = .current) -> Date {
    var parts = calendar.dateComponents([.year, .month, .day], from: now)
    switch retention.unit {
    case .days: parts.day = (parts.day ?? 1) - retention.count
    case .weeks: parts.day = (parts.day ?? 1) - 7 * retention.count
    case .months: parts.month = (parts.month ?? 1) - retention.count
    }
    return calendar.date(from: parts) ?? calendar.startOfDay(for: now)
  }

  /// The dated folders the next cleanup removes, oldest first. The newest
  /// backup is always kept, however old it is.
  static func expired(_ dates: [String], retention: Retention, now: Date, calendar: Calendar = .current) -> [String] {
    let parsed = dates.compactMap { name in ScheduleMath.backupDate(name, calendar: calendar).map { (name, $0) } }
    guard let newest = parsed.max(by: { $0.1 < $1.1 }) else { return [] }
    let cutoff = cutoff(retention, now: now, calendar: calendar)
    return parsed
      .filter { $0.0 != newest.0 && $0.1 < cutoff }
      .sorted { $0.1 < $1.1 }
      .map(\.0)
  }
}
