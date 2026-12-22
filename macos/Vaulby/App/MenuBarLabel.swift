import AppKit
import SwiftUI

/// The menu bar glyph. Each state is its own template image, so the system
/// tints it for the menu bar's appearance.
struct MenuBarLabel: View {
  let health: Health
  /// The model's blink drives the running frames. A TimelineView in a MenuBarExtra
  /// label redraws in a loop that never yields the main thread.
  let blink: Bool

  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  var body: some View {
    Image(nsImage: MenuBarImage.make(state))
      .accessibilityLabel("Vaulby, \(health.text)")
  }

  private var state: MenuBarImage.State {
    switch health {
    case .running: .running(dim: blink && !reduceMotion)
    case .ok, .unknown: .idle
    case .unavailable, .notConfigured, .failing, .cliMissing, .scheduleOff, .needsRepair, .overdue: .attention
    }
  }
}

enum MenuBarImage {
  enum State: Hashable {
    case idle
    case attention
    /// `dim` alternates the frames of the running animation.
    case running(dim: Bool)
  }

  private static var cache: [State: NSImage] = [:]

  // The states are template SVGs in the asset catalog; macOS tints them.
  static func make(_ state: State) -> NSImage {
    if let cached = cache[state] { return cached }
    let name =
      switch state {
      case .idle, .running(dim: true): "MenuBarOK"
      case .running(dim: false): "MenuBarRunning"
      case .attention: "MenuBarAttention"
      }
    let image = (NSImage(named: name)?.copy() as? NSImage) ?? NSImage()
    image.size = NSSize(width: 18, height: 18)
    image.isTemplate = true
    cache[state] = image
    return image
  }
}
