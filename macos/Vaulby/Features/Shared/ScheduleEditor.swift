import SwiftUI

/// Frequency, interval, weekday or day, and time, as an aligned form, with
/// the next backups it produces underneath.
struct ScheduleEditor: View {
  @Binding var schedule: Schedule
  var lastBackup: Date?

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      row("Repeat") {
        SegmentedRail(
          options: Frequency.allCases.map { ($0, $0.rawValue.capitalized) },
          selection: frequency, fullWidth: false)
      }
      row("Every") {
        NumberStepper(
          value: $schedule.interval, range: 1...schedule.frequency.maxInterval,
          suffix: schedule.frequency.unit(count: schedule.interval))
      }
      switch schedule.frequency {
      case .daily:
        EmptyView()
      case .weekly:
        row("On") { WeekdayPicker(selection: $schedule.weekday) }
          .transition(.opacity)
      case .monthly:
        row("On") {
          HStack(spacing: 8) {
            Text("Day").textRole(.bodySmall)
            NumberStepper(value: $schedule.day, range: 1...28, suffix: "of the month")
          }
        }
        .transition(.opacity)
      }
      row("At") { TimeField(hour: $schedule.hour, minute: $schedule.minute) }

      Hairline()

      HStack(alignment: .firstTextBaseline, spacing: 0) {
        Text("Next")
          .textRole(.bodySmall)
          .frame(width: Self.labelWidth, alignment: .leading)
        VStack(alignment: .leading, spacing: 3) {
          Text(upcoming)
            .font(Typeface.sans(12.5, .medium))
            .foregroundStyle(Palette.fg)
            .monospacedDigit()
            .contentTransition(.numericText())
          Text("If the Mac is asleep, the backup runs when it wakes.").textRole(.meta)
        }
      }
      .accessibilityElement(children: .combine)
    }
    .motion(Motion.easeOut(0.2), value: schedule)
  }

  private static let labelWidth: CGFloat = 72

  private func row(_ label: String, @ViewBuilder control: () -> some View) -> some View {
    HStack(spacing: 0) {
      Text(label)
        .textRole(.bodySmall)
        .frame(width: Self.labelWidth, alignment: .leading)
      control()
      Spacer(minLength: 0)
    }
  }

  /// Keeps the interval inside the new unit's range when the unit changes.
  private var frequency: Binding<Frequency> {
    Binding {
      schedule.frequency
    } set: { frequency in
      schedule.frequency = frequency
      schedule.interval = min(schedule.interval, frequency.maxInterval)
    }
  }

  private var upcoming: String {
    let dates = ScheduleMath.upcoming(after: .now, schedule: schedule, lastBackup: lastBackup, count: 3)
    guard let first = dates.first else { return "Not scheduled" }
    return dates.map(Format.day).joined(separator: " · ") + " at " + Format.time(first)
  }
}
