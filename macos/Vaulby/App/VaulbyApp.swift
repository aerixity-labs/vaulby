import AppKit
import OSLog
import SwiftUI
import UserNotifications

@main
struct VaulbyApp: App {
  @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate

  var body: some Scene {
    MenuBarExtra {
      PopoverView()
        .environment(delegate.model)
        .environment(delegate.model.preferences)
        .environment(delegate.windows)
    } label: {
      MenuBarLabel(health: delegate.model.health, blink: delegate.model.blink)
    }
    .menuBarExtraStyle(.window)
  }
}

final class AppDelegate: NSObject, NSApplicationDelegate {
  let model: AppModel
  let windows: WindowCoordinator

  override init() {
    if !Self.isTestHost {
      Preferences.importLegacy(from: UserDefaults(suiteName: Preferences.legacyDomain))
    }
    let model = AppModel()
    self.model = model
    windows = WindowCoordinator(model: model)
    super.init()
  }

  private static var isTestHost: Bool {
    ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil
  }

  func applicationDidFinishLaunching(_ notification: Notification) {
    Typeface.register()
    // As the tests' host the app must not touch the real install: start() can reinstall the agent.
    guard !Self.isTestHost else { return }
    UNUserNotificationCenter.current().delegate = self
    Task {
      await model.start()
      if model.needsSetup { windows.showSetup() }
    }
  }

  func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
    false
  }

  /// Opening the app again from Finder or Spotlight shows its window; a menu bar app has nothing else to show.
  func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
    if !hasVisibleWindows { windows.show(.backups) }
    return true
  }
}

extension AppDelegate: UNUserNotificationCenterDelegate {
  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter, willPresent notification: UNNotification
  ) async -> UNNotificationPresentationOptions {
    [.banner, .sound]
  }

  nonisolated func userNotificationCenter(
    _ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse
  ) async {
    await MainActor.run { windows.show(.backups) }
  }
}

nonisolated extension Logger {
  static func app(_ category: String) -> Logger {
    Logger(subsystem: "com.aerixity.Vaulby", category: category)
  }
}
