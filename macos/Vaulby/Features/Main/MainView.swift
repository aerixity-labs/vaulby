import SwiftUI

/// A page of the main window's sidebar.
enum Page: String, CaseIterable, Hashable {
  case backups, schedule, account, general, about

  var title: String { rawValue.capitalized }

  var systemImage: String {
    switch self {
    case .backups: "archivebox"
    case .schedule: "calendar"
    case .account: "key.horizontal"
    case .general: "gearshape"
    case .about: "info.circle"
    }
  }
}

/// The app's one window: a sidebar of pages, or setup while it runs.
struct MainView: View {
  @Environment(WindowCoordinator.self) private var windows

  var body: some View {
    Group {
      if let setup = windows.setup {
        SetupView(state: setup)
          .transition(.opacity)
      } else {
        HStack(spacing: 0) {
          Sidebar()
          VerticalHairline()
          PageView(page: windows.page)
            .id(windows.page)
            .transition(.opacity)
        }
        .transition(.opacity)
      }
    }
    .motion(Motion.easeOut(0.2), value: windows.page)
    .motion(Motion.easeOut(0.2), value: windows.setup == nil)
  }
}

struct Sidebar: View {
  @Environment(WindowCoordinator.self) private var windows
  @Environment(AppModel.self) private var model

  var body: some View {
    VStack(alignment: .leading, spacing: 2) {
      SidebarBrand(subtitle: "1Password backups")
      ForEach(Page.allCases, id: \.self) { page in
        row(page)
      }
      Spacer()
    }
    .sidebarChrome()
  }

  private func row(_ page: Page) -> some View {
    let isSelected = windows.page == page
    return SidebarRow(isSelected: isSelected) {
      windows.page = page
    } leading: { isHighlighted in
      Image(systemName: page.systemImage)
        .font(.system(size: 14, weight: .regular))
        .foregroundStyle(isHighlighted ? Palette.fg : Palette.fgLighter)
    } label: {
      Text(page.title)
    }
  }
}

/// A page's title and its content, scrolling.
private struct PageView: View {
  let page: Page

  var body: some View {
    ScrollView {
      VStack(alignment: .leading, spacing: 0) {
        Text(page.title)
          .textRole(.title)
          .accessibilityAddTraits(.isHeader)
          .padding(.bottom, 20)
        switch page {
        case .backups: BackupsPage()
        case .schedule: SchedulePage()
        case .account: AccountPage()
        case .general: GeneralPage()
        case .about: AboutPage()
        }
      }
      .padding(.horizontal, 32)
      .padding(.top, 20)
      .padding(.bottom, 28)
      .frame(maxWidth: .infinity, alignment: .topLeading)
    }
    .scrollBounceBehavior(.basedOnSize)
  }
}
