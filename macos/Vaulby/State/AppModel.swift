import Foundation
import OSLog

/// Everything the windows and the popover show, and every action they take.
/// All engine work runs in the engine process; this model only orchestrates.
@Observable
final class AppModel {
  let engine: EngineClient?
  let preferences: Preferences

  private(set) var status: EngineStatus?
  private(set) var history: [BackupRecord] = []
  private(set) var refreshError: EngineFailure?
  private(set) var activity: BackupActivity = .idle
  /// Flips every half second while a backup runs: the menu bar icon's blink.
  private(set) var blink = false
  private(set) var isInstallingSchedule = false
  private var opInstallStep: String?
  private var opInstallFailure: EngineFailure?

  private var backupTask: Task<Void, Never>?
  private var dismissTask: Task<Void, Never>?
  private var watcher: DirectoryWatcher?
  private var refreshTask: Task<Void, Never>?
  private let post: (LastRun) -> Void
  private static let log = Logger.app("model")

  init(
    engine: EngineClient? = .bundled(), preferences: Preferences = Preferences(),
    post: @escaping (LastRun) -> Void = { run in Task { await Notifier.post(run: run) } }
  ) {
    self.engine = engine
    self.preferences = preferences
    self.post = post
  }

  // MARK: Lifecycle

  /// First refresh, file watching, setup and silent repairs.
  func start() async {
    // Runs that finished before the app first started aren't news.
    if preferences.lastNotifiedRun == nil { preferences.lastNotifiedRun = .now }
    watcher = DirectoryWatcher { [weak self] in self?.requestRefresh() }
    await refresh()

    if let status {
      if status.configured, !preferences.setupCompleted {
        // Configured with the CLI before the app existed: nothing to set up.
        preferences.setupCompleted = true
      }
      await repairMovedAppIfNeeded(status)
    }
  }

  /// Whether setup still has to run. Read after `start()`, which marks an
  /// install configured with the CLI as set up.
  var needsSetup: Bool { !preferences.setupCompleted }

  /// Coalesces refreshes requested in quick succession.
  func requestRefresh() {
    refreshTask?.cancel()
    refreshTask = Task { await refresh() }
  }

  func refresh() async {
    guard let engine else {
      refreshError = .missingEngine
      return
    }
    do {
      async let status = engine.result(EngineStatus.self, ["status"])
      async let history = engine.result([BackupRecord].self, ["history"])
      let newStatus = try await status
      self.status = newStatus
      self.history = (try? await history) ?? []
      refreshError = nil
      notifyIfNeeded(newStatus.lastRun)
      watchConfigDirectory(newStatus)
    } catch is CancellationError {
      return
    } catch {
      refreshError = EngineFailure(error)
    }
  }

  private func watchConfigDirectory(_ status: EngineStatus) {
    guard let watcher, !watcher.isWatching else { return }
    let dir = URL(fileURLWithPath: status.configPath).deletingLastPathComponent()
    watcher.watch(dir)
  }

  // MARK: Derived state

  var health: Health {
    Health(status: status, refreshError: refreshError, isRunning: activity.isRunning)
  }

  var lastBackupDate: Date? { status?.lastBackupDate }

  var nextBackup: Date? {
    guard let status, status.agent.installed, let schedule = status.schedule else { return nil }
    return ScheduleMath.nextBackup(after: .now, schedule: schedule, lastBackup: lastBackupDate)
  }

  // MARK: Backups

  func startBackup() {
    guard let engine, !activity.isRunning else { return }
    dismissTask?.cancel()
    var run = BackupRun()
    activity = .running(run)

    backupTask = Task {
      // Sleep throws only when cancelled, which ends the loop.
      let blinking = Task {
        while (try? await Task.sleep(for: .milliseconds(500))) != nil {
          blink.toggle()
        }
      }
      defer {
        blinking.cancel()
        blink = false
      }
      do {
        var published = ContinuousClock.now
        for try await event in engine.events(["backup"]) {
          run.apply(event)
          // Progress comes per item, and each update redraws the menu bar; ten a second is plenty.
          if case .progress = event, published.duration(to: .now) < .milliseconds(100) { continue }
          activity = .running(run)
          published = .now
        }
        // Cancelling ends the stream without an error.
        try Task.checkCancellation()
        activity = .succeeded(run)
        scheduleDismiss()
      } catch is CancellationError {
        activity = .idle
      } catch let failure as EngineFailure where failure.code == .cancelled {
        activity = .idle
      } catch {
        activity = .failed(EngineFailure(error))
      }
      // A new task: this one may be cancelled, which would cancel the refresh too.
      requestRefresh()
    }
  }

  func cancelBackup() {
    backupTask?.cancel()
  }

  func dismissActivity() {
    dismissTask?.cancel()
    if !activity.isRunning { activity = .idle }
  }

  private func scheduleDismiss() {
    dismissTask = Task {
      try? await Task.sleep(for: .seconds(6))
      guard !Task.isCancelled, case .succeeded = activity else { return }
      activity = .idle
    }
  }

  // MARK: Configuration

  private func requireEngine() throws(EngineFailure) -> EngineClient {
    guard let engine else { throw .missingEngine }
    return engine
  }

  func verify(token: String) async throws -> [Vault] {
    try await requireEngine().result(VaultList.self, ["verify-token"], input: Data(token.utf8)).vaults
  }

  /// The token saved in config.env, for the Account page. Never logged.
  func savedToken() async throws -> String {
    #if DEBUG
      if let previewToken { return previewToken }
    #endif
    return try await requireEngine().result(SavedToken.self, ["show-token"]).token
  }

  func verifySavedToken() async throws -> [Vault] {
    try await requireEngine().result(VaultList.self, ["verify-token", "--saved"]).vaults
  }

  /// Saves settings and (re)installs the schedule. A nil token keeps the saved
  /// one; a nil retention keeps every backup.
  @discardableResult
  func configure(
    token: String?, backupPath: String, schedule: Schedule, retention: Retention?
  ) async throws -> ConfigureResult {
    let engine = try requireEngine()
    let input = ConfigureInput(token: token, backupPath: backupPath, schedule: schedule, retention: retention)
    let data = try JSONEncoder().encode(input)
    let result = try await engine.result(ConfigureResult.self, ["configure"], input: data)
    await refresh()
    return result
  }

  /// Points the schedule at this app's engine, keeping every setting.
  func installSchedule() async throws {
    guard let status else { return }
    isInstallingSchedule = true
    defer { isInstallingSchedule = false }
    try await reapply(status, token: nil)
  }

  /// Checks a new token with 1Password, then saves it, keeping every other
  /// setting. Returns the vaults it can read.
  func replaceToken(_ token: String) async throws -> [Vault] {
    guard let status else { throw EngineFailure(code: .notConfigured, message: "Finish setup first.") }
    let vaults = try await verify(token: token)
    try await reapply(status, token: token)
    return vaults
  }

  /// Saves the answers from setup, turns the schedule on and marks setup done.
  func completeSetup(_ answers: SetupState) async throws -> ConfigureResult {
    let result = try await configure(
      token: answers.keepSavedToken ? nil : answers.token.trimmedToken,
      backupPath: answers.backupPath, schedule: answers.schedule,
      // Setup doesn't ask about cleanup; running it again keeps the saved choice.
      retention: status?.retention)
    if answers.openAtLogin != LoginItem.isEnabled {
      do {
        try LoginItem.set(answers.openAtLogin)
      } catch {
        Self.log.error("Open at login failed: \(error.localizedDescription, privacy: .public)")
      }
    }
    preferences.notificationsEnabled = answers.notifyOnFailure
    preferences.setupCompleted = true
    return result
  }

  /// Saves `status`'s settings again with `token`, or the saved token when nil.
  private func reapply(_ status: EngineStatus, token: String?) async throws {
    try await configure(
      token: token, backupPath: status.backupRoot, schedule: status.schedule ?? .default, retention: status.retention)
  }

  private func repairMovedAppIfNeeded(_ status: EngineStatus) async {
    guard status.configured, let engine,
      status.agent.shouldRepoint(
        engine: engine.executableURL.path, bundle: Bundle.main.bundleURL,
        home: FileManager.default.homeDirectoryForCurrentUser.path)
    else { return }
    do {
      try await installSchedule()
    } catch {
      Self.log.error("Silent schedule repair failed: \(error.localizedDescription, privacy: .public)")
    }
  }

  /// The 1Password CLI. Setup and the Account page both show this one install,
  /// so starting it in one shows its progress in the other.
  var opState: OpState {
    if let op = status?.op, op.installed { return .installed(version: op.version) }
    if let opInstallStep { return .installing(step: opInstallStep) }
    return .missing(failure: opInstallFailure)
  }

  func installOp() {
    guard opInstallStep == nil else { return }
    opInstallStep = "Starting…"
    opInstallFailure = nil
    Task {
      do {
        for try await event in try requireEngine().events(["install-op"]) {
          switch event {
          case .task(let label): opInstallStep = label
          case .step(let message, _): opInstallStep = message
          default: break
          }
        }
      } catch {
        opInstallFailure = EngineFailure(error)
      }
      opInstallStep = nil
      await refresh()
    }
  }

  func deleteBackup(_ record: BackupRecord) async throws {
    _ = try await requireEngine().result(DeleteResult.self, ["delete", record.date, "--yes"])
    await refresh()
  }

  func removeSchedule() async throws {
    for try await _ in try requireEngine().events(["uninstall", "--yes"]) {}
    await refresh()
  }

  #if DEBUG
    private var previewToken: String?

    /// Puts the model in a given state for previews and snapshot tests.
    func preview(status: EngineStatus?, history: [BackupRecord] = [], activity: BackupActivity = .idle) {
      self.status = status
      self.history = history
      self.activity = activity
      if status?.configured == true { previewToken = "ops_eyJzaWduSW5BZGRyZXNzIjoibXkuMXBhc3N3b3JkLmNvbSJ9" }
    }
  #endif

  // MARK: Notifications

  private func notifyIfNeeded(_ run: LastRun?) {
    guard let run, run.scheduled, preferences.notificationsEnabled else { return }
    if let last = preferences.lastNotifiedRun, run.finishedAt <= last { return }
    preferences.lastNotifiedRun = run.finishedAt
    if run.failed || (run.outcome == .success && preferences.notifyOnSuccess) {
      post(run)
    }
  }
}
