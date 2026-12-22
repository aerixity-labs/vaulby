import SwiftUI

/// Every dated backup in the backup folder, newest first.
struct BackupsPage: View {
  @Environment(AppModel.self) private var model
  @State private var pendingDelete: BackupRecord?
  @State private var deleteError: String?

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      if model.history.isEmpty {
        EmptyState(
          systemImage: "archivebox", title: "No backups yet",
          message: "Each backup appears here as a dated folder with one subfolder per vault."
        ) {
          if model.status?.configured == true {
            Button("Back up now") { model.startBackup() }
              .buttonStyle(.pill(.secondary, size: .small))
              .disabled(model.activity.isRunning)
          }
        }
      } else {
        if let deleteError {
          Banner(tone: .destructive, title: "Couldn't delete the backup", message: deleteError)
        }
        Card(title: summary, systemImage: "archivebox", padding: 0) {
          VStack(spacing: 0) {
            ForEach(Array(model.history.enumerated()), id: \.element.id) { index, record in
              if index > 0 { Hairline() }
              BackupRow(record: record, removedNext: expiring.contains(record.date)) { pendingDelete = record }
            }
          }
        } action: {
          if let root = model.status?.backupRoot {
            Button("Open in Finder") { Workspace.open(root) }
              .buttonStyle(.pill(.secondary, size: .small))
          }
        }
      }
    }
    .onAppear { model.requestRefresh() }
    .confirmationDialog(
      pendingDelete.map { "Delete the backup from \(Self.title($0))?" } ?? "",
      isPresented: Binding { pendingDelete != nil } set: { if !$0 { pendingDelete = nil } },
      presenting: pendingDelete
    ) { record in
      Button("Delete backup", role: .destructive) { delete(record) }
    } message: { record in
      Text("\(Format.vaults(record.vaults.count)), \(Format.bytes(record.bytes)). The files are deleted permanently and can't be restored.")
    }
  }

  /// Dates the next backup's cleanup will remove.
  private var expiring: Set<String> {
    guard let retention = model.status?.retention else { return [] }
    return Set(RetentionMath.expired(model.history.map(\.date), retention: retention, now: .now))
  }

  private static func title(_ record: BackupRecord) -> String {
    record.day.map(Format.fullDay) ?? record.date
  }

  private func delete(_ record: BackupRecord) {
    deleteError = nil
    Task {
      do {
        try await model.deleteBackup(record)
      } catch {
        deleteError = error.localizedDescription
      }
    }
  }

  private var summary: String {
    let total = model.history.reduce(Int64(0)) { $0 + $1.bytes }
    return "\(Format.backups(model.history.count)), \(Format.bytes(total))"
  }
}

/// One dated backup; expands to its vaults.
private struct BackupRow: View {
  let record: BackupRecord
  let removedNext: Bool
  let onDelete: () -> Void
  @State private var expanded = false
  @State private var isHovered = false
  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      Button {
        withAnimation(Motion.respecting(reduceMotion, Motion.content)) { expanded.toggle() }
      } label: {
        HStack(spacing: 10) {
          Image(systemName: "chevron.right")
            .font(.system(size: 9, weight: .bold))
            .foregroundStyle(isHovered || expanded ? Palette.fg : Palette.fgLighter)
            .rotationEffect(.degrees(expanded ? 90 : 0))
            .frame(width: 10)
          Text(record.date).font(Typeface.sans(13, .medium)).monospacedDigit().foregroundStyle(Palette.fg)
            .fixedSize()
          if let date = record.day {
            // The one part of the row that gives way when it's narrow, so the row never widens the window.
            Text(Format.relativeDay(date))
              .textRole(.meta, color: isHovered ? Palette.fgLight : Palette.fgLighter)
              .lineLimit(1)
              .truncationMode(.tail)
              .layoutPriority(-1)
          }
          Spacer(minLength: 4)
          // Left of the fixed-width columns, so nothing else moves on the rows that show it.
          if removedNext {
            Badge(tone: .warning, text: "Due for removal")
              .fixedSize()
              .help("Removed by the next backup. It is older than the cleanup age set on the Schedule page.")
          }
          Text(Format.vaults(record.vaults.count))
            .textRole(.meta, color: isHovered ? Palette.fgLight : Palette.fgLighter)
            .lineLimit(1)
            .frame(width: 54, alignment: .trailing)
          Text(Format.bytes(record.bytes))
            .font(Typeface.sans(12))
            .monospacedDigit()
            .foregroundStyle(isHovered ? Palette.fg : Palette.fgLight)
            .lineLimit(1)
            .frame(width: 60, alignment: .trailing)
        }
        .padding(.leading, 14)
        .frame(height: 42)
        .contentShape(.rect)
      }
      .buttonStyle(.plain)
      .pointingHandCursor()
      .accessibilityLabel("Backup from \(record.date), \(Format.vaults(record.vaults.count))")
      .accessibilityHint(expanded ? "Collapse" : "Expand")
      .padding(.trailing, 44)
      // A sibling of the row's button, not in its label: nested buttons don't get their own clicks.
      .overlay(alignment: .trailing) {
        IconButton(systemImage: "trash", label: "Delete backup", action: onDelete)
          .padding(.trailing, 10)
      }
      // Hover darkens the text instead of filling the row, so nothing meets the panel's corners.
      .onHover { isHovered = $0 }
      .motion(Motion.easeOut(0.12), value: isHovered)

      if expanded {
        VStack(spacing: 0) {
          ForEach(record.vaults) { vault in
            HStack(spacing: 10) {
              Text(vault.name).textRole(.bodySmall).lineLimit(1)
              Spacer()
              Text(Format.bytes(vault.bytes))
                .font(Typeface.sans(12))
                .monospacedDigit()
                .foregroundStyle(Palette.fgLighter)
              IconButton(systemImage: "folder", label: "Open \(vault.name) in Finder") {
                Workspace.reveal(vault.path)
              }
            }
            .padding(.leading, 34)
            .padding(.trailing, 10)
            .frame(height: 32)
          }
        }
        // Equal space above and below, so the vaults sit centred under their backup.
        .padding(.top, 2)
        .padding(.bottom, 8)
        .transition(.opacity)
      }
    }
  }
}
