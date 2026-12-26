import SwiftUI

/// Turns the launchd schedule on or off at once, unlike the settings below it, which
/// wait for Save changes.
private struct AutomaticBackups: View {
  let status: EngineStatus
  @Environment(AppModel.self) private var model
  @State private var confirmOff = false
  @State private var failure: String?

  var body: some View {
    VStack(alignment: .leading, spacing: 12) {
      SettingToggle(title: "Back up automatically", detail: detail, isOn: binding)
        .disabled(model.isInstallingSchedule)
      if isBroken {
        Banner(
          tone: .warning, title: "Automatic backups aren't running",
          message: "The schedule needs to be set up again. Your settings and backups are kept."
        ) {
          Button(model.isInstallingSchedule ? "Fixing…" : "Fix it") { turnOn() }
            .buttonStyle(.pill(.secondary, size: .small))
            .disabled(model.isInstallingSchedule)
        }
      }
      if let failure {
        Banner(tone: .destructive, title: "Couldn't change automatic backups", message: failure)
      }
    }
    .confirmationDialog("Turn off automatic backups?", isPresented: $confirmOff) {
      Button("Turn off", role: .destructive) { turnOff() }
    } message: {
      Text("Your settings and backups are kept. Backups run only when you choose Back up now, until you turn this back on.")
    }
  }

  private var isOn: Bool { status.agent.installed }
  private var isBroken: Bool { isOn && status.agent.needsRepair }

  private var detail: String {
    if model.isInstallingSchedule { return "Turning on…" }
    return isOn
      ? "Runs on the schedule below, even when Vaulby is closed."
      : "Off. Backups run only when you choose Back up now."
  }

  private var binding: Binding<Bool> {
    Binding { isOn } set: { on in
      if on { turnOn() } else { confirmOff = true }
    }
  }

  private func turnOn() {
    failure = nil
    Task {
      do { try await model.installSchedule() } catch { failure = error.localizedDescription }
    }
  }

  private func turnOff() {
    failure = nil
    Task {
      do { try await model.removeSchedule() } catch { failure = error.localizedDescription }
    }
  }
}

/// The Schedule page's editable settings: the destination, frequency and cleanup.
struct ScheduleDraft: Equatable {
  var path: String
  var schedule: Schedule
  var retention: Retention?

  init(_ status: EngineStatus) {
    path = status.backupRoot
    schedule = status.schedule ?? .default
    retention = status.retention
  }
}

struct SchedulePage: View {
  @Environment(AppModel.self) private var model

  /// nil until something is edited, so the page follows the saved settings.
  @State private var edits: ScheduleDraft?
  @State private var save: SaveState = .idle

  /// Saving the page. "Saved" shows for two seconds, and the button stays on "Saving…" until it goes.
  private enum SaveState: Equatable {
    case idle
    case saving
    case saved
    case failed(EngineFailure)

    var isBusy: Bool { self == .saving || self == .saved }
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      if let status = model.status, status.configured {
        let draft = binding(for: status)
        let hasChanges = draft.wrappedValue != ScheduleDraft(status)
        SettingsGroup(title: "Automatic backups", systemImage: "clock.arrow.circlepath") {
          AutomaticBackups(status: status)
        }
        SettingsGroup(title: "Destination", systemImage: "folder", padding: 0) {
          DestinationChooser(path: draft.path, defaultPath: status.defaultBackupRoot)
        }
        SettingsGroup(title: "Frequency", systemImage: "calendar") {
          ScheduleEditor(schedule: draft.schedule, lastBackup: model.lastBackupDate)
        }
        SettingsGroup(title: "Cleanup", systemImage: "trash") {
          RetentionEditor(retention: draft.retention, dates: model.history.map(\.date))
        }

        HStack(spacing: 10) {
          if case .failed(let error) = save {
            Text(error.message).textRole(.bodySmall, color: Palette.destructive).lineLimit(2)
          } else if save == .saved {
            Label("Saved", systemImage: "checkmark").font(Typeface.sans(12, .medium))
              .foregroundStyle(Palette.success)
              .transition(.opacity)
          }
          Spacer()
          Button("Revert") { revert() }
            .buttonStyle(.pill(.ghost))
            .disabled(!hasChanges)
          Button(save.isBusy ? "Saving…" : "Save changes") { saveChanges(draft.wrappedValue) }
            .buttonStyle(.pill(.cta))
            .disabled(!hasChanges || save.isBusy)
        }
        .padding(.bottom, 22)

      } else {
        EmptyState(
          systemImage: "calendar.badge.clock", title: "Vaulby is not set up yet",
          message: "Finish setup to choose a folder and a schedule.") { EmptyView() }
      }
    }
    .motion(Motion.easeOut(0.2), value: save == .saved)
  }

  private func binding(for status: EngineStatus) -> Binding<ScheduleDraft> {
    Binding { edits ?? ScheduleDraft(status) } set: { edits = $0 }
  }

  private func revert() {
    edits = nil
    if case .failed = save { save = .idle }
  }

  private func saveChanges(_ draft: ScheduleDraft) {
    save = .saving
    Task {
      do {
        try await model.configure(
          token: nil, backupPath: draft.path, schedule: draft.schedule, retention: draft.retention)
        edits = nil
        save = .saved
        try? await Task.sleep(for: .seconds(2))
        save = .idle
      } catch {
        save = .failed(EngineFailure(error))
      }
    }
  }
}

/// Turns automatic removal of old backups on or off and sets the age.
private struct RetentionEditor: View {
  @Binding var retention: Retention?
  let dates: [String]

  var body: some View {
    VStack(alignment: .leading, spacing: 14) {
      SettingToggle(
        title: "Remove old backups",
        detail: "Runs after each successful backup. The newest backup is always kept.",
        isOn: isOn)
      if let policy = retention {
        Hairline()
        HStack(spacing: 10) {
          Text("Older than")
            .textRole(.bodySmall)
            .frame(width: 72, alignment: .leading)
          NumberStepper(value: count, range: 1...policy.unit.maxCount, suffix: "")
            .fixedSize()
          SegmentedRail(
            options: RetentionUnit.allCases.map { ($0, $0.rawValue.capitalized) },
            selection: unit, fullWidth: false)
          Spacer(minLength: 0)
        }
        Hairline()
        preview(policy)
      }
    }
    .motion(Motion.easeOut(0.2), value: retention)
  }

  @ViewBuilder
  private func preview(_ policy: Retention) -> some View {
    let expired = RetentionMath.expired(dates, retention: policy, now: .now)
    let cutoff = Format.fullDay(RetentionMath.cutoff(policy, now: .now))
    HStack(alignment: .firstTextBaseline, spacing: 8) {
      Image(systemName: expired.isEmpty ? "checkmark.circle" : "exclamationmark.triangle")
        .font(.system(size: 12, weight: .medium))
        .foregroundStyle(expired.isEmpty ? Palette.fgLighter : Palette.warning)
      VStack(alignment: .leading, spacing: 2) {
        Text(
          expired.isEmpty
            ? "Nothing to remove yet. Backups from before \(cutoff) will be removed."
            : "The next backup will remove \(Format.backups(expired.count)) from before \(cutoff)."
        )
        .font(Typeface.sans(12.5, .medium))
        .foregroundStyle(Palette.fg)
        Text("Removed backups are deleted permanently and can't be restored.").textRole(.meta)
      }
    }
    .accessibilityElement(children: .combine)
  }

  private var isOn: Binding<Bool> {
    Binding { retention != nil } set: { retention = $0 ? .default : nil }
  }

  private var count: Binding<Int> {
    Binding { retention?.count ?? Retention.default.count } set: { retention?.count = $0 }
  }

  /// Keeps the count inside the new unit's range when the unit changes.
  private var unit: Binding<RetentionUnit> {
    Binding {
      retention?.unit ?? Retention.default.unit
    } set: { unit in
      guard var policy = retention else { return }
      policy.unit = unit
      policy.count = min(policy.count, unit.maxCount)
      retention = policy
    }
  }
}
