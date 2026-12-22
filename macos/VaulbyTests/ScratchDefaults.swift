import Foundation

/// A throwaway defaults domain for one test.
struct ScratchDefaults {
  /// An absolute path keeps the plist out of ~/Library/Preferences, where cfprefsd
  /// writes an empty one back after a removal.
  let name = FileManager.default.temporaryDirectory.appending(path: "VaulbyTests-\(UUID().uuidString)").path
  let defaults: UserDefaults

  init() {
    defaults = UserDefaults(suiteName: name)!
  }

  func remove() {
    defaults.removePersistentDomain(forName: name)
    // The file may never have been written; nothing to clean up then.
    try? FileManager.default.removeItem(atPath: name + ".plist")
  }
}
