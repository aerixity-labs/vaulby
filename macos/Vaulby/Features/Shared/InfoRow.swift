import SwiftUI

/// A label and value row inside a frame.
struct InfoRow<Trailing: View>: View {
  let label: String
  let value: String
  var detail: String?
  @ViewBuilder var trailing: Trailing

  var body: some View {
    HStack(alignment: .firstTextBaseline, spacing: 12) {
      Text(label)
        .textRole(.bodySmall)
        .lineLimit(1)
        .frame(width: 96, alignment: .leading)
      VStack(alignment: .leading, spacing: 2) {
        Text(value)
          .font(Typeface.sans(12.5, .medium))
          .foregroundStyle(Palette.fg)
          .lineLimit(1)
          .truncationMode(.middle)
          .contentTransition(.numericText())
        if let detail {
          Text(detail).textRole(.meta).lineLimit(2).truncationMode(.middle)
        }
      }
      Spacer(minLength: 0)
      trailing
    }
    .frame(minHeight: 24)
    .accessibilityElement(children: .combine)
  }
}

extension InfoRow where Trailing == EmptyView {
  init(label: String, value: String, detail: String? = nil) {
    self.init(label: label, value: value, detail: detail) { EmptyView() }
  }
}
