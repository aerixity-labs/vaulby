import Foundation

/// App-only preferences. Engine settings live in the engine's config.env,
/// shared with the CLI; nothing here is needed for backups to run.
@Observable
final class Preferences {
  private let defaults: UserDefaults

  var setupCompleted: Bool {
    didSet { defaults.set(setupCompleted, forKey: Keys.setupCompleted) }
  }

  var notificationsEnabled: Bool {
    didSet { defaults.set(notificationsEnabled, forKey: Keys.notifications) }
  }

  var notifyOnSuccess: Bool {
    didSet { defaults.set(notifyOnSuccess, forKey: Keys.notifySuccess) }
  }

  /// The finish time of the last run a notification was posted for.
  var lastNotifiedRun: Date? {
    didSet { defaults.set(lastNotifiedRun, forKey: Keys.lastNotified) }
  }

  private enum Keys {
    static let setupCompleted = "onboardingCompleted"
    static let notifications = "notificationsEnabled"
    static let notifySuccess = "notifyOnSuccess"
    static let lastNotified = "lastNotifiedRun"
  }

  /// The defaults domain the app used before it was renamed to Vaulby.
  static let legacyDomain = "com.aerixity.GetReflect"

  /// Copies the preferences saved under the old bundle id, once, so an update
  /// from GetReflect doesn't run setup again or lose notification choices.
  static func importLegacy(from legacy: UserDefaults?, into defaults: UserDefaults = .standard) {
    let marker = "importedLegacyPreferences"
    guard !defaults.bool(forKey: marker) else { return }
    defer { defaults.set(true, forKey: marker) }
    guard let legacy else { return }
    for key in [Keys.setupCompleted, Keys.notifications, Keys.notifySuccess, Keys.lastNotified]
    where defaults.object(forKey: key) == nil {
      if let value = legacy.object(forKey: key) { defaults.set(value, forKey: key) }
    }
  }

  init(defaults: UserDefaults = .standard) {
    self.defaults = defaults
    setupCompleted = defaults.bool(forKey: Keys.setupCompleted)
    notificationsEnabled = defaults.bool(forKey: Keys.notifications)
    notifyOnSuccess = defaults.object(forKey: Keys.notifySuccess) as? Bool ?? true
    lastNotifiedRun = defaults.object(forKey: Keys.lastNotified) as? Date
  }
}
