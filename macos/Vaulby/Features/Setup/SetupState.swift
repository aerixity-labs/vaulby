import Foundation

enum SetupStep: Int, CaseIterable, Comparable {
  case welcome, cli, token, destination, schedule, notifications, review

  var title: String {
    switch self {
    case .welcome: "Welcome"
    case .cli: "1Password CLI"
    case .token: "Service account"
    case .destination: "Destination"
    case .schedule: "Schedule"
    case .notifications: "Notifications"
    case .review: "Review"
    }
  }

  static func < (a: Self, b: Self) -> Bool { a.rawValue < b.rawValue }
}

/// The answers collected by setup. Nothing is written until the last step, so
/// leaving halfway changes nothing.
@Observable
final class SetupState {
  var step: SetupStep = .welcome
  var movingForward = true

  var token = "" {
    didSet { if token != oldValue { verification = .idle } }
  }
  /// Keep the token already in config.env (running setup again).
  var keepSavedToken = false
  var verification: Verification = .idle

  var backupPath = ""
  var defaultPath = ""
  var schedule = Schedule.default
  var notifyOnFailure = false
  var openAtLogin = true

  /// Saving the answers on the last step.
  enum ApplyState: Equatable {
    case idle
    case applying
    case failed(EngineFailure)
    case finished(ConfigureResult)
  }

  var applyState: ApplyState = .idle

  var finished: ConfigureResult? {
    if case .finished(let result) = applyState { return result }
    return nil
  }

  private var seeded = false

  /// Prefills from the current install, so running setup again starts from the saved settings.
  func seed(from status: EngineStatus?, notificationsEnabled: Bool, loginItemEnabled: Bool = LoginItem.isEnabled) {
    guard !seeded, let status else { return }
    seeded = true
    defaultPath = status.defaultBackupRoot
    backupPath = status.backupRoot
    if let saved = status.schedule { schedule = saved }
    keepSavedToken = status.configured
    notifyOnFailure = notificationsEnabled
    // A first setup suggests opening at login; running it again keeps the current choice.
    if status.configured { openAtLogin = loginItemEnabled }
  }

  /// Checks the typed token with `check`. The answer is dropped if the token changed meanwhile.
  func verifyToken(with check: (String) async throws -> [Vault]) async {
    let token = token.trimmedToken
    guard !token.isEmpty, verification != .verifying else { return }
    verification = .verifying
    let result: Verification
    do {
      result = .verified(try await check(token))
    } catch {
      result = .failed(error.localizedDescription)
    }
    guard self.token.trimmedToken == token else { return }
    verification = result
  }

  var canContinue: Bool {
    switch step {
    case .token: keepSavedToken || verification.vaults != nil
    case .destination: !backupPath.isEmpty
    default: true
    }
  }

  func go(to next: SetupStep) {
    movingForward = next > step
    step = next
  }

  func advance() {
    if let next = SetupStep(rawValue: step.rawValue + 1) { go(to: next) }
  }

  func back() {
    if let previous = SetupStep(rawValue: step.rawValue - 1) { go(to: previous) }
  }
}
