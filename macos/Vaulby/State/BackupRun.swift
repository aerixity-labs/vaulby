import Foundation

/// A vault's progress during a backup.
struct VaultProgress: Identifiable, Equatable {
  var name: String
  var done = 0
  var total = 0
  var saved = false
  var dir: String?

  var id: String { name }

  var fraction: Double {
    if saved { return 1 }
    return total > 0 ? Double(done) / Double(total) : 0
  }
}

/// A backup the app started.
struct BackupRun: Equatable {
  var phase = "Starting…"
  var vaults: [VaultProgress] = []
  var durationMs: Int?
  /// Dates of old backups removed after this run.
  var removed: [String] = []

  var totalItems: Int { vaults.reduce(0) { $0 + $1.total } }
  var fraction: Double {
    guard !vaults.isEmpty else { return 0 }
    return vaults.reduce(0) { $0 + $1.fraction } / Double(vaults.count)
  }

  /// One tick of the progress strip: the index of its vault, nil before the vault list arrives.
  struct Tick: Equatable {
    var vault: Int?
    var filled: Bool
  }

  /// About `count` ticks shared between the vaults by their items, each filled as far as its vault has got.
  func ticks(_ count: Int) -> [Tick] {
    guard !vaults.isEmpty else { return Array(repeating: Tick(vault: nil, filled: false), count: count) }
    let weights = vaults.map { max($0.total, 1) }
    let sum = weights.reduce(0, +)
    var result: [Tick] = []
    for (index, vault) in vaults.enumerated() {
      let share = max(1, Int((Double(weights[index]) / Double(sum) * Double(count)).rounded()))
      let filled = Int((vault.fraction * Double(share)).rounded())
      result += (0..<share).map { Tick(vault: index, filled: $0 < filled) }
    }
    return result
  }

  /// Folds one event of the engine's `backup` stream into the run.
  mutating func apply(_ event: EngineEvent) {
    switch event {
    case .task(let label): phase = label
    case .step(let message, _): phase = message
    case .vaults(let names):
      vaults = names.map { VaultProgress(name: $0) }
      phase = names.isEmpty ? "No vaults to back up" : "Fetching items…"
    case .progress(let vault, let done, let total):
      update(vault) {
        $0.done = done
        $0.total = total
      }
    case .vaultSaved(let vault, let items, let dir):
      update(vault) {
        $0.saved = true
        $0.done = items
        $0.total = items
        $0.dir = dir
      }
    case .done(_, _, let durationMs):
      self.durationMs = durationMs
      phase = "Backup complete"
    case .pruned(let dates, _):
      removed = dates
    default: break
    }
  }

  private mutating func update(_ vault: String, _ change: (inout VaultProgress) -> Void) {
    if let index = vaults.firstIndex(where: { $0.name == vault }) {
      change(&vaults[index])
    } else {
      var progress = VaultProgress(name: vault)
      change(&progress)
      vaults.append(progress)
    }
  }
}

enum BackupActivity: Equatable {
  case idle
  case running(BackupRun)
  case succeeded(BackupRun)
  case failed(EngineFailure)

  var isRunning: Bool {
    if case .running = self { return true }
    return false
  }
}
