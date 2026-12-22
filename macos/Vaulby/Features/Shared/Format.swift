import Foundation

nonisolated enum Format {
  static func bytes(_ count: Int64) -> String {
    ByteCountFormatter.string(fromByteCount: count, countStyle: .file)
  }

  static func day(_ date: Date) -> String {
    date.formatted(.dateTime.weekday(.abbreviated).day().month(.abbreviated))
  }

  /// "21 Sep 2026", for dates that may be in another year.
  static func fullDay(_ date: Date) -> String {
    date.formatted(.dateTime.day().month(.abbreviated).year())
  }

  static func time(_ date: Date) -> String {
    date.formatted(.dateTime.hour().minute())
  }

  /// "Today", "Yesterday", "3 days ago": backups are dated by day, so finer
  /// units would claim precision the folder names don't have.
  static func relativeDay(_ date: Date, now: Date = .now) -> String {
    let calendar = Calendar.current
    let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: date), to: calendar.startOfDay(for: now))
      .day ?? 0
    switch days {
    case 0: return "Today"
    case 1: return "Yesterday"
    case 2...: return "\(inflected(days, "day")) ago"
    case -1: return "Tomorrow"
    default: return "In \(inflected(-days, "day"))"
    }
  }

  static func vaults(_ n: Int) -> String { inflected(n, "vault") }
  static func items(_ n: Int) -> String { inflected(n, "item") }
  static func backups(_ n: Int) -> String { inflected(n, "backup") }

  /// "3 vaults and 290 items saved in 8s.", and how many old backups a cleanup removed.
  static func backupSummary(vaults: Int, items: Int, durationMs: Int? = nil, removed: Int) -> String {
    let took = duration(durationMs).map { " in " + $0 } ?? ""
    var text = "\(Self.vaults(vaults)) and \(Self.items(items)) saved\(took)."
    if removed > 0 { text += " Removed \(backups(removed)) older than the cleanup age." }
    return text
  }

  /// "8s" or "1m 5s"; nil when unknown or under a second.
  static func duration(_ milliseconds: Int?) -> String? {
    guard let milliseconds, milliseconds >= 1000 else { return nil }
    return Duration.seconds(Double(milliseconds) / 1000).formatted(.units(allowed: [.minutes, .seconds], width: .narrow))
  }

  /// "1 vault", "2 vaults", through Foundation's grammar agreement.
  private static func inflected(_ n: Int, _ noun: String) -> String {
    String(AttributedString(localized: "^[\(n) \(noun)](inflect: true)").characters)
  }

  /// A path as Finder names it: iCloud Drive by name, the home folder as ~.
  static func path(_ path: String) -> String {
    let home = NSHomeDirectory()
    let iCloud = home + "/Library/Mobile Documents/com~apple~CloudDocs"
    if path == iCloud || path.hasPrefix(iCloud + "/") { return "iCloud Drive" + path.dropFirst(iCloud.count) }
    return path.hasPrefix(home) ? "~" + path.dropFirst(home.count) : path
  }

  /// The path under `locationName`: "Backups/1Password" inside iCloud Drive,
  /// the whole path anywhere else.
  static func subpath(_ path: String) -> String {
    let shown = Self.path(path)
    guard shown.hasPrefix("iCloud Drive/") else { return shown }
    return String(shown.dropFirst("iCloud Drive/".count))
  }

  /// A friendlier name for well-known backup locations.
  static func locationName(_ path: String) -> String {
    if path.contains("/Library/Mobile Documents/com~apple~CloudDocs/") { return "iCloud Drive" }
    return URL(fileURLWithPath: path).lastPathComponent
  }
}
