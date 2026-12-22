import Foundation
import Testing

@testable import Vaulby

struct BackupTaskTests {
  @Test func `cancelling a backup doesn't report success`() async throws {
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let engine = FakeEngine.client(hanging: ["backup"], ["backup": [.vaults(["Work"])]])
    let model = AppModel(engine: engine, preferences: Preferences(defaults: scratch.defaults))

    model.startBackup()
    try await waitUntil {
      if case .running(let run) = model.activity { !run.vaults.isEmpty } else { false }
    }
    model.cancelBackup()
    try await waitUntil { !model.activity.isRunning }
    #expect(model.activity == .idle)
  }

  @Test func `the menu bar icon blinks while a backup runs, and stops after`() async throws {
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let engine = FakeEngine.client(hanging: ["backup"])
    let model = AppModel(engine: engine, preferences: Preferences(defaults: scratch.defaults))

    model.startBackup()
    try await waitUntil { model.blink }
    model.cancelBackup()
    try await waitUntil { !model.activity.isRunning }
    try await Task.sleep(for: .milliseconds(600))
    #expect(!model.blink)
  }

  @Test func `throttled progress still ends with every item counted`() async throws {
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let progress = (1...500).map { EngineEvent.progress(vault: "Work", done: $0, total: 500) }
    let engine = FakeEngine.client(["backup": [.vaults(["Work"])] + progress])
    let model = AppModel(engine: engine, preferences: Preferences(defaults: scratch.defaults))

    model.startBackup()
    try await waitUntil { !model.activity.isRunning }
    guard case .succeeded(let run) = model.activity else {
      Issue.record("expected success, got \(model.activity)")
      return
    }
    #expect(run.vaults.first?.done == 500)
  }

  @Test func `events arrive while the engine is still running`() async throws {
    let script = FileManager.default.temporaryDirectory.appending(path: "vaulby-\(UUID().uuidString)")
    defer { try? FileManager.default.removeItem(at: script) }
    let body = "#!/bin/sh\nsleep 0.5\necho '{\"type\":\"vaults\",\"vaults\":[\"Work\"]}'\nsleep 3\n"
    try Data(body.utf8).write(to: script)
    try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: script.path)

    let started = ContinuousClock.now
    for try await event in EngineClient(executableURL: script).events(["backup"]) {
      #expect(event == .vaults(["Work"]))
      #expect(started.duration(to: .now) < .seconds(2))
      break
    }
  }

  @Test func `a cancelled command throws CancellationError, not a missing result`() async {
    let engine = FakeEngine.client(hanging: ["status"])
    let task = Task { try await engine.result(EngineStatus.self, ["status"]) }
    task.cancel()
    await #expect(throws: CancellationError.self) { try await task.value }
  }
}

struct NotificationTests {
  private func start(lastRunFinishedAt finishedAt: Date) async -> [LastRun] {
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let preferences = Preferences(defaults: scratch.defaults)
    preferences.notificationsEnabled = true
    var posted: [LastRun] = []
    let model = AppModel(
      engine: FakeEngine.client(lastRunFinishedAt: finishedAt), preferences: preferences, post: { posted.append($0) })
    await model.start()
    #expect(model.status != nil)
    return posted
  }

  @Test func `the first launch doesn't notify about an earlier run`() async {
    #expect(await start(lastRunFinishedAt: .now.addingTimeInterval(-3600)).isEmpty)
  }

  @Test func `notifies about a run that finished after the first launch`() async {
    #expect(await start(lastRunFinishedAt: .now.addingTimeInterval(60)).count == 1)
  }
}

struct DirectoryWatcherTests {
  @Test func `lets go of a folder that moved, so it can be watched again`() async throws {
    let files = FileManager.default
    let dir = files.temporaryDirectory.appending(path: "VaulbyTests-\(UUID().uuidString)")
    let moved = dir.appendingPathExtension("moved")
    try files.createDirectory(at: dir, withIntermediateDirectories: true)
    defer {
      try? files.removeItem(at: dir)
      try? files.removeItem(at: moved)
    }
    var changes = 0
    let watcher = DirectoryWatcher { changes += 1 }
    watcher.watch(dir)
    #expect(watcher.isWatching)

    try files.moveItem(at: dir, to: moved)
    try await waitUntil { changes > 0 }
    #expect(!watcher.isWatching)

    try files.createDirectory(at: dir, withIntermediateDirectories: true)
    watcher.watch(dir)
    #expect(watcher.isWatching)
  }
}

struct OpStateTests {
  @Test func `follows the status, and keeps a failed install's error`() async throws {
    let scratch = ScratchDefaults()
    defer { scratch.remove() }
    let model = AppModel(engine: nil, preferences: Preferences(defaults: scratch.defaults))
    model.preview(status: TestStatus.make())
    #expect(model.opState == .installed(version: "2.39.0"))
    model.preview(status: TestStatus.make { $0.op = OpStatus(installed: false, version: nil) })
    #expect(model.opState == .missing(failure: nil))

    model.installOp()
    #expect(model.opState == .installing(step: "Starting…"))
    try await waitUntil { model.opState == .missing(failure: .missingEngine) }
  }
}
