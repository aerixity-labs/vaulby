# macOS distribution

Vaulby ships in two forms:

- **Vaulby.app**, the menu bar app, as a DMG attached to each GitHub release. It contains the
  `vaulby` engine at `Vaulby.app/Contents/Helpers/vaulby`.
- **The `vaulby` CLI**, as tar.gz archives on the same release and through Homebrew:
  `brew install aerixity-labs/tap/vaulby`.

The DMG is arm64 only (Apple silicon). Intel Macs can use the CLI, which is built for both arm64 and
amd64.

## How a release happens

1. release-please keeps a release PR open on `main`. It bumps `.release-please-manifest.json`,
   `CHANGELOG.md` and `MARKETING_VERSION` in `macos/project.yml`.
2. Merging it creates the `vX.Y.Z` tag and the GitHub release.
3. The same workflow (`.github/workflows/release-please.yml`) then runs two jobs:
   - `goreleaser`: builds the CLI for darwin arm64 and amd64, uploads the archives and
     `checksums.txt`, and pushes the cask to `aerixity-labs/homebrew-tap`.
   - `dmg`: builds the Developer ID signed DMG on a macOS runner, notarizes and staples it, and
     uploads `Vaulby-X.Y.Z-arm64.dmg` to the release. It fails when a signing secret is missing.

## How the DMG is built

`.github/actions/dmg/action.yml` holds the steps, shared by CI and the release:

1. `xcodegen` generates the project and `xcodebuild archive` builds the app (Release, arm64). The
   build phase that compiles the engine also signs it, with the identifier
   `com.aerixity.Vaulby.engine`, the hardened runtime and no entitlements: it runs on its own
   under launchd. Xcode then signs the app with the same identity.
2. `create-dmg` packs the app with the background and the Applications link. Keep its icon
   positions matching the label plates in `macos/dmg/background.svg`.
3. With a Developer ID the DMG is signed too. The release then notarizes it with
   `notarytool submit --wait` and staples the ticket.

CI builds an ad-hoc signed DMG for every pull request and keeps it as the `Vaulby-dmg` artifact.
For a local DMG, run the action's two steps from the repository root (`brew install xcodegen
create-dmg` first); create-dmg asks once for permission to control Finder, which lays out the
window. The build number (`CURRENT_PROJECT_VERSION`) is the commit count of `HEAD`.

## Signed and notarized builds

A DMG that opens on other Macs without warnings needs a Developer ID signature and notarization.
That needs:

1. **A paid Apple Developer Program membership** (individual or organization).
2. **A "Developer ID Application" certificate.** Create it in Xcode → Settings → Accounts → Manage
   Certificates → + → Developer ID Application, or at developer.apple.com → Certificates. Its name
   looks like `Developer ID Application: Your Name (TEAMID)`; `security find-identity -v -p codesigning`
   lists it.
3. **An app-specific password** for your Apple ID, from account.apple.com → Sign-In and Security →
   App-Specific Passwords.

The release workflow gets all three from the secrets below.

## Ad-hoc builds (no Developer ID)

CI's pull request DMGs and local builds are ad-hoc signed. It runs on the Mac that built it. On
any other Mac running macOS 15 or later, Gatekeeper blocks the first launch of the downloaded app
("Apple could not verify Vaulby is free of malware").

To open it anyway:

1. Try to open Vaulby once and dismiss the dialog.
2. Open System Settings → Privacy & Security, scroll to Security, click **Open Anyway** next to the
   Vaulby message, and confirm with your password. The button shows for about an hour after the
   blocked launch.

Control-click → Open no longer bypasses Gatekeeper; macOS 15 Sequoia removed it.

Last resort, for a copy you trust:

```sh
xattr -dr com.apple.quarantine /Applications/Vaulby.app
```

To verify: whether launchd-started runs of the engine inside an ad-hoc app get blocked separately
after the app itself was allowed. `xattr -dr` covers both.

The Homebrew cask removes the quarantine attribute from the CLI binary on install, so the CLI runs
without these steps.

## Why the app is not sandboxed and not on the Mac App Store

The App Sandbox would block what Vaulby has to do:

- run the 1Password CLI (`op`), a separate program installed by the user;
- write a launchd agent to `~/Library/LaunchAgents` for scheduled backups;
- write backups to any folder the user chooses, including from scheduled runs with no UI.

Mac App Store apps must be sandboxed, so Vaulby is distributed directly, signed with Developer
ID and notarized. It still uses the hardened runtime.

## Privacy prompts (TCC)

To verify. A backup into iCloud Drive, Documents, Desktop or an external drive may trigger a macOS
access prompt the first time:

- when the backup runs from the app, the prompt should name **Vaulby**;
- when launchd runs the engine on schedule, it may name **vaulby** instead, and with no UI to
  answer it the run may fail with a permission error.

Check both paths on a clean macOS 15 install with a signed build and note the results here.
Granting Vaulby Full Disk Access is a fallback, not the plan.

## GitHub secrets for the release workflow

Set these under Settings → Secrets and variables → Actions. The `dmg` job fails when one of the
signing secrets is missing, and the `goreleaser` job needs the tap token.

| Secret                       | Used for                                                                            |
| ---------------------------- | ----------------------------------------------------------------------------------- |
| `HOMEBREW_TAP_GITHUB_TOKEN`  | GoReleaser pushes the cask to `aerixity-labs/homebrew-tap`.                         |
| `DEVELOPER_ID_P12_BASE64`    | The Developer ID Application certificate and private key, exported as .p12, base64. |
| `DEVELOPER_ID_P12_PASSWORD`  | Password of that .p12.                                                              |
| `DEVELOPER_ID_APPLICATION`   | Identity name, e.g. `Developer ID Application: Your Name (TEAMID)`.                 |
| `APPLE_ID`                   | Apple ID email for notarization.                                                    |
| `APPLE_TEAM_ID`              | 10-character team ID.                                                               |
| `APPLE_APP_PASSWORD`         | App-specific password for that Apple ID.                                            |

Export the .p12 from Keychain Access (My Certificates → right-click the Developer ID Application
certificate → Export), then:

```sh
base64 -i DeveloperID.p12 | pbcopy
```

## Homebrew tap setup

Do once:

1. Create the public repository `aerixity-labs/homebrew-tap` with a README and a `Casks/` directory
   (GoReleaser creates the directory if it is missing).
2. Create a fine-grained personal access token: Resource owner `aerixity-labs`, Repository access → Only
   select repositories → `aerixity-labs/homebrew-tap`, Permissions → Contents: Read and write. Pick an
   expiry and note when to rotate it.
3. Save it as the `HOMEBREW_TAP_GITHUB_TOKEN` secret in `aerixity-labs/vaulby`.

After the next release, `brew install aerixity-labs/tap/vaulby` installs the CLI. The cask prints a
note that the 1Password CLI is needed (`brew install 1password-cli`); it does not install it.

If the app gets its own cask later, give it a different name (for example `vaulby-app`), since
`vaulby` is the CLI.
