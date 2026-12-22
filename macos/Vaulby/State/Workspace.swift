import AppKit

/// Finder and Console actions.
enum Workspace {
  static func reveal(_ path: String) {
    NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
  }

  static func open(_ path: String) {
    NSWorkspace.shared.open(URL(fileURLWithPath: path))
  }

  static func openLog(_ path: String) {
    let url = URL(fileURLWithPath: path)
    let console = URL(fileURLWithPath: "/System/Applications/Utilities/Console.app")
    NSWorkspace.shared.open([url], withApplicationAt: console, configuration: NSWorkspace.OpenConfiguration())
  }
}

/// Web pages and System Settings panes the app links to.
enum Links {
  // URL(string:) fails only on malformed text, which a glance at these literals rules out.
  static let cliGuide = URL(string: "https://developer.1password.com/docs/cli/get-started/")!
  static let serviceAccountGuide = URL(string: "https://developer.1password.com/docs/service-accounts/get-started/")!
  static let notificationSettings = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension")!
}
