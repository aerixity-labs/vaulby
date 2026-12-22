import Foundation
import Testing

@testable import Vaulby

nonisolated extension Schedule {
  /// A schedule with only the fields a test cares about spelled out.
  static func make(
    _ frequency: Frequency, every interval: Int = 1, weekday: Int = 0, day: Int = 1, hour: Int = 0, minute: Int = 0
  ) -> Schedule {
    Schedule(frequency: frequency, interval: interval, weekday: weekday, day: day, hour: hour, minute: minute)
  }
}

struct ScheduleMathTests {
  @Test(arguments: [
    (Schedule.make(.daily, hour: 3), "Every day at 03:00"),
    (Schedule.make(.daily, every: 3, hour: 9, minute: 5), "Every 3 days at 09:05"),
    (Schedule.make(.weekly, weekday: 1, hour: 2), "Every Monday at 02:00"),
    (Schedule.make(.weekly, every: 2, hour: 3), "Every 2 weeks on Sunday at 03:00"),
    (Schedule.make(.monthly, day: 15, hour: 4, minute: 30), "On day 15 of every month at 04:30"),
    (Schedule.make(.monthly, every: 3), "On day 1 every 3 months at 00:00"),
  ])
  func `describes schedules like the engine`(schedule: Schedule, expected: String) {
    #expect(ScheduleMath.describe(schedule) == expected)
  }

  @Test(arguments: zip(
    [Schedule.make(.weekly), .make(.weekly, every: 2), .make(.monthly, every: 2), .make(.daily, every: 5)],
    [0, 14, 56, 5]))
  func `interval days match the engine gate`(schedule: Schedule, expected: Int) {
    #expect(ScheduleMath.intervalDays(schedule) == expected)
  }

  private var calendar: Calendar {
    var calendar = Calendar(identifier: .gregorian)
    calendar.timeZone = TimeZone(identifier: "Europe/Berlin")!
    return calendar
  }

  private func date(_ y: Int, _ m: Int, _ d: Int, _ h: Int = 0, _ min: Int = 0) -> Date {
    calendar.date(from: DateComponents(year: y, month: m, day: d, hour: h, minute: min))!
  }

  @Test func `next weekly fire maps launchd weekday to Calendar weekday`() throws {
    // 2026-12-21 is a Monday; launchd weekday 0 is Sunday.
    let schedule = Schedule.make(.weekly, hour: 3)
    let fire = try #require(ScheduleMath.nextFire(after: date(2026, 12, 21, 12), schedule: schedule, calendar: calendar))
    #expect(fire == date(2026, 12, 27, 3))
  }

  @Test func `next backup skips fires the interval gate would skip`() throws {
    let schedule = Schedule.make(.weekly, every: 2, hour: 3)
    let next = try #require(
      ScheduleMath.nextBackup(
        after: date(2026, 12, 21, 12), schedule: schedule, lastBackup: date(2026, 12, 20), calendar: calendar))
    #expect(next == date(2027, 1, 3, 3))
  }

  @Test func `next backup without a previous backup is the next fire`() throws {
    let schedule = Schedule.make(.daily, every: 3, hour: 6)
    let next = try #require(
      ScheduleMath.nextBackup(after: date(2026, 12, 21, 12), schedule: schedule, lastBackup: nil, calendar: calendar))
    #expect(next == date(2026, 12, 22, 6))
  }

  @Test(arguments: [
    // Every 2 weeks on Sunday, last backup 2026-11-29: the gate skips 3 Jan and 17 Jan.
    (Schedule.make(.weekly, every: 2, hour: 3), [2026, 11, 29], [[2026, 12, 27, 3], [2027, 1, 10, 3], [2027, 1, 24, 3]]),
    (Schedule.make(.monthly, day: 28, hour: 4), [2026, 12, 1], [[2026, 12, 28, 4], [2027, 1, 28, 4], [2027, 2, 28, 4]]),
    (Schedule.make(.daily, every: 3, hour: 6), [], [[2026, 12, 22, 6], [2026, 12, 25, 6], [2026, 12, 28, 6]]),
    (Schedule.make(.weekly, hour: 3), [], [[2026, 12, 27, 3], [2027, 1, 3, 3], [2027, 1, 10, 3]]),
  ])
  func `upcoming backups respect the interval gate`(schedule: Schedule, last: [Int], expected: [[Int]]) {
    let lastBackup = last.isEmpty ? nil : date(last[0], last[1], last[2])
    let dates = ScheduleMath.upcoming(
      after: date(2026, 12, 21, 12), schedule: schedule, lastBackup: lastBackup, count: 3, calendar: calendar)
    #expect(dates == expected.map { date($0[0], $0[1], $0[2], $0[3]) })
  }

  @Test(arguments: ["2026-11-29", "2024-02-29"])
  func `parses backup folder dates`(text: String) {
    #expect(ScheduleMath.backupDate(text, calendar: calendar) != nil)
  }

  @Test(arguments: ["", "2026-11", "notes", "2026-11-29-120000x", "2026-1-2", "2026-02-30", "+202-11-29"])
  func `rejects other folder names`(text: String) {
    #expect(ScheduleMath.backupDate(text, calendar: calendar) == nil)
  }

  @Test(arguments: zip(
    [Schedule.make(.weekly), .make(.weekly), .make(.weekly, every: 2), .make(.monthly), .make(.monthly)],
    [(8, false), (9, true), (15, false), (32, false), (33, true)]))
  func `overdue a day after the interval, with slack for months`(schedule: Schedule, days: (Int, Bool)) {
    let now = date(2026, 12, 21, 12)
    let last = calendar.date(byAdding: .day, value: -days.0, to: now)!
    #expect(ScheduleMath.isOverdue(schedule, lastBackup: last, now: now, calendar: calendar) == days.1)
  }
}

struct EngineModelsTests {
  private func event(_ json: String) throws -> EngineEvent {
    try EngineEvent.decode(line: Data(json.utf8))
  }

  @Test(arguments: zip(
    [
      #"{"type":"vaults","vaults":["Private","Work"]}"#,
      #"{"type":"progress","vault":"Work","done":3,"total":9}"#,
      #"{"type":"vaultSaved","vault":"Work","items":9,"dir":"/b/2026-12-21/work","json":"a","csv":"b"}"#,
      #"{"type":"done","vaults":2,"items":12,"durationMs":3400}"#,
      #"{"type":"pruned","dates":["2026-01-02","2026-02-01"],"cutoff":"2026-09-21"}"#,
    ],
    [
      EngineEvent.vaults(["Private", "Work"]),
      .progress(vault: "Work", done: 3, total: 9),
      .vaultSaved(vault: "Work", items: 9, dir: "/b/2026-12-21/work"),
      .done(vaults: 2, items: 12, durationMs: 3400),
      .pruned(dates: ["2026-01-02", "2026-02-01"], cutoff: "2026-09-21"),
    ]))
  func `decodes backup events`(json: String, expected: EngineEvent) throws {
    #expect(try event(json) == expected)
  }

  @Test func `decodes the configure result with its retention`() throws {
    let json = #"""
      {"configPath":"c","agentPath":"a","backupPath":"b","schedule":"Daily at 03:00","intervalDays":1,
       "retention":{"count":3,"unit":"months"},"program":"p"}
      """#
    let result = try JSONDecoder().decode(ConfigureResult.self, from: Data(json.utf8))
    #expect(result.retention == Retention(count: 3, unit: .months))
  }

  @Test(arguments: [
    ("/Applications/Vaulby.app/Contents/Helpers/vaulby", true),
    ("/Applications/GetReflect.app/Contents/MacOS/get-reflect", true),
    ("/opt/homebrew/bin/vaulby", false),
    ("/Users/me/Apps/Tool.app/Contents/MacOS/tool", false),
  ])
  func `recognises the app's own engine`(program: String, expected: Bool) {
    let agent = AgentStatus(
      label: "com.user.vaulby", path: "", installed: true, loaded: true, program: program, programValid: true)
    #expect(agent.runsAppEngine == expected)
  }

  @Test(arguments: [
    // Another copy that is gone: repoint, wherever this copy runs from.
    ("/Old/Vaulby.app/Contents/Helpers/vaulby", false, "/Users/me/Downloads/Vaulby.app", true),
    // A working copy elsewhere: only the installed copy takes over.
    ("/Old/GetReflect.app/Contents/MacOS/get-reflect", true, "/Applications/Vaulby.app", true),
    ("/Old/GetReflect.app/Contents/MacOS/get-reflect", true, "/Users/me/Applications/Vaulby.app", true),
    ("/Old/GetReflect.app/Contents/MacOS/get-reflect", true, "/Users/me/dev/Vaulby.app", false),
    // Already this copy, or a command-line install the person chose.
    ("/Applications/Vaulby.app/Contents/Helpers/vaulby", false, "/Applications/Vaulby.app", false),
    ("/opt/homebrew/bin/vaulby", false, "/Applications/Vaulby.app", false),
  ])
  func `repoints an agent that runs another copy of the app`(
    program: String, programValid: Bool, bundle: String, expected: Bool
  ) {
    let agent = AgentStatus(
      label: "com.user.vaulby", path: "", installed: true, loaded: true, program: program, programValid: programValid)
    let engine = bundle + "/Contents/Helpers/vaulby"
    #expect(agent.shouldRepoint(engine: engine, bundle: URL(fileURLWithPath: bundle), home: "/Users/me") == expected)
  }

  @Test func `decodes errors with their code`() throws {
    let decoded = try event(#"{"type":"error","code":"token_invalid","message":"bad token"}"#)
    #expect(decoded == .failure(EngineFailure(code: .tokenInvalid, message: "bad token")))
    #expect(EngineFailure(code: .tokenInvalid, message: "").title == "The token was not accepted")
    let unknown = try event(#"{"type":"error","code":"brand_new","message":"m"}"#)
    #expect(unknown == .failure(EngineFailure(code: EngineFailure.Code(rawValue: "brand_new"), message: "m")))
  }

  @Test func `keeps unknown events instead of failing`() throws {
    #expect(try event(#"{"type":"somethingNew","x":1}"#) == .unknown(type: "somethingNew"))
  }

  @Test func `decodes a status result`() throws {
    let line = #"""
      {"type":"result","data":{"version":"1.2.0","configured":true,"configPath":"/u/.config/vaulby/config.env",
      "op":{"installed":true,"version":"2.39.0"},"homebrew":true,
      "agent":{"label":"com.user.vaulby","path":"/u/Library/LaunchAgents/com.user.vaulby.plist",
      "installed":true,"loaded":true,"program":"/Applications/Vaulby.app/Contents/Helpers/vaulby","programValid":true},
      "schedule":{"frequency":"weekly","interval":2,"weekday":0,"day":0,"hour":3,"minute":0},
      "scheduleText":"Every 2 weeks on Sunday at 03:00","intervalDays":14,"backupRoot":"/b","defaultBackupRoot":"/b",
      "lastBackup":"2026-11-29",
      "lastRun":{"startedAt":"2026-11-29T03:00:00.123456+01:00","finishedAt":"2026-11-29T03:00:09Z","scheduled":true,
      "outcome":"success","vaults":[{"name":"Work","items":9,"dir":"/b/2026-11-29/work"}]},
      "logPath":"/u/Library/Logs/vaulby.log"}}
      """#.replacingOccurrences(of: "\n", with: "")
    let status = try EngineJSON.result(EngineStatus.self, from: Data(line.utf8))
    #expect(status.schedule?.frequency == .weekly)
    #expect(status.schedule?.weekday == 0)
    #expect(status.lastRun?.outcome == .success)
    #expect(status.lastRun?.vaults.first?.items == 9)
  }

  @Test func `decodes a history result`() throws {
    let line =
      #"{"type":"result","data":[{"date":"2026-11-29","path":"/b/2026-11-29","bytes":2048,"vaults":[{"name":"wizzard","path":"/b/2026-11-29/wizzard","bytes":2048,"modified":"2026-11-29T03:00:05.5+01:00"}]}]}"#
    let history = try EngineJSON.result([BackupRecord].self, from: Data(line.utf8))
    #expect(history.count == 1)
    #expect(history[0].vaults[0].name == "wizzard")
  }

  @Test func `configure always sends retention, null when off`() throws {
    let off = ConfigureInput(token: nil, backupPath: "/b", schedule: .default, retention: nil)
    let on = ConfigureInput(token: nil, backupPath: "/b", schedule: .default, retention: .init(count: 2, unit: .weeks))
    let offJSON = try #require(String(data: JSONEncoder().encode(off), encoding: .utf8))
    let onJSON = try #require(String(data: JSONEncoder().encode(on), encoding: .utf8))
    #expect(offJSON.contains(#""retention":null"#))
    #expect(!offJSON.contains("token"))
    #expect(onJSON.contains(#""unit":"weeks""#))
  }

  @Test func `wrapping an error keeps an engine failure as it is`() {
    let failure = EngineFailure(code: .tokenInvalid, message: "bad token")
    #expect(EngineFailure(failure) == failure)
    #expect(EngineFailure(CocoaError(.fileNoSuchFile)).code == .internal)
  }
}

struct BackupRunTests {
  @Test func `progress counts saved vaults as complete`() {
    var run = BackupRun()
    run.vaults = [
      VaultProgress(name: "A", done: 5, total: 10),
      VaultProgress(name: "B", done: 4, total: 4, saved: true),
    ]
    #expect(run.fraction == 0.75)
    #expect(run.totalItems == 14)
  }

  @Test func `empty run has no progress`() {
    #expect(BackupRun().fraction == 0)
  }

  @Test func `applies a backup's events in order`() {
    var run = BackupRun()
    run.apply(.task(label: "Listing vaults"))
    #expect(run.phase == "Listing vaults")
    run.apply(.vaults(["A", "B"]))
    #expect(run.phase == "Fetching items…")
    run.apply(.progress(vault: "A", done: 2, total: 4))
    run.apply(.vaultSaved(vault: "B", items: 3, dir: "/b/2026-12-21/b"))
    // A vault the list didn't name is added rather than dropped.
    run.apply(.progress(vault: "C", done: 1, total: 2))
    #expect(
      run.vaults == [
        VaultProgress(name: "A", done: 2, total: 4),
        VaultProgress(name: "B", done: 3, total: 3, saved: true, dir: "/b/2026-12-21/b"),
        VaultProgress(name: "C", done: 1, total: 2),
      ])
    run.apply(.done(vaults: 3, items: 6, durationMs: 1200))
    run.apply(.pruned(dates: ["2026-01-02"], cutoff: "2026-09-21"))
    run.apply(.warning(message: "ignored"))
    #expect(run.phase == "Backup complete")
    #expect(run.durationMs == 1200)
    #expect(run.removed == ["2026-01-02"])
  }

  @Test func `the strip shares ticks by items and fills each vault's share`() {
    var run = BackupRun()
    run.vaults = [
      VaultProgress(name: "A", done: 15, total: 30),
      VaultProgress(name: "B", done: 10, total: 10, saved: true),
    ]
    let ticks = run.ticks(44)
    #expect(ticks.count == 44)
    #expect(ticks.filter { $0.vault == 0 }.count == 33)
    #expect(ticks.filter { $0.vault == 0 && $0.filled }.count == 17)
    #expect(ticks.filter { $0.vault == 1 }.allSatisfy { $0.filled })
    #expect(BackupRun().ticks(4) == Array(repeating: BackupRun.Tick(vault: nil, filled: false), count: 4))
  }

  @Test func `says so when there is nothing to back up`() {
    var run = BackupRun()
    run.apply(.vaults([]))
    #expect(run.phase == "No vaults to back up")
    #expect(run.vaults.isEmpty)
  }
}

struct HealthTests {
  private let now = Date()

  private func day(daysAgo: Int) -> String {
    folderName(Calendar.current.date(byAdding: .day, value: -daysAgo, to: now)!)
  }

  private func status(_ change: (inout EngineStatus) -> Void = { _ in }) -> EngineStatus {
    TestStatus.make(now: now, change)
  }

  private func health(_ status: EngineStatus?, error: EngineFailure? = nil, running: Bool = false) -> Health {
    Health(status: status, refreshError: error, isRunning: running, now: now)
  }

  @Test func `a running backup comes first`() {
    #expect(health(status { $0.configured = false }, running: true) == .running)
  }

  @Test func `without a status it is checking, or unavailable after an error`() {
    #expect(health(nil) == .unknown)
    #expect(health(nil, error: .missingEngine) == .unavailable)
  }

  @Test func `reports the first problem it finds`() {
    let failedRun = LastRun(
      startedAt: now, finishedAt: now, scheduled: true, outcome: .failed, vaults: [], error: nil, removed: nil)
    #expect(health(status()) == .ok)
    #expect(health(status { $0.configured = false; $0.lastRun = failedRun }) == .notConfigured)
    #expect(health(status { $0.lastRun = failedRun; $0.op.installed = false }) == .failing)
    #expect(health(status { $0.op.installed = false; $0.agent.loaded = false }) == .cliMissing)
    #expect(health(status { $0.agent.loaded = false; $0.agent.programValid = false }) == .scheduleOff)
    #expect(health(status { $0.agent.programValid = false; $0.lastBackup = day(daysAgo: 30) }) == .needsRepair)
    #expect(health(status { $0.lastBackup = day(daysAgo: 30) }) == .overdue)
  }
}

struct AttentionTests {
  private let failedRun = LastRun(
    startedAt: .now, finishedAt: .now, scheduled: true, outcome: .failed, vaults: [], error: nil, removed: nil)

  @Test func `names the first problem`() {
    #expect(Attention(TestStatus.make()) == nil)
    #expect(Attention(TestStatus.make { $0.lastRun = failedRun; $0.op.installed = false }) == .lastRunFailed)
    #expect(Attention(TestStatus.make { $0.op.installed = false; $0.agent.installed = false }) == .cliMissing)
    #expect(Attention(TestStatus.make { $0.agent.installed = false; $0.agent.loaded = false }) == .scheduleOff)
    #expect(Attention(TestStatus.make { $0.agent.loaded = false; $0.agent.programValid = false }) == .scheduleUnloaded)
    #expect(Attention(TestStatus.make { $0.agent.programValid = false }) == .needsRepair)
  }

  @Test func `a running backup hides the last run's failure`() {
    let status = TestStatus.make { $0.lastRun = failedRun; $0.op.installed = false }
    #expect(Attention(status, isRunning: true) == .cliMissing)
  }

  @Test func `a cancelled run isn't a failure`() {
    var cancelled = failedRun
    cancelled.error = RunError(code: .cancelled, message: "Vault: context canceled")
    #expect(!cancelled.failed)
    #expect(Attention(TestStatus.make { $0.lastRun = cancelled }) == nil)
  }
}

struct FormatTests {
  @Test(arguments: zip(
    [Format.vaults(1), Format.vaults(3), Format.items(0), Format.backups(1)],
    ["1 vault", "3 vaults", "0 items", "1 backup"]))
  func `counts use singular and plural forms`(text: String, expected: String) {
    #expect(text == expected)
  }

  @Test(arguments: zip([0, -1, -5, 3], ["Today", "Yesterday", "5 days ago", "In 3 days"]))
  func `relative days`(offset: Int, expected: String) {
    let now = Date(timeIntervalSince1970: 1_800_000_000)
    #expect(Format.relativeDay(now + Double(offset) * 86_400, now: now) == expected)
  }

  @Test func `backup summaries`() {
    #expect(Format.backupSummary(vaults: 2, items: 12, removed: 0) == "2 vaults and 12 items saved.")
    #expect(
      Format.backupSummary(vaults: 1, items: 1, durationMs: 8_400, removed: 2)
        == "1 vault and 1 item saved in 8s. Removed 2 backups older than the cleanup age.")
    #expect(Format.duration(999) == nil)
  }

  @Test func `interval units follow the count`() {
    #expect(Frequency.weekly.unit(count: 1) == "week")
    #expect(Frequency.weekly.unit(count: 2) == "weeks")
    #expect(Frequency.daily.maxInterval == 30)
  }
}

struct RetentionMathTests {
  private let calendar = Calendar(identifier: .gregorian)

  private func date(_ y: Int, _ m: Int, _ d: Int, _ h: Int = 12) -> Date {
    calendar.date(from: DateComponents(year: y, month: m, day: d, hour: h))!
  }

  private func day(_ date: Date) -> String { folderName(date, calendar: calendar) }

  @Test(arguments: [
    (Retention(count: 10, unit: .days), "2026-12-11"),
    (Retention(count: 2, unit: .weeks), "2026-12-07"),
    (Retention(count: 3, unit: .months), "2026-09-21"),
    (Retention(count: 12, unit: .months), "2025-12-21"),
  ])
  func `cutoff steps back from today`(retention: Retention, expected: String) {
    #expect(day(RetentionMath.cutoff(retention, now: date(2026, 12, 21, 23), calendar: calendar)) == expected)
  }

  @Test func `month overflow rolls forward like Go`() {
    // 31 May minus 3 months is "31 Feb", which Go's AddDate normalises to 3 March.
    let cutoff = RetentionMath.cutoff(Retention(count: 3, unit: .months), now: date(2026, 5, 31), calendar: calendar)
    #expect(day(cutoff) == "2026-03-03")
  }

  @Test func `removes only backups before the cutoff, oldest first`() {
    let dates = ["2026-12-21", "2026-09-21", "2026-09-20", "notes", "2026-01-02"]
    let expired = RetentionMath.expired(
      dates, retention: Retention(count: 3, unit: .months), now: date(2026, 12, 21), calendar: calendar)
    #expect(expired == ["2026-01-02", "2026-09-20"])
  }

  @Test func `always keeps the newest backup`() {
    let expired = RetentionMath.expired(
      ["2025-01-01", "2024-06-01"], retention: Retention(count: 1, unit: .days), now: date(2026, 12, 21),
      calendar: calendar)
    #expect(expired == ["2024-06-01"])
  }
}

struct LegacyPreferencesTests {
  @Test func `copies the old preferences once`() {
    let legacyScratch = ScratchDefaults(), currentScratch = ScratchDefaults()
    defer { legacyScratch.remove(); currentScratch.remove() }
    let legacy = legacyScratch.defaults, current = currentScratch.defaults
    legacy.set(true, forKey: "onboardingCompleted")
    legacy.set(true, forKey: "notificationsEnabled")

    Preferences.importLegacy(from: legacy, into: current)
    #expect(Preferences(defaults: current).setupCompleted)
    #expect(Preferences(defaults: current).notificationsEnabled)

    current.set(false, forKey: "notificationsEnabled")
    legacy.set(true, forKey: "notifyOnSuccess")
    Preferences.importLegacy(from: legacy, into: current)
    #expect(!Preferences(defaults: current).notificationsEnabled)
  }

  @Test func `keeps what Vaulby already saved`() {
    let legacyScratch = ScratchDefaults(), currentScratch = ScratchDefaults()
    defer { legacyScratch.remove(); currentScratch.remove() }
    let legacy = legacyScratch.defaults, current = currentScratch.defaults
    legacy.set(true, forKey: "onboardingCompleted")
    current.set(false, forKey: "onboardingCompleted")

    Preferences.importLegacy(from: legacy, into: current)
    #expect(!Preferences(defaults: current).setupCompleted)
  }
}
