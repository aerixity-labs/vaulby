import SwiftUI

/// A segmented control on the tray. The selected segment is a white panel with a hairline
/// that slides between options.
struct SegmentedRail<Value: Hashable>: View {
  let options: [(value: Value, label: String)]
  @Binding var selection: Value
  var fullWidth = true

  @Namespace private var namespace
  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  var body: some View {
    HStack(spacing: 0) {
      ForEach(options, id: \.value) { option in
        let isSelected = option.value == selection
        Button {
          withAnimation(Motion.respecting(reduceMotion, Motion.content)) { selection = option.value }
        } label: {
          Text(option.label)
            .font(Typeface.sans(12, .medium))
            .foregroundStyle(isSelected ? Palette.fg : Palette.fgLighter)
            .padding(.horizontal, 12)
            .frame(height: 24)
            .frame(maxWidth: fullWidth ? .infinity : nil)
            .background {
              if isSelected {
                Color.clear
                  .panelSurface(radius: Radius.small)
                  .matchedGeometryEffect(id: "selection", in: namespace)
              }
            }
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .pointingHandCursor()
        .accessibilityAddTraits(isSelected ? .isSelected : [])
      }
    }
    .padding(3)
    .background(Palette.tray, in: .rect(cornerRadius: Radius.medium + 1, style: .continuous))
  }
}

/// A text field on the control tint, a teal border and halo on focus.
struct FieldBox<Field: View>: View {
  var isFocused: Bool
  var isInvalid = false
  @ViewBuilder var field: Field

  @State private var isHovered = false

  var body: some View {
    field
      .textFieldStyle(.plain)
      .font(Typeface.sans(13))
      .foregroundStyle(Palette.fg)
      .padding(.horizontal, 10)
      .frame(height: 30)
      .background(Palette.panel, in: .rect(cornerRadius: Radius.medium, style: .continuous))
      .overlay {
        RoundedRectangle(cornerRadius: Radius.medium, style: .continuous)
          .strokeBorder(borderColor, lineWidth: 1)
      }
      .background {
        RoundedRectangle(cornerRadius: Radius.medium + 3, style: .continuous)
          .fill(Palette.focus.opacity(isFocused ? 0.22 : 0))
          .padding(-3)
      }
      .onHover { isHovered = $0 }
      .motion(Motion.easeOut(0.15), value: isFocused)
      .motion(Motion.easeOut(0.15), value: isHovered)
  }

  private var borderColor: Color {
    if isInvalid { return Palette.destructive }
    if isFocused { return Palette.focus }
    return isHovered ? Palette.borderControl.opacity(0.6) : Palette.hairlineStrong
  }
}

/// A − n + stepper in the field style.
struct NumberStepper: View {
  @Binding var value: Int
  let range: ClosedRange<Int>
  var suffix: String

  var body: some View {
    HStack(spacing: 0) {
      stepButton("minus", enabled: value > range.lowerBound) { value -= 1 }
      Text("\(value)")
        .font(Typeface.sans(13, .medium)).monospacedDigit()
        .foregroundStyle(Palette.fg)
        .contentTransition(.numericText(value: Double(value)))
        .frame(minWidth: 26)
      stepButton("plus", enabled: value < range.upperBound) { value += 1 }
      if !suffix.isEmpty {
        Text(suffix)
          .font(Typeface.sans(12.5))
          .foregroundStyle(Palette.fgLight)
          .padding(.trailing, 10)
          .contentTransition(.opacity)
      }
    }
    .frame(height: 30)
    .background(Palette.panel, in: .rect(cornerRadius: Radius.medium, style: .continuous))
    .overlay {
      RoundedRectangle(cornerRadius: Radius.medium, style: .continuous).strokeBorder(Palette.hairlineStrong, lineWidth: 1)
    }
    .animation(Motion.press, value: value)
    .accessibilityElement(children: .ignore)
    .accessibilityLabel(suffix.isEmpty ? "\(value)" : "\(value) \(suffix)")
    .accessibilityAdjustableAction { direction in
      switch direction {
      case .increment: if value < range.upperBound { value += 1 }
      case .decrement: if value > range.lowerBound { value -= 1 }
      @unknown default: break
      }
    }
  }

  private func stepButton(_ symbol: String, enabled: Bool, action: @escaping () -> Void) -> some View {
    Button(action: action) {
      Image(systemName: symbol)
        .font(.system(size: 10, weight: .semibold))
        .foregroundStyle(Palette.fgLight)
        .frame(width: 28, height: 30)
        .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .pointingHandCursor()
    .disabled(!enabled)
    .opacity(enabled ? 1 : 0.35)
  }
}

/// Seven round day chips, Sunday first. The value counts from 0 = Sunday,
/// as launchd does.
struct WeekdayPicker: View {
  @Binding var selection: Int

  @Environment(\.accessibilityReduceMotion) private var reduceMotion
  @Namespace private var namespace

  private var symbols: [String] { Calendar.current.veryShortStandaloneWeekdaySymbols }
  private var names: [String] { Calendar.current.standaloneWeekdaySymbols }

  var body: some View {
    HStack(spacing: 4) {
      ForEach(0..<7, id: \.self) { day in
        let isSelected = day == selection
        Button {
          withAnimation(Motion.respecting(reduceMotion, Motion.press)) { selection = day }
        } label: {
          Text(symbols[day])
            .font(Typeface.sans(12, .medium))
            .foregroundStyle(isSelected ? Palette.onPrimary : Palette.fgLight)
            .frame(width: 28, height: 28)
            .background {
              if isSelected {
                Circle().fill(Palette.primary).matchedGeometryEffect(id: "day", in: namespace)
              } else {
                Circle().strokeBorder(Palette.hairlineStrong, lineWidth: 1)
              }
            }
            .contentShape(.circle)
        }
        .buttonStyle(.plain)
        .pointingHandCursor()
        .accessibilityLabel(names[day])
        .accessibilityAddTraits(isSelected ? .isSelected : [])
      }
    }
    .accessibilityElement(children: .contain)
  }
}

/// Hours and minutes in the field style: type, use the arrow keys, or step.
struct TimeField: View {
  @Binding var hour: Int
  @Binding var minute: Int

  var body: some View {
    FieldBox(isFocused: false) {
      TimePicker(hour: $hour, minute: $minute)
        .frame(width: 66)
    }
    .fixedSize()
    .accessibilityLabel("Time")
  }
}

/// An unbezeled NSDatePicker, so the field style draws the border. SwiftUI's
/// DatePicker always draws its own bezel on macOS.
private struct TimePicker: NSViewRepresentable {
  @Binding var hour: Int
  @Binding var minute: Int

  func makeNSView(context: Context) -> NSDatePicker {
    let picker = NSDatePicker()
    picker.datePickerStyle = .textFieldAndStepper
    picker.datePickerElements = .hourMinute
    picker.isBezeled = false
    picker.isBordered = false
    picker.drawsBackground = false
    picker.focusRingType = .none
    picker.textColor = .labelColor
    picker.font = Typeface.nsSansTabular(13, .medium)
    picker.target = context.coordinator
    picker.action = #selector(Coordinator.changed(_:))
    return picker
  }

  func updateNSView(_ picker: NSDatePicker, context: Context) {
    context.coordinator.parent = self
    let date = Calendar.current.date(from: DateComponents(hour: hour, minute: minute)) ?? .now
    if picker.dateValue != date { picker.dateValue = date }
  }

  func makeCoordinator() -> Coordinator { Coordinator(parent: self) }

  final class Coordinator: NSObject {
    var parent: TimePicker

    init(parent: TimePicker) { self.parent = parent }

    @objc func changed(_ sender: NSDatePicker) {
      let parts = Calendar.current.dateComponents([.hour, .minute], from: sender.dateValue)
      parent.hour = parts.hour ?? 0
      parent.minute = parts.minute ?? 0
    }
  }
}

/// A 32×20 switch after affectUI's: grey track when off, ink when on, the
/// thumb inset 2pt. Text on the left, the switch on the right.
struct PillToggleStyle: ToggleStyle {
  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  func makeBody(configuration: Configuration) -> some View {
    Button {
      withAnimation(Motion.respecting(reduceMotion, Motion.toggle)) { configuration.isOn.toggle() }
    } label: {
      HStack(alignment: .center, spacing: 16) {
        configuration.label.frame(maxWidth: .infinity, alignment: .leading)
        Capsule()
          .fill(configuration.isOn ? Palette.primary : Palette.toggleOff)
          .frame(width: 32, height: 20)
          .overlay(alignment: configuration.isOn ? .trailing : .leading) {
            Circle()
              .fill(configuration.isOn ? Palette.onPrimary : Color.white)
              .shadow(color: .black.opacity(0.2), radius: 1, y: 1)
              .padding(2)
          }
      }
      .contentShape(.rect)
    }
    .buttonStyle(.plain)
    .pointingHandCursor()
    .accessibilityRepresentation { Toggle(isOn: configuration.$isOn) { configuration.label } }
  }
}

extension ToggleStyle where Self == PillToggleStyle {
  static var pill: PillToggleStyle { PillToggleStyle() }
}
