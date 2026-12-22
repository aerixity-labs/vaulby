import CoreText
import OSLog
import SwiftUI

/// Aerixity's type: Inter in three weights (400, 510, 590), Source Serif 4 italic for a
/// heading's one accent word, and SF Mono only for commands to type.
enum Typeface {
  enum Weight: CGFloat, Sendable {
    case regular = 400
    case medium = 510
    case semibold = 590
  }

  private static let files = ["Inter", "SourceSerif4-Italic"]
  private static let log = Logger.app("fonts")

  /// Registers the bundled fonts for this process. Call once at launch.
  static func register() {
    for name in files {
      guard let url = Bundle.main.url(forResource: name, withExtension: "ttf") else {
        log.error("Missing bundled font \(name, privacy: .public)")
        continue
      }
      var error: Unmanaged<CFError>?
      if !CTFontManagerRegisterFontsForURL(url as CFURL, .process, &error) {
        log.error("Could not register \(name, privacy: .public)")
      }
    }
  }

  private static let weightAxis = 0x7767_6874  // 'wght'
  private static let opticalSizeAxis = 0x6F70_737A  // 'opsz'

  static func sans(_ size: CGFloat, _ weight: Weight = .regular) -> Font {
    // Inter's optical size axis runs 14–32; the site lets it follow the font size.
    variable("Inter-Regular", size: size, axes: [
      weightAxis: weight.rawValue, opticalSizeAxis: min(max(size, 14), 32),
    ], fallback: .system(size: size, weight: weight.system))
  }

  /// Inter with tabular figures, for AppKit controls whose numbers change in place (the time picker).
  static func nsSansTabular(_ size: CGFloat, _ weight: Weight = .regular) -> NSFont {
    let attributes: [CFString: Any] = [
      kCTFontNameAttribute: "Inter-Regular",
      kCTFontVariationAttribute: [weightAxis: weight.rawValue, opticalSizeAxis: min(max(size, 14), 32)] as CFDictionary,
      kCTFontFeatureSettingsAttribute: [[
        kCTFontFeatureTypeIdentifierKey: kNumberSpacingType,
        kCTFontFeatureSelectorIdentifierKey: kMonospacedNumbersSelector,
      ]] as CFArray,
    ]
    let font = CTFontCreateWithFontDescriptor(CTFontDescriptorCreateWithAttributes(attributes as CFDictionary), size, nil)
    guard (CTFontCopyPostScriptName(font) as String).hasPrefix("Inter") else {
      return .monospacedDigitSystemFont(ofSize: size, weight: .regular)
    }
    return font as NSFont
  }

  static func serifItalic(_ size: CGFloat) -> Font {
    variable("SourceSerif4Italic-Italic", size: size, axes: [weightAxis: 400],
             fallback: .system(size: size, design: .serif).italic())
  }

  /// SF Mono: native to macOS and close to Inter's proportions at small sizes.
  static func mono(_ size: CGFloat, _ weight: Weight = .regular) -> Font {
    .system(size: size, weight: weight.system, design: .monospaced)
  }

  private static func variable(_ name: String, size: CGFloat, axes: [Int: CGFloat], fallback: Font) -> Font {
    let attributes: [CFString: Any] = [
      kCTFontNameAttribute: name,
      kCTFontVariationAttribute: axes as CFDictionary,
    ]
    let descriptor = CTFontDescriptorCreateWithAttributes(attributes as CFDictionary)
    let font = CTFontCreateWithFontDescriptor(descriptor, size, nil)
    // CoreText silently substitutes a missing font; keep the system font in that case.
    guard (CTFontCopyPostScriptName(font) as String).hasPrefix(name.components(separatedBy: "-")[0]) else {
      return fallback
    }
    return Font(font)
  }
}

extension Typeface.Weight {
  var system: Font.Weight {
    switch self {
    case .regular: .regular
    case .medium: .medium
    case .semibold: .semibold
    }
  }
}

/// Type roles, sized after affectUI for a compact desktop UI.
enum TextRole {
  /// Setup step headings and the setup-complete message.
  case display
  /// Window page titles.
  case title
  /// The line under a title.
  case lead
  /// Body text.
  case body
  /// Body text in the popover and in rows.
  case bodySmall
  /// Row and setting titles.
  case label
  /// Descriptions, counts, hints.
  case meta

  var font: Font {
    switch self {
    case .display: Typeface.sans(22, .semibold)
    case .title: Typeface.sans(20, .semibold)
    case .lead: Typeface.sans(13.5)
    case .body: Typeface.sans(13)
    case .bodySmall: Typeface.sans(12.5)
    case .label: Typeface.sans(13, .medium)
    case .meta: Typeface.sans(11.5)
    }
  }

  var tracking: CGFloat {
    switch self {
    case .display: -0.4
    case .title: -0.3
    case .label: -0.1
    default: 0
    }
  }

  var lineSpacing: CGFloat {
    switch self {
    case .lead, .body: 3
    case .bodySmall, .meta: 2
    default: 0
    }
  }

  /// Fixed-width digits, so changing numbers don't shift the text. Not for display headings:
  /// they hold no such numbers, and monospacedDigit() widens Inter at that size.
  var tabularDigits: Bool { self != .display }

  var color: Color {
    switch self {
    case .display, .title, .label: Palette.fg
    case .lead, .body, .bodySmall: Palette.fgLight
    case .meta: Palette.fgLighter
    }
  }
}

extension View {
  /// Sets a type role's font, tracking, leading and colour. A `.foregroundStyle` after this
  /// has no effect, as the role's colour sits closer to the text; pass `color` instead.
  func textRole(_ role: TextRole, color: Color? = nil) -> some View {
    font(role.font)
      .tracking(role.tracking)
      .lineSpacing(role.lineSpacing)
      .foregroundStyle(color ?? role.color)
      .modifier(TabularDigits(isOn: role.tabularDigits))
  }
}

private struct TabularDigits: ViewModifier {
  let isOn: Bool

  func body(content: Content) -> some View {
    if isOn { content.monospacedDigit() } else { content }
  }
}
