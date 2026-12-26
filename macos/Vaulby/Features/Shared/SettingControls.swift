import SwiftUI

/// A setting's title over its description.
private struct SettingLabel: View {
  let title: String
  let detail: String

  var body: some View {
    VStack(alignment: .leading, spacing: 2) {
      Text(title).textRole(.label)
      Text(detail).textRole(.meta).fixedSize(horizontal: false, vertical: true)
    }
  }
}

/// A setting that is a switch, on the right of its title and description.
struct SettingToggle: View {
  let title: String
  let detail: String
  @Binding var isOn: Bool

  var body: some View {
    Toggle(isOn: $isOn) {
      SettingLabel(title: title, detail: detail)
    }
    .toggleStyle(.pill)
  }
}

/// A setting with a control, such as a button, on the right of its title and description.
struct SettingRow<Control: View>: View {
  let title: String
  let detail: String
  @ViewBuilder var control: Control

  var body: some View {
    HStack(spacing: 16) {
      SettingLabel(title: title, detail: detail)
      Spacer(minLength: 0)
      control
    }
  }
}

/// A titled group of settings: a card with an icon and a title.
struct SettingsGroup<Content: View>: View {
  let title: String
  let systemImage: String
  var padding: CGFloat = 14
  @ViewBuilder var content: Content

  var body: some View {
    Card(title: title, systemImage: systemImage, padding: padding) {
      VStack(alignment: .leading, spacing: 12) { content }
    }
    .padding(.bottom, 16)
  }
}
