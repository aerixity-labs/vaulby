import AppKit
import SwiftUI
import Testing

@testable import Vaulby

/// Renders the main screens to PNGs for review when SNAPSHOT_DIR is set
/// (TEST_RUNNER_SNAPSHOT_DIR through xcodebuild). It asserts nothing about pixels.
struct SnapshotTests {
  nonisolated static let directory = ProcessInfo.processInfo.environment["SNAPSHOT_DIR"]

  @Test(.enabled(if: directory != nil))
  func `render screens`() async throws {
    Typeface.register()
    let now = Date()
    let today = folderName(now)
    let earlier = folderName(now.addingTimeInterval(-14 * 86_400))
    let earliest = folderName(now.addingTimeInterval(-28 * 86_400))

    let healthy = try Self.status(programValid: true, lastBackup: today)
    let legacy = try Self.status(programValid: false, lastBackup: today)
    let fresh = try Self.status(configured: false, programValid: true, lastBackup: nil)
    let history = [
      Self.record(today, vaults: [("Private", 182_000), ("Work", 96_400), ("Shared", 12_200)]),
      Self.record(earlier, vaults: [("Private", 181_200), ("Work", 95_100), ("Shared", 12_200)]),
      Self.record(earliest, vaults: [("Private", 176_900), ("Work", 91_000)]),
    ]

    var running = BackupRun()
    running.phase = "Fetching items…"
    running.vaults = [
      VaultProgress(name: "Private", done: 182, total: 182, saved: true),
      VaultProgress(name: "Work", done: 41, total: 96),
      VaultProgress(name: "Shared", done: 0, total: 12),
    ]
    var finished = running
    finished.vaults = running.vaults.map { var v = $0; v.done = v.total; v.saved = true; v.dir = "/tmp/Backups/2026-12-21/\(v.name.lowercased())"; return v }
    finished.durationMs = 8_400

    for dark in [false, true] {
      try await render("popover", dark: dark, width: 340) { model in
        model.preview(status: healthy, history: history)
        return PopoverView()
      }
      try await render("popover-running", dark: dark, width: 340) { model in
        model.preview(status: healthy, history: history, activity: .running(running))
        return PopoverView()
      }
      try await render("popover-success", dark: dark, width: 340) { model in
        model.preview(status: healthy, history: history, activity: .succeeded(finished))
        return PopoverView()
      }
      try await render("popover-repair", dark: dark, width: 340) { model in
        model.preview(status: legacy, history: history)
        return PopoverView()
      }
      try await render("popover-setup", dark: dark, width: 340) { model in
        model.preview(status: fresh)
        return PopoverView()
      }
      for page in Page.allCases {
        try await render("window-\(page.rawValue)", dark: dark, width: 780, height: 580, titled: true) { model in
          model.preview(status: healthy, history: history)
          return MainView()
        } configure: { windows in
          windows.page = page
        }
      }
      // Tall enough to show every card on the page, including Cleanup.
      try await render("window-schedule-full", dark: dark, width: 780, height: 1240, titled: true) { model in
        model.preview(status: healthy, history: history)
        return MainView()
      } configure: { windows in
        windows.page = .schedule
      }
      try await render("window-backups-empty", dark: dark, width: 780, height: 580, titled: true) { model in
        model.preview(status: healthy)
        return MainView()
      }
      try await render("setup-done", dark: dark, width: 780, height: 580, titled: true) { model in
        model.preview(status: healthy, history: history)
        return MainView()
      } configure: { windows in
        let state = SetupState()
        state.applyState = .finished(
          ConfigureResult(
            configPath: "", agentPath: "", backupPath: "", schedule: "Every 2 weeks on Sunday at 03:00",
            intervalDays: 14, program: ""))
        windows.preview(setup: state)
      }
      for step in SetupStep.allCases {
        try await render("setup-\(step)", dark: dark, width: 780, height: 580, titled: true) { model in
          model.preview(status: fresh)
          return MainView()
        } configure: { windows in
          let state = SetupState()
          state.seed(from: fresh, notificationsEnabled: false)
          state.step = step
          state.keepSavedToken = false
          state.token = "ops_example"
          state.verification = .verified([
            Vault(id: "1", name: "Private"), Vault(id: "2", name: "Work"), Vault(id: "3", name: "Shared"),
          ])
          state.schedule = Schedule(frequency: .weekly, interval: 2, weekday: 0, day: 1, hour: 3, minute: 0)
          windows.preview(setup: state)
        }
      }
    }
  }

  // MARK: Rendering

  private func render<V: View>(
    _ name: String, dark: Bool, width: CGFloat, height: CGFloat? = nil, titled: Bool = false,
    _ make: (AppModel) -> V, configure: (WindowCoordinator) -> Void = { _ in }
  ) async throws {
    let directory = try #require(Self.directory)
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let model = AppModel(engine: nil, preferences: Preferences(defaults: scratch.defaults))
    let windows = WindowCoordinator(model: model)
    configure(windows)
    let view = make(model)
      .environment(model)
      .environment(model.preferences)
      .environment(windows)
      .background(Palette.bg)

    let host = NSHostingView(rootView: view.frame(width: width, height: height))
    let appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
    host.appearance = appearance
    let fitting = host.fittingSize
    let size = CGSize(width: width, height: height ?? fitting.height)
    // Window pages render under a transparent title bar, as in the app, so the top safe area matches.
    let window = NSWindow(
      contentRect: CGRect(origin: CGPoint(x: -10_000, y: -10_000), size: size),
      styleMask: titled ? [.titled, .fullSizeContentView] : [.borderless],
      backing: .buffered, defer: false)
    if titled {
      window.titlebarAppearsTransparent = true
      window.titleVisibility = .hidden
    }
    window.appearance = appearance
    window.contentView = host
    if titled {
      // The frame, title bar included, is the rendered size; the title bar then overlaps the host's top.
      window.setFrame(CGRect(origin: CGPoint(x: -10_000, y: -10_000), size: size), display: false)
    }
    host.frame = CGRect(origin: .zero, size: size)
    window.orderFrontRegardless()
    try await Task.sleep(for: .milliseconds(700))
    host.layoutSubtreeIfNeeded()

    let rep = try #require(host.bitmapImageRepForCachingDisplay(in: host.bounds))
    host.cacheDisplay(in: host.bounds, to: rep)
    let data = try #require(rep.representation(using: .png, properties: [:]))
    let url = URL(fileURLWithPath: directory).appendingPathComponent("\(name)-\(dark ? "dark" : "light").png")
    try data.write(to: url)
    window.orderOut(nil)
  }

  // MARK: Fixtures

  private static func status(configured: Bool = true, programValid: Bool, lastBackup: String?) throws -> EngineStatus {
    let program =
      programValid
      ? "/Applications/Vaulby.app/Contents/Helpers/vaulby" : "/Users/me/.nvm/versions/node/v24/bin/node"
    let last = lastBackup.map { "\"\($0)\"" } ?? "null"
    let json = """
      {"type":"result","data":{"version":"1.2.0","configured":\(configured),
      "configPath":"/Users/me/.config/vaulby/config.env",
      "op":{"installed":true,"version":"2.39.0"},"homebrew":true,
      "agent":{"label":"com.user.vaulby","path":"/Users/me/Library/LaunchAgents/com.user.vaulby.plist",
      "installed":\(configured),"loaded":\(configured),"program":"\(program)","programValid":\(programValid)},
      "schedule":\(configured ? #"{"frequency":"weekly","interval":2,"weekday":0,"day":0,"hour":3,"minute":0}"# : "null"),
      "scheduleText":\(configured ? #""Every 2 weeks on Sunday at 03:00""# : "null"),"intervalDays":14,
      "backupRoot":"\(NSHomeDirectory())/Library/Mobile Documents/com~apple~CloudDocs/Backups/1Password",
      "defaultBackupRoot":"\(NSHomeDirectory())/Library/Mobile Documents/com~apple~CloudDocs/Backups/1Password",
      "lastBackup":\(last),"lastRun":null,"logPath":"/Users/me/Library/Logs/vaulby.log",
      "retention":\(configured ? #"{"count":3,"unit":"weeks"}"# : "null")}}
      """.replacingOccurrences(of: "\n", with: "")
    return try EngineJSON.result(EngineStatus.self, from: Data(json.utf8))
  }

  private static func record(_ date: String, vaults: [(String, Int64)]) -> BackupRecord {
    let root = "/Backups/\(date)"
    return BackupRecord(
      date: date, path: root, bytes: vaults.reduce(0) { $0 + $1.1 },
      vaults: vaults.map {
        VaultFolder(name: $0.0, path: "\(root)/\($0.0.lowercased())", bytes: $0.1, modified: .now)
      })
  }
}
