import SwiftUI

/// The brand at the top of a sidebar, below the traffic lights.
struct SidebarBrand: View {
  let subtitle: String

  var body: some View {
    BrandLockup(markSize: 28, subtitle: subtitle)
      .padding(.horizontal, 8)
      .padding(.top, 20)
      .padding(.bottom, 20)
  }
}

/// A sidebar item. The leading glyph sits in a column as wide as the brand
/// mark, so labels line up with the app name above them.
struct SidebarRow<Leading: View, Label: View>: View {
  static var leadingWidth: CGFloat { 28 }

  var isSelected: Bool
  var isEnabled = true
  let action: () -> Void
  @ViewBuilder let leading: (_ isHighlighted: Bool) -> Leading
  @ViewBuilder let label: () -> Label

  @State private var isHovered = false

  var body: some View {
    let isHighlighted = isSelected || (isHovered && isEnabled)
    Button(action: action) {
      HStack(spacing: 10) {
        leading(isHighlighted)
          .frame(width: Self.leadingWidth)
        label()
          .font(Typeface.sans(13, isSelected ? .medium : .regular))
          .foregroundStyle(isHighlighted ? Palette.fg : Palette.fgLight)
          .lineLimit(1)
        Spacer(minLength: 0)
      }
      .padding(.horizontal, 8)
      .frame(height: 32)
      .background {
        if isSelected {
          Color.clear.panelSurface(radius: Radius.medium)
        } else if isHovered && isEnabled {
          RoundedRectangle(cornerRadius: Radius.medium, style: .continuous).fill(Palette.hover)
        }
      }
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .focusEffectDisabled()
    .onHover { isHovered = $0 }
    .motion(Motion.easeOut(0.12), value: isHovered)
    .pointingHandCursor()
    .allowsHitTesting(isEnabled)
    .accessibilityAddTraits(isSelected ? .isSelected : [])
  }
}

extension View {
  /// A sidebar's width, inset and tray, shared by the main window and setup.
  func sidebarChrome() -> some View {
    padding(.horizontal, 12)
      .frame(width: 200, alignment: .leading)
      .frame(maxHeight: .infinity, alignment: .top)
      .background(Palette.tray)
  }
}
