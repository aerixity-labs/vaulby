import SwiftUI

/// A step's heading block: an accent heading and a short lead.
private struct StepHeader: View {
  let title: String
  var lead: String?

  var body: some View {
    VStack(alignment: .leading, spacing: 8) {
      Text(title)
        .textRole(.display)
        .accessibilityAddTraits(.isHeader)
      if let lead {
        Text(lead)
          .textRole(.lead)
          .fixedSize(horizontal: false, vertical: true)
          .frame(maxWidth: 440, alignment: .leading)
      }
    }
    .padding(.bottom, 20)
  }
}

private struct Point: View {
  let systemImage: String
  let title: String
  let text: String

  var body: some View {
    HStack(alignment: .top, spacing: 12) {
      IconTile(systemImage: systemImage)
      VStack(alignment: .leading, spacing: 2) {
        Text(title).textRole(.label)
        Text(text).textRole(.bodySmall).fixedSize(horizontal: false, vertical: true)
      }
    }
  }
}

// MARK: - Welcome

struct WelcomeStep: View {
  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Back up your vaults locally.",
        lead: "Vaulby saves a copy of your 1Password vaults to a folder you choose, on a schedule you set.")
      VStack(alignment: .leading, spacing: 16) {
        Point(
          systemImage: "laptopcomputer", title: "Runs on this Mac",
          text: "No account or server. Vaulby talks only to 1Password, through the 1Password CLI.")
        Point(
          systemImage: "doc.text", title: "Plain files",
          text: "Each backup is a dated folder with backup.json and backup.csv for every vault.")
        Point(
          systemImage: "lock", title: "Readable only by you",
          text: "Backups and your token are saved so that only your user account can read them.")
      }
      Spacer()
      Banner(
        tone: .warning, title: "Backups contain your passwords in plain text",
        message: "Choose a folder only you can access, such as your iCloud Drive or an encrypted disk.")
    }
  }
}

// MARK: - 1Password CLI

struct CLIStep: View {
  @Environment(AppModel.self) private var model

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Install the 1Password CLI.",
        lead: "Vaulby reads your vaults with op, 1Password's command-line tool.")

      switch model.opState {
      case .installed(let version):
        Banner(tone: .success, title: "1Password CLI is installed", message: version.map { "Version \($0)" })
          .transition(AnyTransition.arrive)
      case .installing(let step):
        Card(title: "1Password CLI", systemImage: "terminal") {
          HStack(spacing: 10) {
            ProgressView().controlSize(.small)
            Text(step).textRole(.body).lineLimit(1)
          }
        }
        .transition(AnyTransition.arrive)
      case .missing(let failure):
        Card(title: "1Password CLI", systemImage: "terminal") {
          VStack(alignment: .leading, spacing: 14) {
            if let failure {
              Banner(tone: .destructive, title: failure.title, message: failure.message)
            }
            if model.status?.homebrew == true {
              Button {
                model.installOp()
              } label: {
                Label("Install with Homebrew", systemImage: "shippingbox")
              }
              .buttonStyle(.pill(.cta))
              Text("Runs brew install 1password-cli.").textRole(.meta)
            } else {
              Text("Install the 1Password CLI, then come back to this step.").textRole(.body)
            }
            HStack(spacing: 16) {
              ActionLink(title: "Install guide", systemImage: "arrow.up.right") {
                NSWorkspace.shared.open(Links.cliGuide)
              }
              ActionLink(title: "Check again", systemImage: "arrow.clockwise") { model.requestRefresh() }
            }
          }
        }
        .transition(AnyTransition.arrive)
      }
      Spacer()
      Text("You can skip this and install it later from the Account page.").textRole(.meta)
    }
  }
}

// MARK: - Token

struct TokenStep: View {
  @Bindable var state: SetupState
  @Environment(AppModel.self) private var model
  @FocusState private var focused: Bool

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Connect a service account.",
        lead: "Vaulby reads only the vaults you grant to the service account. It never sees your 1Password password.")

      if state.keepSavedToken {
        Card(title: "Service account", systemImage: "key.horizontal") {
          SettingRow(title: "Using the saved token", detail: "Stored in ~/.config/vaulby, readable only by you.") {
            Button("Replace token") {
              state.keepSavedToken = false
              focused = true
            }
            .buttonStyle(.pill(.secondary, size: .small))
          }
        }
      } else {
        Card(title: "Service account", systemImage: "key.horizontal") {
          VStack(alignment: .leading, spacing: 10) {
            Text("Token").textRole(.label)
            HStack(spacing: 8) {
              TokenField(token: $state.token, focused: $focused, isInvalid: state.verification.isFailed, onSubmit: verify)
              Button(state.verification == .verifying ? "Checking…" : "Verify", action: verify)
                .buttonStyle(.pill(.secondary))
                .disabled(state.token.trimmedToken.isEmpty || state.verification == .verifying)
            }
            verificationResult
          }
        }
        .onAppear { focused = true }
      }

      Spacer()
      ActionLink(title: "How to create a service account", systemImage: "arrow.up.right") {
        NSWorkspace.shared.open(Links.serviceAccountGuide)
      }
    }
  }

  @ViewBuilder
  private var verificationResult: some View {
    switch state.verification {
    case .idle, .verifying:
      Text("The token is checked with 1Password before it is saved.").textRole(.meta)
    case .failed(let message):
      Banner(tone: .destructive, title: "The token was not accepted", message: message)
        .transition(AnyTransition.arrive)
    case .verified(let vaults):
      VerifiedVaults(vaults: vaults, spacing: 8)
        .transition(AnyTransition.arrive)
    }
  }

  private func verify() {
    Task { await state.verifyToken(with: model.verify(token:)) }
  }
}

// MARK: - Destination

struct DestinationStep: View {
  @Bindable var state: SetupState

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Choose where backups are saved.",
        lead: "Each backup adds a dated folder. Older backups are kept.")
      Card(title: "Destination", systemImage: "folder", padding: 0) {
        DestinationChooser(path: $state.backupPath, defaultPath: state.defaultPath)
      }
      Spacer()
      Text(
        "macOS may ask Vaulby for access to this folder. Allow it so scheduled backups can save there."
      )
      .textRole(.meta)
      .fixedSize(horizontal: false, vertical: true)
    }
  }
}

// MARK: - Schedule

struct ScheduleStep: View {
  @Bindable var state: SetupState
  @Environment(AppModel.self) private var model

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(title: "Choose when backups run.")
      Card(title: "Frequency", systemImage: "calendar") {
        ScheduleEditor(schedule: $state.schedule, lastBackup: model.lastBackupDate)
      }
      Spacer()
    }
  }
}

// MARK: - Notifications

struct NotificationsStep: View {
  @Bindable var state: SetupState
  @State private var denied = false

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Choose notifications and startup.",
        lead: "Vaulby runs from the menu bar and can notify you after scheduled backups.")
      VStack(alignment: .leading, spacing: 16) {
        Card(title: "Notifications", systemImage: "bell") {
          NotifyOnFailureToggle(isOn: $state.notifyOnFailure, denied: $denied)
        }
        Card(title: "Startup", systemImage: "power") {
          OpenAtLoginToggle(isOn: $state.openAtLogin)
        }
      }
      if denied {
        NotificationsDeniedBanner()
          .padding(.top, 12)
          .transition(AnyTransition.arrive)
      }
      Spacer()
    }
  }
}

// MARK: - Review

struct ReviewStep: View {
  let state: SetupState

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      StepHeader(
        title: "Review and save.",
        lead: "Vaulby saves these settings and turns on the schedule. You can change them later on the Schedule and Account pages.")
      Card(title: "Summary", systemImage: "checklist") {
        VStack(alignment: .leading, spacing: 10) {
          InfoRow(
            label: "Account",
            value: state.keepSavedToken ? "Saved token" : "New token",
            detail: state.verification.vaults.map { "Access to \(Format.vaults($0.count))" })
          Hairline()
          InfoRow(
            label: "Saved to", value: Format.locationName(state.backupPath),
            detail: Format.subpath(state.backupPath))
          Hairline()
          InfoRow(label: "Schedule", value: ScheduleMath.describe(state.schedule))
        }
      }
      if case .failed(let error) = state.applyState {
        Banner(tone: .destructive, title: error.title, message: error.message)
          .padding(.top, 12)
          .transition(AnyTransition.arrive)
      }
      Spacer()
    }
  }
}

// MARK: - Done

struct DoneStep: View {
  let result: ConfigureResult
  let close: () -> Void
  @Environment(AppModel.self) private var model

  var body: some View {
    VStack(spacing: 14) {
      Spacer()
      IconTile(systemImage: "checkmark", tone: .success, size: 44)
      (Text("Setup ") + Text("complete").font(Typeface.serifItalic(25)) + Text("."))
        .textRole(.display)
        .multilineTextAlignment(.center)
        .padding(.top, 4)
      Text(nextBackup)
        .textRole(.lead)
        .multilineTextAlignment(.center)
        .frame(maxWidth: 380)
      HStack(spacing: 10) {
        Button("Not now") { close() }
          .buttonStyle(.pill(.ghost, size: .large))
        Button("Back up now") {
          model.startBackup()
          close()
        }
        .buttonStyle(.pill(.cta, size: .large))
        .keyboardShortcut(.defaultAction)
      }
      .padding(.top, 6)
      Text("Progress shows in the menu bar.").textRole(.meta)
      Spacer()
    }
    .frame(maxWidth: .infinity)
    .transition(AnyTransition.arrive)
  }

  private var nextBackup: String {
    guard let date = model.nextBackup else { return result.schedule + "." }
    return "Next backup: \(Format.day(date)) at \(Format.time(date))."
  }
}
