import SwiftUI

/// Radii. Nested corners follow inner = outer − padding.
enum Radius {
  static let small: CGFloat = 6
  static let medium: CGFloat = 8
  static let large: CGFloat = 10
  static let tray: CGFloat = 14
}

/// affectUI's card: a tinted tray that holds a header row (icon, title,
/// action), a white panel with a hairline edge, and an optional quiet footer.
struct Card<Content: View, Action: View, Footer: View>: View {
  let title: String
  let systemImage: String
  var padding: CGFloat = 14
  @ViewBuilder var content: Content
  @ViewBuilder var action: Action
  @ViewBuilder var footer: Footer

  var body: some View {
    VStack(spacing: 0) {
      HStack(spacing: 8) {
        IconTile(systemImage: systemImage, size: 22)
        Text(title)
          .font(Typeface.sans(13, .medium))
          .tracking(-0.1)
          .foregroundStyle(Palette.fg)
          .accessibilityAddTraits(.isHeader)
        Spacer(minLength: 8)
        action
      }
      .frame(minHeight: 28)
      .padding(.horizontal, 6)
      .padding(.top, 2)
      .padding(.bottom, 6)
      content
        .padding(padding)
        .frame(maxWidth: .infinity, alignment: .leading)
        .panelSurface()
      if Footer.self != EmptyView.self {
        HStack(spacing: 8) { footer }
          .font(Typeface.sans(12))
          .foregroundStyle(Palette.fgLighter)
          .frame(maxWidth: .infinity, minHeight: 30, alignment: .leading)
          .padding(.leading, 10)
          .padding(.trailing, 2)
          .padding(.top, 4)
      }
    }
    .padding(4)
    .background(Palette.tray, in: .rect(cornerRadius: Radius.tray, style: .continuous))
  }
}

extension Card where Action == EmptyView, Footer == EmptyView {
  init(title: String, systemImage: String, padding: CGFloat = 14, @ViewBuilder content: () -> Content) {
    self.init(
      title: title, systemImage: systemImage, padding: padding, content: content, action: { EmptyView() },
      footer: { EmptyView() })
  }
}

extension Card where Footer == EmptyView {
  init(
    title: String, systemImage: String, padding: CGFloat = 14, @ViewBuilder content: () -> Content,
    @ViewBuilder action: () -> Action
  ) {
    self.init(
      title: title, systemImage: systemImage, padding: padding, content: content, action: action,
      footer: { EmptyView() })
  }
}

extension Card where Action == EmptyView {
  init(
    title: String, systemImage: String, padding: CGFloat = 14, @ViewBuilder content: () -> Content,
    @ViewBuilder footer: () -> Footer
  ) {
    self.init(
      title: title, systemImage: systemImage, padding: padding, content: content, action: { EmptyView() },
      footer: footer)
  }
}

private struct PanelSurface: ViewModifier {
  var radius: CGFloat

  func body(content: Content) -> some View {
    content
      .background(Palette.panel, in: .rect(cornerRadius: radius, style: .continuous))
      .overlay {
        RoundedRectangle(cornerRadius: radius, style: .continuous).strokeBorder(Palette.hairline, lineWidth: 1)
      }
      .shadow(color: .black.opacity(0.04), radius: 1, y: 1)
  }
}

extension View {
  /// The white panel with a hairline edge, without a tray.
  func panelSurface(radius: CGFloat = Radius.large) -> some View {
    modifier(PanelSurface(radius: radius))
  }
}

/// A 1pt divider.
struct Hairline: View {
  var body: some View {
    Rectangle().fill(Palette.hairline).frame(height: 1).accessibilityHidden(true)
  }
}

/// The divider between a sidebar and its page. It runs up under the transparent title
/// bar, where the sidebar's background already reaches.
struct VerticalHairline: View {
  var body: some View {
    Rectangle().fill(Palette.hairline).frame(width: 1).ignoresSafeArea().accessibilityHidden(true)
  }
}
