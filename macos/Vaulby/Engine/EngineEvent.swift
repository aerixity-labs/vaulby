import Foundation

/// One line of the engine's NDJSON output.
nonisolated enum EngineEvent: Equatable, Sendable {
  case start(title: String)
  case task(label: String)
  case step(message: String, details: [String])
  case warning(message: String)
  case failure(EngineFailure)
  case vaults([String])
  case progress(vault: String, done: Int, total: Int)
  case vaultSaved(vault: String, items: Int, dir: String)
  case skipped(lastBackup: String, intervalDays: Int, nextDue: String)
  case done(vaults: Int, items: Int, durationMs: Int)
  case pruned(dates: [String], cutoff: String)
  /// A command's final data, still encoded: decode it with the type you expect.
  case result(Data)
  case unknown(type: String)

  private struct Raw: Decodable {
    var type: String
    var title, label, message, code, vault, dir, lastBackup, nextDue, cutoff: String?
    var details, dates: [String]?
    var vaults: VaultsField?
    var done, total, items, intervalDays, durationMs: Int?
  }

  /// `vaults` is a list of names in the "vaults" event and a count in "done".
  private enum VaultsField: Decodable {
    case names([String])
    case count(Int)

    init(from decoder: any Decoder) throws {
      let container = try decoder.singleValueContainer()
      if let count = try? container.decode(Int.self) {
        self = .count(count)
      } else {
        self = .names(try container.decode([String].self))
      }
    }
  }

  static func decode(line: Data) throws -> EngineEvent {
    let raw = try JSONDecoder().decode(Raw.self, from: line)
    switch raw.type {
    case "start": return .start(title: raw.title ?? "")
    case "task": return .task(label: raw.label ?? "")
    case "step": return .step(message: raw.message ?? "", details: raw.details ?? [])
    case "warning": return .warning(message: raw.message ?? "")
    case "error": return .failure(EngineFailure(code: raw.code.map(EngineFailure.Code.init) ?? .internal, message: raw.message ?? "Unknown error"))
    case "vaults":
      if case .names(let names) = raw.vaults { return .vaults(names) }
      return .vaults([])
    case "progress": return .progress(vault: raw.vault ?? "", done: raw.done ?? 0, total: raw.total ?? 0)
    case "vaultSaved": return .vaultSaved(vault: raw.vault ?? "", items: raw.items ?? 0, dir: raw.dir ?? "")
    case "skipped":
      return .skipped(lastBackup: raw.lastBackup ?? "", intervalDays: raw.intervalDays ?? 0, nextDue: raw.nextDue ?? "")
    case "done":
      var count = 0
      if case .count(let n) = raw.vaults { count = n }
      return .done(vaults: count, items: raw.items ?? 0, durationMs: raw.durationMs ?? 0)
    case "pruned": return .pruned(dates: raw.dates ?? [], cutoff: raw.cutoff ?? "")
    case "result": return .result(line)
    default: return .unknown(type: raw.type)
    }
  }
}

nonisolated enum EngineJSON {
  /// Go writes RFC 3339 times with optional fractional seconds.
  static func decoder() -> JSONDecoder {
    let decoder = JSONDecoder()
    decoder.dateDecodingStrategy = .custom { decoder in
      let text = try decoder.singleValueContainer().decode(String.self)
      if let date = parseDate(text) { return date }
      throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "Bad date \(text)"))
    }
    return decoder
  }

  static func parseDate(_ text: String) -> Date? {
    let fractional = Date.ISO8601FormatStyle(includingFractionalSeconds: true)
    if let date = try? fractional.parse(text) { return date }
    return try? Date.ISO8601FormatStyle().parse(text)
  }

  private struct Envelope<T: Decodable>: Decodable {
    var data: T
  }

  /// Decodes the `data` of a `{"type":"result","data":…}` line.
  static func result<T: Decodable>(_ type: T.Type, from line: Data) throws -> T {
    try decoder().decode(Envelope<T>.self, from: line).data
  }
}
