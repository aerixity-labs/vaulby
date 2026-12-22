import AppKit
import SwiftUI

/// The default iCloud Drive folder, or one the person picks: full-width rows split by a
/// hairline in a card with no padding, as on the Backups page.
struct DestinationChooser: View {
  @Binding var path: String
  let defaultPath: String

  var body: some View {
    VStack(spacing: 0) {
      option(
        title: "iCloud Drive", detail: Format.path(defaultPath), systemImage: "icloud",
        isSelected: path == defaultPath
      ) { path = defaultPath }
      Hairline()
      option(
        title: path == defaultPath ? "Choose a folder…" : Format.locationName(path),
        detail: path == defaultPath ? "Any folder on this Mac or an external disk" : Format.path(path),
        systemImage: "folder", isSelected: path != defaultPath
      ) { choose() }
    }
  }

  private func option(
    title: String, detail: String, systemImage: String, isSelected: Bool, action: @escaping () -> Void
  ) -> some View {
    Button(action: action) {
      HStack(spacing: 12) {
        IconTile(systemImage: systemImage)
        VStack(alignment: .leading, spacing: 2) {
          Text(title).font(Typeface.sans(13, .medium)).foregroundStyle(Palette.fg)
          Text(detail)
            .font(Typeface.sans(11.5))
            .foregroundStyle(Palette.fgLighter)
            .lineLimit(1)
            .truncationMode(.middle)
        }
        Spacer(minLength: 8)
        Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
          .font(.system(size: 15))
          .foregroundStyle(isSelected ? Palette.fg : Palette.fgLighter)
          .contentTransition(.symbolEffect(.replace))
      }
      .padding(.vertical, 12)
      .padding(.horizontal, 14)
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .pointingHandCursor()
    .motion(Motion.easeOut(0.2), value: isSelected)
    .accessibilityAddTraits(isSelected ? .isSelected : [])
  }

  private func choose() {
    let panel = NSOpenPanel()
    panel.canChooseDirectories = true
    panel.canChooseFiles = false
    panel.canCreateDirectories = true
    panel.allowsMultipleSelection = false
    panel.prompt = "Choose"
    panel.message = "Choose where Vaulby saves your backups."
    if path != defaultPath { panel.directoryURL = URL(fileURLWithPath: path) }
    if panel.runModal() == .OK, let url = panel.url {
      path = url.path
    }
  }
}
