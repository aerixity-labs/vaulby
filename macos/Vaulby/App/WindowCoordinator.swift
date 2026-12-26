import AppKit
import SwiftUI

/// Owns the app's one window and closes the popover when an action leaves it. In an
/// LSUIElement app SwiftUI's Window scenes open behind other apps; a plain NSWindow doesn't.
@Observable
final class WindowCoordinator: NSObject, NSWindowDelegate {
  var page: Page = .backups
  /// Set while setup runs in the window; it replaces the sidebar.
  private(set) var setup: SetupState?

  @ObservationIgnored private let model: AppModel
  @ObservationIgnored private var window: NSWindow?
  @ObservationIgnored weak var popover: NSWindow?
  @ObservationIgnored var dismissPopover: () -> Void = {}

  init(model: AppModel) {
    self.model = model
  }

  /// Opens the window on a page. A setup in progress stays on screen, and an
  /// install that isn't set up yet opens setup instead.
  func show(_ page: Page) {
    self.page = page
    if setup == nil, model.status?.configured == false { setup = SetupState() }
    present()
  }

  func showSetup() {
    if setup == nil { setup = SetupState() }
    present()
  }

  /// Leaves setup, finished or cancelled, for the Backups page.
  func endSetup() {
    setup = nil
    page = .backups
  }

  /// Closes the popover, then runs `action`: for every popover action that opens
  /// a window, Finder, the log or a web page.
  func leavePopover(then action: @escaping () -> Void) {
    dismissPopover()
    // SwiftUI's dismiss has not always closed MenuBarExtra panels; close it directly if it is still up.
    DispatchQueue.main.async { [weak self] in
      if let popover = self?.popover, popover.isVisible { popover.close() }
      action()
    }
  }

  func windowWillClose(_ notification: Notification) {
    // A half-finished setup is not kept; it starts over next time.
    setup = nil
  }

  #if DEBUG
    /// Puts the window into setup with a prepared state, for previews and snapshots.
    func preview(setup state: SetupState?) {
      setup = state
    }
  #endif

  private func present() {
    let window = window ?? makeWindow()
    self.window = window
    if !window.isVisible { window.center() }
    NSApp.activate()
    window.makeKeyAndOrderFront(nil)
  }

  private func makeWindow() -> NSWindow {
    let size = NSSize(width: 780, height: 580)
    let root = MainView()
      .environment(model)
      .environment(model.preferences)
      .environment(self)
      .frame(minWidth: size.width, minHeight: size.height)
      .background(Palette.bg)

    let window = NSWindow(
      contentRect: NSRect(origin: .zero, size: size),
      styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
      backing: .buffered, defer: false)
    window.title = "Vaulby"
    window.titleVisibility = .hidden
    window.titlebarAppearsTransparent = true
    window.isReleasedWhenClosed = false
    window.delegate = self
    window.contentViewController = NSHostingController(rootView: root)
    window.setContentSize(size)
    window.setFrameAutosaveName("Main")
    return window
  }
}

extension View {
  /// Hands the popover's window and dismiss action to the coordinator.
  func popoverHook(_ windows: WindowCoordinator) -> some View {
    modifier(PopoverHook(windows: windows))
  }
}

private struct PopoverHook: ViewModifier {
  let windows: WindowCoordinator
  @Environment(\.dismiss) private var dismiss

  func body(content: Content) -> some View {
    content
      .background(WindowReader { windows.popover = $0 })
      .onAppear { windows.dismissPopover = { dismiss() } }
  }
}

private struct WindowReader: NSViewRepresentable {
  let onWindow: (NSWindow?) -> Void

  func makeNSView(context: Context) -> NSView { ReaderView(onWindow: onWindow) }
  func updateNSView(_ view: NSView, context: Context) {}

  private final class ReaderView: NSView {
    let onWindow: (NSWindow?) -> Void

    init(onWindow: @escaping (NSWindow?) -> Void) {
      self.onWindow = onWindow
      super.init(frame: .zero)
    }

    required init?(coder: NSCoder) { nil }

    override func viewDidMoveToWindow() {
      super.viewDidMoveToWindow()
      onWindow(window)
    }
  }
}
