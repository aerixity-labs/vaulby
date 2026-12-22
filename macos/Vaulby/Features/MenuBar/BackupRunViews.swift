import SwiftUI

/// Below the backups card: "Back up now", or the outcome of the last run.
struct BackupActionView: View {
  @Environment(AppModel.self) private var model
  @Environment(WindowCoordinator.self) private var windows

  var body: some View {
    Group {
      switch model.activity {
      case .idle:
        Button("Back up now") { model.startBackup() }
          .buttonStyle(.pill(.cta, size: .large, fullWidth: true))
          .keyboardShortcut(.defaultAction)
          .transition(.opacity)

      case .running:
        EmptyView()

      case .succeeded(let run):
        Banner(
          tone: .success, title: "Backup complete",
          message: Format.backupSummary(
            vaults: run.vaults.count, items: run.totalItems, durationMs: run.durationMs, removed: run.removed.count)
        ) {
          HStack(spacing: 8) {
            if let dir = run.vaults.first?.dir {
              Button("Open in Finder") {
                windows.leavePopover { Workspace.reveal((dir as NSString).deletingLastPathComponent) }
              }
              .buttonStyle(.pill(.secondary, size: .small))
            }
            // A ghost button's padding would indent it from the text when it stands alone.
            Button("Dismiss") { model.dismissActivity() }
              .buttonStyle(.pill(run.vaults.first?.dir == nil ? .secondary : .ghost, size: .small))
          }
        }
        .transition(AnyTransition.arrive)

      case .failed(let failure):
        Banner(tone: .destructive, title: failure.title, message: failure.message) {
          HStack(spacing: 8) {
            Button("Try again") { model.startBackup() }
              .buttonStyle(.pill(.secondary, size: .small))
            Button("Dismiss") { model.dismissActivity() }
              .buttonStyle(.pill(.ghost, size: .small))
          }
        }
        .transition(AnyTransition.arrive)
      }
    }
    .motion(Motion.content, value: model.activity)
  }
}

/// A running backup: the phase, a strip of ticks per vault that fill as items are
/// fetched, and each vault's count, after affectUI's time split.
struct RunningView: View {
  let run: BackupRun
  let cancel: () -> Void

  private static let ticks = 44

  var body: some View {
    VStack(alignment: .leading, spacing: 12) {
      HStack(spacing: 8) {
        ProgressView().controlSize(.small).scaleEffect(0.7).frame(width: 14, height: 14)
        Text(run.phase)
          .font(Typeface.sans(12.5, .medium))
          .foregroundStyle(Palette.fg)
          .lineLimit(1)
          .contentTransition(.opacity)
        Spacer()
        Text("\(Int(run.fraction * 100))%")
          .font(Typeface.sans(12.5, .medium))
          .monospacedDigit()
          .foregroundStyle(Palette.fgLighter)
          .contentTransition(.numericText(value: run.fraction))
      }

      strip

      if !run.vaults.isEmpty {
        HStack(alignment: .top, spacing: 10) {
          ForEach(Array(run.vaults.prefix(4).enumerated()), id: \.element.id) { index, vault in
            StatColumn(
              color: Palette.series[index % Palette.series.count], label: vault.name,
              value: vault.total > 0 ? "\(vault.saved ? vault.total : vault.done)/\(vault.total)" : "…")
          }
        }
      }

      Button("Cancel", action: cancel)
        .buttonStyle(.pill(.secondary, size: .small))
        .keyboardShortcut(.cancelAction)
    }
    .accessibilityElement(children: .contain)
    .accessibilityLabel("Backing up, \(Int(run.fraction * 100)) percent")
  }

  private var strip: some View {
    let ticks = run.ticks(Self.ticks)
    return row(ticks, fill: color)
      // The sheen runs over the filled ticks only, so the part still to come stays still.
      .overlay { Color.clear.shimmer(Palette.sheen).mask { row(ticks) { $0.filled ? .black : .clear } } }
      .frame(height: 18)
      .motion(Motion.easeOut(0.3), value: run)
      .accessibilityHidden(true)
  }

  private func row(_ ticks: [BackupRun.Tick], fill: @escaping (BackupRun.Tick) -> Color) -> some View {
    HStack(spacing: 2) {
      ForEach(Array(ticks.enumerated()), id: \.offset) { _, tick in
        Capsule().fill(fill(tick)).frame(maxWidth: .infinity)
      }
    }
  }

  private func color(_ tick: BackupRun.Tick) -> Color {
    guard tick.filled, let vault = tick.vault else { return Palette.neutralSoft }
    return Palette.series[vault % Palette.series.count]
  }
}
