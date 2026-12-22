import SwiftUI

/// Aerixity's motion: a strong ease-out for things arriving, short durations, and springs
/// for anything the pointer drives. Under Reduce Motion everything becomes a fade, or nothing.
enum Motion {
  /// `cubic-bezier(0.23, 1, 0.32, 1)`, the site's `--ease-out`.
  static func easeOut(_ duration: Double = 0.25) -> Animation {
    .timingCurve(0.23, 1, 0.32, 1, duration: duration)
  }

  /// Presses and toggles: quick, barely bouncy.
  static let press = Animation.spring(duration: 0.22, bounce: 0.18)

  /// Content swapping in a container: settles without wobble.
  static let content = Animation.spring(duration: 0.38, bounce: 0.08)

  /// affectUI's switch: 260ms on (0.22, 1, 0.36, 1).
  static let toggle = Animation.timingCurve(0.22, 1, 0.36, 1, duration: 0.26)

  /// Picks `animation`, or a short fade when Reduce Motion is on.
  static func respecting(_ reduceMotion: Bool, _ animation: Animation) -> Animation {
    reduceMotion ? .linear(duration: 0.12) : animation
  }
}

extension AnyTransition {
  /// Content arriving: a small rise and fade, on the ease-out curve.
  static var arrive: AnyTransition {
    .asymmetric(
      insertion: .opacity.combined(with: .offset(y: 6)).combined(with: .scale(scale: 0.98, anchor: .top)),
      removal: .opacity
    )
  }

  /// A step moving forward or back in a flow.
  static func step(forward: Bool) -> AnyTransition {
    .asymmetric(
      insertion: .opacity.combined(with: .offset(x: forward ? 24 : -24)),
      removal: .opacity.combined(with: .offset(x: forward ? -24 : 24))
    )
  }
}

/// Animates `value` changes with `animation`, or a fade under Reduce Motion.
private struct MotionModifier<Value: Equatable>: ViewModifier {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  let animation: Animation
  let value: Value

  func body(content: Content) -> some View {
    content.animation(Motion.respecting(reduceMotion, animation), value: value)
  }
}

extension View {
  func motion<Value: Equatable>(_ animation: Animation, value: Value) -> some View {
    modifier(MotionModifier(animation: animation, value: value))
  }
}
