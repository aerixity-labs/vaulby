import AppKit
import SwiftUI

/// Pills, as on the site: `cta` for the one main action (ink), `secondary` a white panel
/// with a hairline, `ghost` no fill until hovered.
struct PillButtonStyle: ButtonStyle {
  enum Kind { case cta, secondary, ghost }
  enum Size { case regular, small, large }

  var kind: Kind = .secondary
  var size: Size = .regular
  var fullWidth = false

  func makeBody(configuration: Configuration) -> some View {
    PillButton(configuration: configuration, kind: kind, size: size, fullWidth: fullWidth)
  }
}

private struct PillButton: View {
  let configuration: ButtonStyle.Configuration
  let kind: PillButtonStyle.Kind
  let size: PillButtonStyle.Size
  let fullWidth: Bool

  @Environment(\.isEnabled) private var isEnabled
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var isHovered = false

  private var height: CGFloat {
    switch size {
    case .small: 24
    case .regular: 30
    case .large: 36
    }
  }

  private var horizontalPadding: CGFloat {
    switch size {
    case .small: 10
    case .regular: 14
    case .large: 18
    }
  }

  var body: some View {
    configuration.label
      .font(Typeface.sans(size == .small ? 11.5 : 12.5, .medium))
      .lineLimit(1)
      .foregroundStyle(foreground)
      .padding(.horizontal, horizontalPadding)
      .frame(height: height)
      .frame(maxWidth: fullWidth ? .infinity : nil)
      // Clipped so the fill can't show past the stroke at the rounded ends.
      .background { background.clipShape(.capsule) }
      .contentShape(.capsule)
      .pointingHandCursor()
      .scaleEffect(configuration.isPressed && !reduceMotion ? 0.97 : 1)
      .opacity(isEnabled ? 1 : 0.45)
      .animation(Motion.press, value: configuration.isPressed)
      .motion(Motion.easeOut(0.15), value: isHovered)
      .onHover { isHovered = $0 && isEnabled }
  }

  private var foreground: Color {
    switch kind {
    case .cta: Palette.onCTA
    case .secondary, .ghost: Palette.fg
    }
  }

  @ViewBuilder private var background: some View {
    switch kind {
    case .cta:
      Capsule()
        .fill(LinearGradient(colors: [Palette.ctaFrom, Palette.ctaTo], startPoint: .top, endPoint: .bottom))
        .overlay { Capsule().fill(Color.white.opacity(isHovered ? 0.08 : 0)) }
        .overlay { Capsule().strokeBorder(Palette.border, lineWidth: 1) }
    case .secondary:
      Capsule()
        .fill(Palette.panel)
        .overlay { Capsule().fill(isHovered ? Palette.hover : .clear) }
        .overlay { Capsule().strokeBorder(isHovered ? Palette.hairlineStrong : Palette.hairline, lineWidth: 1) }
    case .ghost:
      Capsule().fill(isHovered || configuration.isPressed ? Palette.hover : .clear)
    }
  }
}

extension ButtonStyle where Self == PillButtonStyle {
  static func pill(_ kind: PillButtonStyle.Kind, size: PillButtonStyle.Size = .regular, fullWidth: Bool = false)
    -> PillButtonStyle
  {
    PillButtonStyle(kind: kind, size: size, fullWidth: fullWidth)
  }
}

/// A secondary action as text with a trailing arrow. On hover a hairline draws
/// under the label from the left and the arrow nudges, as on the site.
struct ActionLink: View {
  let title: String
  var systemImage = "arrow.right"
  let action: () -> Void

  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var isHovered = false

  var body: some View {
    Button(action: action) {
      HStack(spacing: 4) {
        Text(title)
          .overlay(alignment: .bottomLeading) {
            Rectangle()
              .fill(Palette.fg)
              .frame(height: 1)
              .scaleEffect(x: isHovered ? 1 : 0, anchor: .leading)
              .offset(y: 2)
          }
        Image(systemName: systemImage)
          .font(.system(size: 9.5, weight: .semibold))
          .offset(x: isHovered && !reduceMotion ? 2 : 0)
      }
      .font(Typeface.sans(12, .medium))
      .foregroundStyle(Palette.fg)
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .pointingHandCursor()
    .onHover { isHovered = $0 }
    .animation(reduceMotion ? nil : Motion.easeOut(0.2), value: isHovered)
  }
}

/// A small square icon button for toolbars and rows.
struct IconButton: View {
  let systemImage: String
  let label: String
  let action: () -> Void

  @State private var isHovered = false

  var body: some View {
    Button(action: action) {
      Image(systemName: systemImage)
        .font(.system(size: 11.5, weight: .medium))
        .foregroundStyle(isHovered ? Palette.fg : Palette.fgLighter)
        .frame(width: 24, height: 24)
        .background(isHovered ? Palette.hover : .clear, in: .rect(cornerRadius: Radius.small, style: .continuous))
        .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .pointingHandCursor()
    .onHover { isHovered = $0 }
    .motion(Motion.easeOut(0.15), value: isHovered)
    .help(label)
    .accessibilityLabel(label)
  }
}

extension View {
  /// The pointing-hand cursor over a clickable view while it's enabled.
  func pointingHandCursor() -> some View { modifier(PointingHandCursor()) }
}

private struct PointingHandCursor: ViewModifier {
  @Environment(\.isEnabled) private var isEnabled

  func body(content: Content) -> some View {
    if #available(macOS 15, *) {
      content.pointerStyle(isEnabled ? .link : nil)
    } else {
      // pointerStyle(_:) is macOS 15+. Setting the cursor on every hover update outlasts
      // AppKit resetting it to the arrow as the mouse moves.
      content.onContinuousHover { phase in
        switch phase {
        case .active: if isEnabled { NSCursor.pointingHand.set() }
        case .ended: NSCursor.arrow.set()
        }
      }
    }
  }
}
