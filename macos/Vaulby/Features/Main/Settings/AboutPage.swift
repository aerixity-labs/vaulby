import AppKit
import SwiftUI

struct AboutPage: View {
  @Environment(AppModel.self) private var model
  @State private var copied = false

  private let command = "brew install aerixity-labs/tap/vaulby"

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      SettingsGroup(title: "Command line", systemImage: "terminal") {
        Text("The same engine is available as a CLI. It shares settings with the app.")
          .textRole(.bodySmall)
        HStack(spacing: 8) {
          Text(command)
            .font(Typeface.mono(11.5))
            .foregroundStyle(Palette.fg)
            .textSelection(.enabled)
            .padding(.horizontal, 10)
            .frame(maxWidth: .infinity, minHeight: 30, alignment: .leading)
            .background(Palette.tray, in: .rect(cornerRadius: Radius.medium, style: .continuous))
          Button(copied ? "Copied" : "Copy") {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(command, forType: .string)
            copied = true
            Task {
              try? await Task.sleep(for: .seconds(1.5))
              copied = false
            }
          }
          .buttonStyle(.pill(.secondary, size: .small))
        }
      }

      SettingsGroup(title: "Diagnostics", systemImage: "stethoscope", padding: 0) {
        if let status = model.status {
          VStack(spacing: 0) {
            InfoRow(label: "App", value: appVersion).listRow()
            Hairline()
            InfoRow(label: "Engine", value: status.version).listRow()
            Hairline()
            InfoRow(
              label: "Schedule runs",
              value: status.agent.program.map(Format.path) ?? "None, automatic backups are off"
            ).listRow()
            Hairline()
            InfoRow(label: "Log", value: Format.path(status.logPath)) {
              IconButton(systemImage: "doc.text.magnifyingglass", label: "Open log") { Workspace.openLog(status.logPath) }
            }
            .listRow()
            Hairline()
            InfoRow(label: "Settings file", value: Format.path(status.configPath)) {
              IconButton(systemImage: "folder", label: "Open in Finder") {
                Workspace.reveal(status.configPath)
              }
            }
            .listRow()
          }
        }
      }

      Text("Inter and Source Serif 4 are used under the SIL Open Font License.")
        .textRole(.meta)
    }
  }

  private var appVersion: String {
    Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "dev"
  }
}

extension View {
  /// A full-width row in a card with no padding, as on the Backups page.
  fileprivate func listRow() -> some View {
    padding(.horizontal, 14).frame(minHeight: 42)
  }
}
