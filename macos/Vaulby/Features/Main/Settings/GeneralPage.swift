import SwiftUI

struct GeneralPage: View {
  @Environment(Preferences.self) private var preferences
  @Environment(WindowCoordinator.self) private var windows

  @State private var openAtLogin = LoginItem.isEnabled
  @State private var loginError: String?
  @State private var notificationsDenied = false

  var body: some View {
    @Bindable var preferences = preferences
    VStack(alignment: .leading, spacing: 0) {
      SettingsGroup(title: "Startup", systemImage: "power") {
        OpenAtLoginToggle(isOn: loginBinding)
        if LoginItem.needsApproval {
          Banner(tone: .warning, title: "Waiting for approval in System Settings") {
            ActionLink(title: "Open Login Items", systemImage: "arrow.up.right") { LoginItem.openSystemSettings() }
          }
        }
        if let loginError {
          Banner(tone: .destructive, title: "Couldn't change the login item", message: loginError)
        }
      }

      SettingsGroup(title: "Notifications", systemImage: "bell") {
        NotifyOnFailureToggle(isOn: $preferences.notificationsEnabled, denied: $notificationsDenied)
        if preferences.notificationsEnabled {
          Hairline()
          SettingToggle(
            title: "Also notify when a backup succeeds", detail: "Shows how many vaults and items were saved.",
            isOn: $preferences.notifyOnSuccess)
        }
        if notificationsDenied {
          NotificationsDeniedBanner()
        }
      }

      SettingsGroup(title: "Setup", systemImage: "list.bullet") {
        SettingRow(
          title: "Setup assistant",
          detail: "Walks through every step again. Nothing changes until you save on the last step."
        ) {
          Button("Run setup again") { windows.showSetup() }
            .buttonStyle(.pill(.secondary, size: .small))
        }
      }
    }
    .motion(Motion.easeOut(0.2), value: preferences.notificationsEnabled)
  }

  private var loginBinding: Binding<Bool> {
    Binding {
      openAtLogin
    } set: { enabled in
      do {
        try LoginItem.set(enabled)
        loginError = nil
      } catch {
        loginError = error.localizedDescription
      }
      openAtLogin = LoginItem.isEnabled
    }
  }
}
