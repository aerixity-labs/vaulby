import SwiftUI

/// The service account token, hidden until the eye button shows it.
struct TokenField: View {
  @Binding var token: String
  var focused: FocusState<Bool>.Binding
  var isInvalid: Bool
  let onSubmit: () -> Void

  @State private var revealed = false

  var body: some View {
    FieldBox(isFocused: focused.wrappedValue, isInvalid: isInvalid) {
      HStack(spacing: 4) {
        Group {
          if revealed {
            TextField("ops_…", text: $token)
          } else {
            SecureField("ops_…", text: $token)
          }
        }
        .accessibilityLabel("Service account token")
        .focused(focused)
        .onSubmit(onSubmit)
        IconButton(
          systemImage: revealed ? "eye.slash" : "eye", label: revealed ? "Hide token" : "Show token"
        ) { revealed.toggle() }
        .padding(.trailing, -6)
      }
    }
  }
}

/// The vaults a verified token can read, as a count and wrapping chips.
struct VerifiedVaults: View {
  let vaults: [Vault]
  let spacing: CGFloat

  var body: some View {
    VStack(alignment: .leading, spacing: spacing) {
      Label("Access to \(Format.vaults(vaults.count))", systemImage: "checkmark.circle.fill")
        .font(Typeface.sans(12.5, .medium))
        .foregroundStyle(Palette.success)
      FlowChips(names: vaults.map(\.name))
    }
  }
}

/// Checking a service account token with 1Password.
enum Verification: Equatable {
  case idle
  case verifying
  case verified([Vault])
  case failed(String)

  var vaults: [Vault]? {
    if case .verified(let vaults) = self { return vaults }
    return nil
  }

  var isFailed: Bool {
    if case .failed = self { return true }
    return false
  }
}

nonisolated extension String {
  /// A pasted token without the whitespace and line breaks around it.
  var trimmedToken: String { trimmingCharacters(in: .whitespacesAndNewlines) }
}
