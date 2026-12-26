import SwiftUI

struct AccountPage: View {
  @Environment(AppModel.self) private var model

  @State private var check: Verification = .idle
  @State private var savedToken: String?
  @State private var token = ""
  @FocusState private var focused: Bool

  var body: some View {
    VStack(alignment: .leading, spacing: 0) {
      SettingsGroup(title: "1Password CLI", systemImage: "terminal") {
        switch model.opState {
        case .installed(let version):
          InfoRow(label: "Version", value: version ?? "Unknown")
        case .installing(let step):
          HStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(step).textRole(.bodySmall)
          }
        case .missing(let failure):
          Banner(tone: .warning, title: "Not installed", message: "Install it so backups can run.") {
            HStack(spacing: 12) {
              if model.status?.homebrew == true {
                Button("Install with Homebrew") { model.installOp() }
                  .buttonStyle(.pill(.secondary, size: .small))
              }
              ActionLink(title: "Install guide", systemImage: "arrow.up.right") {
                NSWorkspace.shared.open(Links.cliGuide)
              }
            }
          }
          if let failure {
            Banner(tone: .destructive, title: failure.title, message: failure.message)
          }
        }
      }

      SettingsGroup(title: "Service account", systemImage: "key.horizontal") {
        VStack(alignment: .leading, spacing: 6) {
          Text("Token").textRole(.label)
          HStack(spacing: 8) {
            TokenField(token: $token, focused: $focused, isInvalid: isRejected, onSubmit: save)
            if hasTokenChanges {
              Button(check == .verifying ? "Saving…" : "Verify and save", action: save)
                .buttonStyle(.pill(.cta, size: .small))
                .disabled(check == .verifying)
              Button("Revert") {
                token = savedToken ?? ""
                check = .idle
              }
              .buttonStyle(.pill(.ghost, size: .small))
            } else if model.status?.configured == true {
              Button(check == .verifying ? "Checking…" : "Check access") { checkSaved() }
                .buttonStyle(.pill(.secondary, size: .small))
                .disabled(check == .verifying)
            }
          }
          Text("Saved on this Mac in ~/.config/vaulby/config.env, readable only by you. To use another service account, paste its token and save.")
            .textRole(.meta)
            .fixedSize(horizontal: false, vertical: true)
        }
        result(check)
      }
    }
    .task(id: model.status?.configured) { await loadToken() }
    .motion(Motion.easeOut(0.2), value: hasTokenChanges)
  }

  @ViewBuilder
  private func result(_ verification: Verification) -> some View {
    switch verification {
    case .idle, .verifying:
      EmptyView()
    case .failed(let message):
      Banner(tone: .destructive, title: "The token was not accepted", message: message)
    case .verified(let vaults):
      VerifiedVaults(vaults: vaults, spacing: 6)
    }
  }

  private func checkSaved() {
    check = .verifying
    Task {
      do {
        check = .verified(try await model.verifySavedToken())
      } catch {
        check = .failed(error.localizedDescription)
      }
    }
  }

  private var hasTokenChanges: Bool {
    !token.trimmedToken.isEmpty && token.trimmedToken != (savedToken ?? "") && model.status?.configured == true
  }

  private var isRejected: Bool { check.isFailed && hasTokenChanges }

  private func loadToken() async {
    guard model.status?.configured == true else { return }
    savedToken = try? await model.savedToken()
    if token.isEmpty { token = savedToken ?? "" }
  }

  private func save() {
    guard hasTokenChanges else { return }
    let token = token.trimmedToken
    check = .verifying
    Task {
      do {
        let vaults = try await model.replaceToken(token)
        savedToken = token
        self.token = token
        check = .verified(vaults)
      } catch {
        check = .failed(error.localizedDescription)
      }
    }
  }
}
