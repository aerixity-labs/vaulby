import SwiftUI

/// The brand mark at a given size.
struct BrandMark: View {
  var size: CGFloat = 22

  var body: some View {
    // fg and onPrimary swap in dark mode, so the tile inverts with it.
    Image("VaulbyMark")
      .renderingMode(.template)
      .resizable()
      .interpolation(.high)
      .scaledToFit()
      .frame(width: size * 0.55, height: size * 0.55)
      .foregroundStyle(Palette.onPrimary)
      .frame(width: size, height: size)
      .background(Palette.fg, in: .rect(cornerRadius: size * 0.25, style: .continuous))
      .accessibilityHidden(true)
  }
}

/// The app's mark and name, with a line under the name.
struct BrandLockup: View {
  let markSize: CGFloat
  let subtitle: String

  var body: some View {
    HStack(spacing: 10) {
      BrandMark(size: markSize)
      VStack(alignment: .leading, spacing: 0) {
        Text("Vaulby").font(Typeface.sans(13.5, .semibold)).foregroundStyle(Palette.fg)
        Text(subtitle).textRole(.meta).lineLimit(1)
      }
    }
    .accessibilityElement(children: .combine)
  }
}
