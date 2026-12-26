import AppKit
import SwiftUI

/// Aerixity's colour tokens (aerixity-website `tokens.css`) in sRGB. Monochrome: the accent
/// is the text colour, teal is kept for focus, and status colours carry state only.
enum Palette {
  static let bg = Color(light: 0xfbfbfc, dark: 0x08090a)

  static let hover = Color(light: 0x000000, lightAlpha: 0.04, dark: 0xffffff, darkAlpha: 0.05)

  static let border = Color(light: 0xe3e4e8, dark: 0x23252a)
  static let borderControl = Color(light: 0x868b94, dark: 0x666a71)

  /// Primary text, and the accent.
  static let fg = Color(light: 0x0b0c0e, dark: 0xf7f8f8)
  /// Body copy.
  static let fgLight = Color(light: 0x3c4149, dark: 0xd0d6e0)
  /// Secondary text and labels.
  static let fgLighter = Color(light: 0x6b6f76, dark: 0x8a8f98)

  static let primary = fg
  static let onPrimary = Color(light: 0xffffff, dark: 0x08090a)

  static let ctaFrom = Color(light: 0x23252a, dark: 0xf7f8f8)
  static let ctaTo = Color(light: 0x0b0c0e, dark: 0xe2e4e7)
  static let onCTA = Color(light: 0xffffff, dark: 0x08090a)

  static let success = Color(light: 0x137738, dark: 0x58cd78)
  static let successSubtle = Color(light: 0xdcf7e1, dark: 0x0b2612)
  static let onSuccessSubtle = Color(light: 0x0b5d2a, dark: 0x6ed889)
  static let warning = Color(light: 0x965802, dark: 0xedb345)
  static let warningSubtle = Color(light: 0xfeedc9, dark: 0x311d03)
  static let onWarningSubtle = Color(light: 0x7a4702, dark: 0xf1c45e)
  static let destructive = Color(light: 0xc22826, dark: 0xf66d67)
  static let destructiveSubtle = Color(light: 0xffe7e4, dark: 0x3a1412)
  static let onDestructiveSubtle = Color(light: 0xac1a1c, dark: 0xfe8b83)

  /// The card tray and the sidebar, after affectUI's card.
  static let tray = Color(light: 0xf1f1f3, dark: 0x111113)
  /// The panel inside a tray.
  static let panel = Color(light: 0xffffff, dark: 0x19191b)
  /// The panel's 1pt edge, and dividers inside it.
  static let hairline = Color(light: 0xe9e9ec, dark: 0x2a2a2e)
  /// Control edges and hovered panels.
  static let hairlineStrong = Color(light: 0xd9d9de, dark: 0x3a3a40)
  /// A switch that is off.
  static let toggleOff = Color(light: 0xe2e2e5, dark: 0x3a3a3f)
  /// The neutral soft tone for badges and chips.
  static let neutralSoft = Color(light: 0xf0f0f2, dark: 0x26262a)

  /// Series colours for strips and stat rules, as in affectUI's time split.
  static let series = [
    Color(light: 0x3b82f6, dark: 0x60a5fa),
    Color(light: 0xa855f7, dark: 0xc084fc),
    Color(light: 0xec4899, dark: 0xf472b6),
    Color(light: 0xd97706, dark: 0xfbbf24),
  ]
  /// The light band that sweeps over a filled series strip while it works.
  static let sheen = Color(light: 0xffffff, lightAlpha: 0.55, dark: 0xffffff, darkAlpha: 0.35)

  /// Teal, for keyboard focus and selection only.
  static let focus = Color(light: 0x0f766e, dark: 0x2dd4bf)
}

/// A status a surface can carry.
enum Tone: Sendable {
  case neutral, success, warning, destructive

  var solid: Color {
    switch self {
    case .neutral: Palette.fgLighter
    case .success: Palette.success
    case .warning: Palette.warning
    case .destructive: Palette.destructive
    }
  }

  var subtle: Color {
    switch self {
    case .neutral: Palette.neutralSoft
    case .success: Palette.successSubtle
    case .warning: Palette.warningSubtle
    case .destructive: Palette.destructiveSubtle
    }
  }

  var onSubtle: Color {
    switch self {
    case .neutral: Palette.fgLight
    case .success: Palette.onSuccessSubtle
    case .warning: Palette.onWarningSubtle
    case .destructive: Palette.onDestructiveSubtle
    }
  }
}

extension Color {
  /// A colour that follows the window's light or dark appearance.
  init(light: UInt32, lightAlpha: Double = 1, dark: UInt32, darkAlpha: Double = 1) {
    self.init(nsColor: NSColor(name: nil) { appearance in
      let isDark = appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
      return isDark ? NSColor(hex: dark, alpha: darkAlpha) : NSColor(hex: light, alpha: lightAlpha)
    })
  }
}

extension NSColor {
  convenience init(hex: UInt32, alpha: Double = 1) {
    self.init(
      srgbRed: CGFloat((hex >> 16) & 0xff) / 255,
      green: CGFloat((hex >> 8) & 0xff) / 255,
      blue: CGFloat(hex & 0xff) / 255,
      alpha: alpha
    )
  }
}
