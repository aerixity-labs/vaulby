import Foundation
import Testing

@testable import Vaulby

struct SetupStateTests {
  private struct Rejected: Error {}

  @Test func `a token edited during the check drops the answer`() async {
    for succeeds in [true, false] {
      let state = SetupState()
      state.token = "ops_first"
      await state.verifyToken { _ in
        state.token = "ops_second"
        if succeeds { return [Vault(id: "1", name: "Work")] }
        throw Rejected()
      }
      #expect(state.verification == .idle)
    }
  }

  @Test func `checks the trimmed token`() async {
    let state = SetupState()
    state.token = "  ops_token\n"
    var checked: String?
    await state.verifyToken { token in
      checked = token
      return []
    }
    #expect(checked == "ops_token")
    #expect(state.verification == .verified([]))
  }

  @Test func `running setup again starts from the current choices`() {
    let configured = TestStatus.make()
    let again = SetupState()
    again.seed(from: configured, notificationsEnabled: true, loginItemEnabled: false)
    #expect(again.notifyOnFailure)
    #expect(!again.openAtLogin)
    #expect(again.keepSavedToken)

    let first = SetupState()
    first.seed(from: TestStatus.make { $0.configured = false }, notificationsEnabled: false, loginItemEnabled: false)
    #expect(first.openAtLogin)
    #expect(!first.notifyOnFailure)
  }
}

struct ScheduleDraftTests {
  @Test func `starts from the saved settings`() {
    let status = TestStatus.make { $0.retention = .default }
    let draft = ScheduleDraft(status)
    #expect(draft.path == status.backupRoot)
    #expect(draft.schedule == status.schedule)
    #expect(draft.retention == .default)
  }

  @Test func `an install without a saved schedule starts from the default`() {
    #expect(ScheduleDraft(TestStatus.make { $0.schedule = nil }).schedule == .default)
  }

  @Test func `any edit is a change`() {
    let status = TestStatus.make()
    var draft = ScheduleDraft(status)
    #expect(draft == ScheduleDraft(status))
    draft.schedule.hour = 4
    #expect(draft != ScheduleDraft(status))
  }
}
