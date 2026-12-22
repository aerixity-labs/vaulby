/// The 1Password CLI the app runs, and its Homebrew install.
enum OpState: Equatable {
  case installed(version: String?)
  case installing(step: String)
  /// `failure` is why the last install attempt failed.
  case missing(failure: EngineFailure?)
}
