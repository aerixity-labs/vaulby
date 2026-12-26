import SwiftUI

struct SetupView: View {
  @Environment(AppModel.self) private var model
  @Environment(WindowCoordinator.self) private var windows
  @Environment(\.accessibilityReduceMotion) private var reduceMotion

  let state: SetupState

  var body: some View {
    HStack(spacing: 0) {
      sidebar
      VerticalHairline()
      VStack(spacing: 0) {
        ZStack(alignment: .topLeading) {
          page
            .id(state.finished == nil ? state.step.rawValue : -1)
            .transition(reduceMotion ? .opacity : AnyTransition.step(forward: state.movingForward))
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .clipped()

        if state.finished == nil {
          Hairline()
          navigation.padding(.horizontal, 32).padding(.vertical, 14)
        }
      }
    }
    .background(Palette.bg)
    .motion(Motion.content, value: state.step)
    .motion(Motion.content, value: state.finished)
    .onAppear { seed(model.status) }
    .onChange(of: model.status) { _, status in seed(status) }
  }

  private var sidebar: some View {
    VStack(alignment: .leading, spacing: 0) {
      SidebarBrand(subtitle: "Setup")

      VStack(alignment: .leading, spacing: 2) {
        ForEach(SetupStep.allCases, id: \.self) { step in
          let isCurrent = step == state.step && state.finished == nil
          let isDone = step < state.step || state.finished != nil
          // Only finished steps are links back.
          SidebarRow(isSelected: isCurrent, isEnabled: step < state.step && state.finished == nil) {
            state.go(to: step)
          } leading: { _ in
            if isDone {
              Image(systemName: "checkmark")
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(Palette.success)
                .frame(width: 22, height: 22)
                .background(Palette.successSubtle, in: .circle)
                .transition(.scale.combined(with: .opacity))
            } else {
              NumberTile(number: step.rawValue + 1, isActive: isCurrent)
            }
          } label: {
            // Steps still ahead read quieter than finished ones.
            if isCurrent || isDone {
              Text(step.title)
            } else {
              Text(step.title).foregroundStyle(Palette.fgLighter)
            }
          }
        }
      }
      Spacer()
    }
    .sidebarChrome()
  }

  @ViewBuilder
  private var page: some View {
    Group {
      if let result = state.finished {
        DoneStep(result: result) { windows.endSetup() }
      } else {
        switch state.step {
        case .welcome: WelcomeStep()
        case .cli: CLIStep()
        case .token: TokenStep(state: state)
        case .destination: DestinationStep(state: state)
        case .schedule: ScheduleStep(state: state)
        case .notifications: NotificationsStep(state: state)
        case .review: ReviewStep(state: state)
        }
      }
    }
    .padding(.horizontal, 32)
    .padding(.top, 20)
    .padding(.bottom, 20)
    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
  }

  private var navigation: some View {
    HStack(spacing: 10) {
      if state.step != .welcome {
        Button("Back") { state.back() }
          .buttonStyle(.pill(.ghost))
          .keyboardShortcut(.cancelAction)
      } else if model.status?.configured == true {
        Button("Cancel") { windows.endSetup() }
          .buttonStyle(.pill(.ghost))
          .keyboardShortcut(.cancelAction)
      }
      Spacer()
      if state.step == .review {
        Button(state.applyState == .applying ? "Saving…" : "Save and turn on") { apply() }
          .buttonStyle(.pill(.cta, size: .large))
          .keyboardShortcut(.defaultAction)
          .disabled(state.applyState == .applying)
      } else {
        Button(state.step == .welcome ? "Get started" : "Continue") { state.advance() }
          .buttonStyle(.pill(.cta, size: .large))
          .keyboardShortcut(.defaultAction)
          .disabled(!state.canContinue)
      }
    }
  }

  private func seed(_ status: EngineStatus?) {
    state.seed(from: status, notificationsEnabled: model.preferences.notificationsEnabled)
  }

  private func apply() {
    state.applyState = .applying
    Task {
      do {
        state.applyState = .finished(try await model.completeSetup(state))
      } catch {
        state.applyState = .failed(EngineFailure(error))
      }
    }
  }
}
