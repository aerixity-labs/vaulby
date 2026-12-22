import Foundation

/// Schedule wording and dates. The wording matches the engine's
/// `schedule.Describe`, so the app and the CLI say the same thing.
nonisolated enum ScheduleMath {
  static let weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"]

  static func time(_ hour: Int, _ minute: Int) -> String {
    String(format: "%02d:%02d", hour, minute)
  }

  static func describe(_ s: Schedule) -> String {
    let at = "at " + time(s.hour, s.minute)
    let n = s.interval
    switch s.frequency {
    case .daily:
      return n == 1 ? "Every day \(at)" : "Every \(n) days \(at)"
    case .weekly:
      let day = weekdays.indices.contains(s.weekday) ? weekdays[s.weekday] : "day \(s.weekday)"
      return n == 1 ? "Every \(day) \(at)" : "Every \(n) weeks on \(day) \(at)"
    case .monthly:
      return n == 1 ? "On day \(s.day) of every month \(at)" : "On day \(s.day) every \(n) months \(at)"
    }
  }

  /// Minimum days between runs; 0 when every calendar fire should run.
  static func intervalDays(_ s: Schedule) -> Int {
    s.interval <= 1 ? 0 : s.interval * s.frequency.unitDays
  }

  /// When launchd next fires the agent after `date`.
  static func nextFire(after date: Date, schedule s: Schedule, calendar: Calendar = .current) -> Date? {
    var components = DateComponents(hour: s.hour, minute: s.minute, second: 0)
    switch s.frequency {
    case .daily: break
    // launchd counts weekdays from 0 = Sunday; Calendar from 1 = Sunday.
    case .weekly: components.weekday = s.weekday + 1
    case .monthly: components.day = s.day
    }
    return calendar.nextDate(after: date, matching: components, matchingPolicy: .nextTime)
  }

  /// The next fire that the interval gate will let through: the first fire at
  /// least `intervalDays` calendar days after the last backup.
  static func nextBackup(after date: Date, schedule s: Schedule, lastBackup: Date?, calendar: Calendar = .current)
    -> Date?
  {
    let gate = intervalDays(s)
    var candidate = date
    for _ in 0..<400 {
      guard let fire = nextFire(after: candidate, schedule: s, calendar: calendar) else { return nil }
      guard gate > 0, let lastBackup else { return fire }
      let days = calendar.dateComponents(
        [.day], from: calendar.startOfDay(for: lastBackup), to: calendar.startOfDay(for: fire)
      ).day ?? 0
      if days >= gate { return fire }
      candidate = fire
    }
    return nil
  }

  /// The next `count` backups, each one gated on the backup before it.
  static func upcoming(
    after date: Date, schedule s: Schedule, lastBackup: Date?, count: Int, calendar: Calendar = .current
  ) -> [Date] {
    var dates: [Date] = []
    var from = date
    var last = lastBackup
    while dates.count < count,
      let next = nextBackup(after: from, schedule: s, lastBackup: last, calendar: calendar)
    {
      dates.append(next)
      from = next
      last = next
    }
    return dates
  }

  /// Whether a backup is late: more than a day past the longer of the interval
  /// and one unit, with three more days for months of different lengths.
  static func isOverdue(_ s: Schedule, lastBackup: Date, now: Date, calendar: Calendar = .current) -> Bool {
    let expected = max(intervalDays(s), s.frequency.unitDays)
    let monthSlack = s.frequency == .monthly ? 3 : 0
    let days = calendar.dateComponents([.day], from: lastBackup, to: now).day ?? 0
    return days > expected + 1 + monthSlack
  }

  /// Parses a backup folder's "YYYY-MM-DD" name in the local time zone.
  static func backupDate(_ text: String, calendar: Calendar = .current) -> Date? {
    // Strict YYYY-MM-DD, like the engine's gate; anything else is not a backup.
    let pieces = text.split(separator: "-", omittingEmptySubsequences: false)
    guard pieces.map(\.count) == [4, 2, 2], pieces.allSatisfy({ $0.allSatisfy { $0.isASCII && $0.isNumber } }) else { return nil }
    let parts = pieces.compactMap { Int($0) }
    guard parts.count == 3, (1...12).contains(parts[1]), (1...31).contains(parts[2]) else { return nil }
    let components = DateComponents(year: parts[0], month: parts[1], day: parts[2])
    guard components.isValidDate(in: calendar) else { return nil }
    return calendar.date(from: components)
  }
}
