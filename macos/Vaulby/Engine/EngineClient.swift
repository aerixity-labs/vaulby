import Foundation
import OSLog

/// Runs the bundled `vaulby` engine and streams its NDJSON events. The app never touches
/// 1Password, launchd or backup files itself, so it and the CLI behave identically.
nonisolated struct EngineClient: Sendable {
  typealias Events = @Sendable (_ arguments: [String], _ input: Data?) -> AsyncThrowingStream<EngineEvent, any Error>

  let executableURL: URL
  private let stream: Events

  private static let log = Logger.app("engine")

  init(executableURL: URL) {
    self.executableURL = executableURL
    stream = { arguments, input in Self.process(executableURL, arguments, input: input) }
  }

  /// A client whose commands answer with `events` instead of running the engine, for tests.
  init(executableURL: URL, events: @escaping Events) {
    self.executableURL = executableURL
    stream = events
  }

  /// The engine in `Contents/Helpers`: in `Contents/MacOS`, "vaulby" would be the app's
  /// own "Vaulby" executable on a case-insensitive disk.
  static func bundled() -> EngineClient? {
    let url = Bundle.main.bundleURL.appending(path: "Contents/Helpers/vaulby")
    guard FileManager.default.isExecutableFile(atPath: url.path) else { return nil }
    return EngineClient(executableURL: url)
  }

  /// Streams one command's events. `input` goes to stdin, so secrets never travel in
  /// arguments. Cancelling the consuming task sends SIGTERM, which the engine stops cleanly on.
  func events(_ arguments: [String], input: Data? = nil) -> AsyncThrowingStream<EngineEvent, any Error> {
    stream(arguments, input)
  }

  private static func process(
    _ executableURL: URL, _ arguments: [String], input: Data?
  ) -> AsyncThrowingStream<EngineEvent, any Error> {
    AsyncThrowingStream { continuation in
      let handle = ProcessHandle()
      let worker = Task {
        do {
          try await run(executableURL, arguments, input: input, handle: handle) { continuation.yield($0) }
          continuation.finish()
        } catch {
          continuation.finish(throwing: error)
        }
      }
      continuation.onTermination = { _ in
        worker.cancel()
        handle.terminate()
      }
    }
  }

  /// Runs a command and decodes its final `result` event.
  func result<T: Decodable & Sendable>(_ type: T.Type, _ arguments: [String], input: Data? = nil) async throws -> T {
    var line: Data?
    for try await event in events(arguments, input: input) {
      if case .result(let data) = event { line = data }
    }
    // A cancelled stream ends quietly; that is not a missing result.
    try Task.checkCancellation()
    guard let line else {
      throw EngineFailure(code: .internal, message: "The engine returned no result for \(arguments.first ?? "")")
    }
    return try EngineJSON.result(type, from: line)
  }

  @concurrent
  private static func run(
    _ executableURL: URL, _ arguments: [String], input: Data?, handle: ProcessHandle, yield: @Sendable (EngineEvent) -> Void
  ) async throws {
    let process = Process()
    process.executableURL = executableURL
    process.arguments = arguments + ["--json"]

    // Apps start with launchd's minimal PATH; `op` and `brew` live in Homebrew's prefixes.
    var environment = ProcessInfo.processInfo.environment
    environment["PATH"] = "/opt/homebrew/bin:/usr/local/bin:" + (environment["PATH"] ?? "/usr/bin:/bin")
    process.environment = environment

    let stdout = Pipe()
    let stderr = Pipe()
    let stdin = Pipe()
    process.standardOutput = stdout
    process.standardError = stderr
    process.standardInput = stdin

    let exit = AsyncStream<Int32> { continuation in
      process.terminationHandler = { finished in
        continuation.yield(finished.terminationStatus)
        continuation.finish()
      }
    }

    do {
      try process.run()
    } catch {
      throw EngineFailure.launch(error)
    }
    handle.set(process)

    try? stdin.fileHandleForWriting.write(contentsOf: input ?? Data())
    try? stdin.fileHandleForWriting.close()

    // Drain stderr alongside stdout so a chatty engine can never fill the pipe and stall.
    async let errorOutput = readAll(stderr.fileHandleForReading)

    var failure: EngineFailure?
    for try await line in stdout.fileHandleForReading.bytes.lines {
      guard let data = line.data(using: .utf8), !data.isEmpty else { continue }
      do {
        let event = try EngineEvent.decode(line: data)
        if case .failure(let reported) = event { failure = reported }
        yield(event)
      } catch {
        log.error("Unreadable engine line: \(line, privacy: .private)")
      }
    }

    var status: Int32 = 0
    for await code in exit { status = code }
    let stderrText = await errorOutput

    try Task.checkCancellation()
    guard status == 0 else {
      if let failure { throw failure }
      throw EngineFailure(code: .internal, message: stderrText.isEmpty ? "The engine exited with status \(status)" : stderrText)
    }
  }

  // A second FileHandle.bytes reader would hold stdout's events back until the engine
  // exits, so stderr gets a plain blocking read on its own queue.
  private static func readAll(_ handle: FileHandle) async -> String {
    let data = await withCheckedContinuation { continuation in
      DispatchQueue.global().async { continuation.resume(returning: handle.readDataToEndOfFile()) }
    }
    return String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
  }
}

/// Holds a running process so cancellation can stop it from any thread. `terminate()`
/// is thread-safe; the lock guards the reference.
nonisolated final class ProcessHandle: @unchecked Sendable {
  private let lock = NSLock()
  private var process: Process?
  private var terminated = false

  func set(_ process: Process) {
    lock.withLock {
      self.process = process
      if terminated, process.isRunning { process.terminate() }
    }
  }

  func terminate() {
    lock.withLock {
      terminated = true
      if let process, process.isRunning { process.terminate() }
    }
  }
}
