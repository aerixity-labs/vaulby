import AppKit
import SwiftUI

/// The switch for failure notifications. Turning it on asks macOS for permission; `denied`
/// reports a refusal, so the caller can place `NotificationsDeniedBanner` where it fits.
struct NotifyOnFailureToggle: View {
  @Binding var isOn: Bool
  @Binding var denied: Bool

  var body: some View {
    SettingToggle(
      title: "Notify me when a scheduled backup fails", detail: "macOS asks for permission the first time.",
      isOn: binding)
  }

  private var binding: Binding<Bool> {
    Binding {
      isOn
    } set: { enabled in
      isOn = enabled
      guard enabled else {
        denied = false
        return
      }
      Task {
        let granted = await Notifier.requestAuthorization()
        denied = !granted
        if !granted { isOn = false }
      }
    }
  }
}

/// Shown when macOS has notifications turned off for the app.
struct NotificationsDeniedBanner: View {
  var body: some View {
    Banner(tone: .warning, title: "Notifications are off for Vaulby") {
      ActionLink(title: "Open System Settings", systemImage: "arrow.up.right") {
        NSWorkspace.shared.open(Links.notificationSettings)
      }
    }
  }
}

/// The "Open at login" switch, in setup and on the General page.
struct OpenAtLoginToggle: View {
  @Binding var isOn: Bool

  var body: some View {
    SettingToggle(
      title: "Open at login",
      detail: "Shows backup status in the menu bar after you restart. Scheduled backups run either way.",
      isOn: $isOn)
  }
}
