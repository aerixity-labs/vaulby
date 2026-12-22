import Foundation

/// Watches a directory and calls `onChange` (debounced) when its entries
/// change. last-run.json is replaced by rename, which is a directory write.
final class DirectoryWatcher {
  private var source: (any DispatchSourceFileSystemObject)?
  private var debounce: Task<Void, Never>?
  private let onChange: @MainActor () -> Void

  init(onChange: @escaping @MainActor () -> Void) {
    self.onChange = onChange
  }

  /// Starts watching `url`. Does nothing when it does not exist yet.
  func watch(_ url: URL) {
    stop()
    let descriptor = open(url.path, O_EVTONLY)
    guard descriptor >= 0 else { return }
    let source = DispatchSource.makeFileSystemObjectSource(
      fileDescriptor: descriptor, eventMask: [.write, .rename, .delete], queue: .main)
    source.setEventHandler { [weak self, unowned source] in
      let moved = !source.data.isDisjoint(with: [.rename, .delete])
      MainActor.assumeIsolated { self?.changed(moved: moved) }
    }
    source.setCancelHandler { close(descriptor) }
    source.resume()
    self.source = source
  }

  var isWatching: Bool { source != nil }

  private func stop() {
    source?.cancel()
    source = nil
  }

  private func changed(moved: Bool) {
    // The descriptor follows the moved or deleted folder; stop so the next watch() opens the path again.
    if moved { stop() }
    debounce?.cancel()
    debounce = Task { [onChange] in
      try? await Task.sleep(for: .milliseconds(300))
      guard !Task.isCancelled else { return }
      onChange()
    }
  }
}
