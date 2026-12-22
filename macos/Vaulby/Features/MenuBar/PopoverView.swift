import SwiftUI

struct PopoverView: View {
  @Environment(AppModel.self) private var model
  @Environment(WindowCoordinator.self) private var windows

  var body: some View {
    VStack(spacing: 0) {
      header
        .padding(.horizontal, 16)
        .padding(.top, 14)
        .padding(.bottom, 12)

      content
        .padding(.horizontal, 10)
        .padding(.bottom, 10)

      Hairline()
      footer
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
    }
    .frame(width: 340)
    .background(Palette.bg)
    .motion(Motion.content, value: model.activity)
    .motion(Motion.content, value: model.status)
    .popoverHook(windows)
    .onAppear { model.requestRefresh() }
  }

  private var header: some View {
    HStack(spacing: 10) {
      BrandLockup(markSize: 24, subtitle: "1Password backups")
      Spacer(minLength: 8)
      Badge(tone: model.health.tone, text: model.health.text, pulses: model.health == .running)
        .fixedSize()
        .layoutPriority(1)
        .motion(Motion.easeOut(0.2), value: model.health)
    }
  }

  @ViewBuilder
  private var content: some View {
    if let status = model.status {
      if status.configured {
        ConfiguredPanel(status: status)
      } else {
        EmptyState(
          systemImage: "lock.shield", title: "Set up your first backup",
          message: "Connect a 1Password service account and choose where backups are saved."
        ) {
          Button("Start setup") { windows.leavePopover { windows.showSetup() } }
            .buttonStyle(.pill(.cta))
        }
        .transition(AnyTransition.arrive)
      }
    } else if let failure = model.refreshError {
      EmptyState(
        systemImage: "exclamationmark.triangle", tone: .destructive, title: failure.title, message: failure.message
      ) {
        Button("Try again") { model.requestRefresh() }.buttonStyle(.pill(.secondary, size: .small))
      }
    } else {
      VStack(alignment: .leading, spacing: 10) {
        Skeleton(height: 120)
        Skeleton(height: 36)
      }
    }
  }

  private var footer: some View {
    HStack(spacing: 2) {
      IconButton(systemImage: "gearshape", label: "Settings") { windows.leavePopover { windows.show(.general) } }
      Spacer()
      IconButton(systemImage: "power", label: "Quit Vaulby") { windows.leavePopover { NSApp.terminate(nil) } }
        .keyboardShortcut("q")
    }
  }
}

/// Attention, the backups card and the backup action for a configured install.
private struct ConfiguredPanel: View {
  let status: EngineStatus

  @Environment(AppModel.self) private var model
  @Environment(WindowCoordinator.self) private var windows
  @State private var repairError: String?

  var body: some View {
    VStack(alignment: .leading, spacing: 10) {
      attention
      Card(title: model.activity.isRunning ? "Backing up" : "Backups", systemImage: "clock") {
        if case .running(let run) = model.activity {
          RunningView(run: run) { model.cancelBackup() }
            .transition(.opacity)
        } else {
          summary.transition(.opacity)
        }
      } action: {
        Button {
          windows.leavePopover { windows.show(.backups) }
        } label: {
          HStack(spacing: 4) {
            Text("Open")
            Image(systemName: "arrow.right").font(.system(size: 9, weight: .semibold))
          }
        }
        .buttonStyle(.pill(.secondary, size: .small))
        .help("Show all backups")
      } footer: {
        Text("Saved to \(Format.locationName(status.backupRoot))")
          .foregroundStyle(Palette.fgLight)
          .lineLimit(1)
          .layoutPriority(1)
        Text(Format.subpath(status.backupRoot))
          .lineLimit(1)
          .truncationMode(.middle)
        Spacer(minLength: 0)
        IconButton(systemImage: "folder", label: "Open in Finder") {
          windows.leavePopover { Workspace.open(status.backupRoot) }
        }
      }
      BackupActionView()
    }
  }

  private var summary: some View {
    VStack(alignment: .leading, spacing: 14) {
      VStack(alignment: .leading, spacing: 2) {
        Text("Next backup").textRole(.meta)
        Text(model.nextBackup.map(Format.day) ?? "Not scheduled")
          .font(Typeface.sans(20, .semibold))
          .tracking(-0.3)
          .foregroundStyle(Palette.fg)
          .contentTransition(.numericText())
        if let text = status.scheduleText {
          Text(text).textRole(.meta)
        }
      }
      HStack(alignment: .top, spacing: 10) {
        StatColumn(
          color: Palette.series[0], label: "Last backup",
          value: model.lastBackupDate.map { Format.relativeDay($0) } ?? "Never")
        StatColumn(
          color: Palette.series[1], label: "Vaults",
          value: model.history.first.map { "\($0.vaults.count)" } ?? "–")
        StatColumn(
          color: Palette.series[2], label: "Size", value: model.history.first.map { Format.bytes($0.bytes) } ?? "–")
      }
    }
  }

  @ViewBuilder
  private var attention: some View {
    switch Attention(status, isRunning: model.activity.isRunning) {
    case .lastRunFailed:
      Banner(
        tone: .destructive, title: status.lastRun?.scheduled == true ? "Scheduled backup failed" : "Last backup failed",
        message: status.lastRun?.error?.message
      ) {
        ActionLink(title: "Open log", systemImage: "arrow.up.right") {
          windows.leavePopover { Workspace.openLog(status.logPath) }
        }
      }
      .transition(AnyTransition.arrive)
    case .cliMissing:
      Banner(tone: .warning, title: "1Password CLI is missing", message: "Install it so scheduled backups can run.") {
        ActionLink(title: "Show how to install") { windows.leavePopover { windows.show(.account) } }
      }
      .transition(AnyTransition.arrive)
    case .scheduleOff, .scheduleUnloaded, .needsRepair:
      Banner(
        tone: .warning, title: status.agent.installed ? "The schedule needs repair" : "The schedule is off",
        message: repairMessage
      ) {
        Button(model.isInstallingSchedule ? "Repairing…" : "Repair schedule") { repair() }
          .buttonStyle(.pill(.secondary, size: .small))
          .disabled(model.isInstallingSchedule)
      }
      .transition(AnyTransition.arrive)
      if let repairError {
        Banner(tone: .destructive, title: "Couldn't repair the schedule", message: repairError)
          .transition(AnyTransition.arrive)
      }
    case .overdue, nil:
      EmptyView()
    }
  }

  private func repair() {
    repairError = nil
    Task {
      do { try await model.installSchedule() } catch { repairError = error.localizedDescription }
    }
  }

  private var repairMessage: String {
    guard status.agent.installed else { return "Backups run only when you start them." }
    if status.agent.program != nil, !status.agent.runsAppEngine {
      return "It runs an older command-line version. Repair it to use this app."
    }
    return "It runs another copy of the app. Repair it so scheduled backups keep running."
  }
}
