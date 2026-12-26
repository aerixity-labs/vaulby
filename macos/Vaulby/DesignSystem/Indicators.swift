import SwiftUI

/// A dot that pulses softly. The word beside it always says the state, so the
/// colour is never the only signal.
struct PulseDot: View {
  var tone: Tone
  var pulses = true

  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var animating = false

  var body: some View {
    ZStack {
      if pulses && !reduceMotion {
        Circle()
          .fill(tone.solid.opacity(0.45))
          .scaleEffect(animating ? 2.4 : 1)
          .opacity(animating ? 0 : 1)
      }
      Circle().fill(tone.solid)
    }
    .frame(width: 6, height: 6)
    .onAppear {
      guard pulses, !reduceMotion else { return }
      withAnimation(Motion.easeOut(2.8).repeatForever(autoreverses: false)) { animating = true }
    }
    .accessibilityHidden(true)
  }
}

/// A status as a soft-toned pill with a leading dot, as affectUI's badge.
struct Badge: View {
  let tone: Tone
  let text: String
  var pulses = false

  var body: some View {
    HStack(spacing: 6) {
      PulseDot(tone: tone, pulses: pulses)
      Text(text)
        .font(Typeface.sans(11.5, .medium))
        .monospacedDigit()
        .foregroundStyle(tone.onSubtle)
        .contentTransition(.opacity)
    }
    .padding(.horizontal, 9)
    .frame(height: 22)
    .fixedSize()
    .background(tone.subtle, in: .capsule)
    .accessibilityElement(children: .combine)
    .accessibilityLabel("Status: \(text)")
  }
}

/// A step number: ink when current, on the tray otherwise.
struct NumberTile: View {
  let number: Int
  var isActive = false

  var body: some View {
    Text("\(number)")
      .font(Typeface.sans(11, .medium))
      .monospacedDigit()
      .foregroundStyle(isActive ? Palette.onPrimary : Palette.fgLighter)
      .frame(width: 22, height: 22)
      .background(isActive ? Palette.primary : Palette.panel, in: .circle)
      // A hairline keeps an upcoming step visible on the grey sidebar.
      .overlay { if !isActive { Circle().strokeBorder(Palette.hairlineStrong, lineWidth: 1) } }
  }
}

/// A glyph on a small white tile with a hairline, as in affectUI's card header.
struct IconTile: View {
  let systemImage: String
  var tone: Tone = .neutral
  var size: CGFloat = 28

  var body: some View {
    Image(systemName: systemImage)
      .font(.system(size: size * 0.5, weight: .medium))
      .foregroundStyle(tone == .neutral ? Palette.fgLighter : tone.solid)
      .frame(width: size, height: size)
      .background(Palette.panel, in: .rect(cornerRadius: size * 0.28, style: .continuous))
      .overlay {
        RoundedRectangle(cornerRadius: size * 0.28, style: .continuous).strokeBorder(Palette.hairline, lineWidth: 1)
      }
      .shadow(color: .black.opacity(0.05), radius: 1, y: 1)
      .accessibilityHidden(true)
  }
}

/// A name in a neutral soft pill.
struct Chip: View {
  let text: String

  var body: some View {
    Text(text)
      .font(Typeface.sans(11.5, .medium))
      .foregroundStyle(Palette.fgLight)
      .padding(.horizontal, 9)
      .frame(height: 22)
      .background(Palette.neutralSoft, in: .capsule)
  }
}

/// An inline message on a tinted surface.
struct Banner<Actions: View>: View {
  let tone: Tone
  let title: String
  var message: String?
  @ViewBuilder var actions: Actions

  var body: some View {
    HStack(alignment: .top, spacing: 10) {
      Image(systemName: icon)
        .font(.system(size: 12, weight: .semibold))
        .foregroundStyle(tone.onSubtle)
        .padding(.top, 1)
      VStack(alignment: .leading, spacing: 3) {
        Text(title).font(Typeface.sans(12.5, .medium)).foregroundStyle(tone.onSubtle)
        if let message {
          Text(message)
            .font(Typeface.sans(12))
            .foregroundStyle(tone.onSubtle.opacity(0.85))
            .fixedSize(horizontal: false, vertical: true)
            .textSelection(.enabled)
        }
        actions.padding(.top, 4)
      }
      Spacer(minLength: 0)
    }
    .padding(10)
    .background(tone.subtle, in: .rect(cornerRadius: Radius.large, style: .continuous))
    .overlay {
      RoundedRectangle(cornerRadius: Radius.large, style: .continuous)
        .strokeBorder(tone == .neutral ? Palette.hairline : tone.solid.opacity(0.18), lineWidth: 1)
    }
    .accessibilityElement(children: .contain)
  }

  private var icon: String {
    switch tone {
    case .neutral: "info.circle.fill"
    case .success: "checkmark.circle.fill"
    case .warning: "exclamationmark.triangle.fill"
    case .destructive: "xmark.octagon.fill"
    }
  }
}

extension Banner where Actions == EmptyView {
  init(tone: Tone, title: String, message: String? = nil) {
    self.init(tone: tone, title: title, message: message) { EmptyView() }
  }
}

/// No content, or a failure: a dashed frame with an icon tile, a title, one line of text
/// and actions, as affectUI's empty state.
struct EmptyState<Actions: View>: View {
  let systemImage: String
  var tone: Tone = .neutral
  let title: String
  let message: String
  @ViewBuilder var actions: Actions

  var body: some View {
    VStack(spacing: 0) {
      IconTile(systemImage: systemImage, tone: tone, size: 40)
      Text(title)
        .font(Typeface.sans(13.5, .medium))
        .foregroundStyle(Palette.fg)
        .multilineTextAlignment(.center)
        .padding(.top, 14)
      Text(message)
        .font(Typeface.sans(12.5))
        .foregroundStyle(Palette.fgLighter)
        .multilineTextAlignment(.center)
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: 300)
        .padding(.top, 4)
      actions.padding(.top, 16)
    }
    .frame(maxWidth: .infinity)
    .padding(.horizontal, 20)
    .padding(.top, 28)
    .padding(.bottom, 30)
    .background(Palette.tray.opacity(0.5), in: .rect(cornerRadius: Radius.tray, style: .continuous))
    .overlay {
      RoundedRectangle(cornerRadius: Radius.tray, style: .continuous)
        .strokeBorder(Palette.hairlineStrong, style: StrokeStyle(lineWidth: 1, dash: [4, 3]))
    }
  }
}

/// A shimmering placeholder block while content loads.
struct Skeleton: View {
  var height: CGFloat = 12

  var body: some View {
    RoundedRectangle(cornerRadius: 4, style: .continuous)
      .fill(Palette.neutralSoft)
      .shimmer(Palette.hover)
      .frame(height: height)
      .accessibilityHidden(true)
  }
}

/// A band of `color` that sweeps across the view every 1.4s; none under Reduce Motion.
struct Shimmer: ViewModifier {
  let color: Color

  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @State private var phase: CGFloat = -1

  func body(content: Content) -> some View {
    content.overlay {
      if !reduceMotion {
        GeometryReader { proxy in
          LinearGradient(colors: [.clear, color, .clear], startPoint: .leading, endPoint: .trailing)
            .frame(width: proxy.size.width * 0.6)
            .offset(x: phase * proxy.size.width)
        }
        .clipped()
        .allowsHitTesting(false)
        .onAppear {
          withAnimation(.linear(duration: 1.4).repeatForever(autoreverses: false)) { phase = 1.4 }
        }
      }
    }
  }
}

extension View {
  func shimmer(_ color: Color) -> some View { modifier(Shimmer(color: color)) }
}

/// A value over a small label, with a coloured rule on its left.
struct StatColumn: View {
  let color: Color
  let label: String
  let value: String

  var body: some View {
    HStack(spacing: 8) {
      RoundedRectangle(cornerRadius: 1).fill(color).frame(width: 2)
      VStack(alignment: .leading, spacing: 1) {
        Text(value)
          .font(Typeface.sans(13, .medium))
          .monospacedDigit()
          .foregroundStyle(Palette.fg)
          .lineLimit(1)
          .contentTransition(.numericText())
        Text(label).textRole(.meta).lineLimit(1)
      }
    }
    .fixedSize(horizontal: false, vertical: true)
    .frame(maxWidth: .infinity, alignment: .leading)
    .accessibilityElement(children: .combine)
  }
}
