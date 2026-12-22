#!/usr/bin/env bash
# Builds, signs and packs Vaulby.app into dist/Vaulby-<version>-arm64.dmg, notarized
# when credentials are set. Environment variables: docs/macos-distribution.md.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

APP_NAME="Vaulby"
SCHEME="Vaulby"
ENGINE_NAME="vaulby"
SPEC="macos/project.yml"
PROJECT="macos/Vaulby.xcodeproj"
ENTITLEMENTS="macos/Vaulby/Vaulby.entitlements"
DMG_ASSETS="macos/dmg"
BUILD_DIR="macos/build"
OUT_DIR="dist"

log() { printf '==> %s\n' "$*"; }
fail() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

require() {
	local tool="$1" hint="$2"
	command -v "$tool" >/dev/null 2>&1 || fail "'$tool' not found. $hint"
}


if [[ -z "${VERSION:-}" ]]; then
	if tag="$(git describe --tags --abbrev=0 2>/dev/null)"; then
		VERSION="${tag#v}"
	else
		VERSION="0.0.0-dev"
	fi
fi
VERSION="${VERSION#v}"
BUILD_NUMBER="$(git rev-list --count HEAD 2>/dev/null || echo 1)"

IDENTITY="${DEVELOPER_ID_APPLICATION:-}"

NOTARIZE=0
notary_args=()
if [[ -n "${NOTARY_PROFILE:-}" ]]; then
	NOTARIZE=1
	notary_args=(--keychain-profile "$NOTARY_PROFILE")
elif [[ -n "${APPLE_ID:-}" || -n "${APPLE_TEAM_ID:-}" || -n "${APPLE_APP_PASSWORD:-}" ]]; then
	[[ -n "${APPLE_ID:-}" && -n "${APPLE_TEAM_ID:-}" && -n "${APPLE_APP_PASSWORD:-}" ]] ||
		fail "set all of APPLE_ID, APPLE_TEAM_ID and APPLE_APP_PASSWORD, or none"
	NOTARIZE=1
	notary_args=(--apple-id "$APPLE_ID" --team-id "$APPLE_TEAM_ID" --password "$APPLE_APP_PASSWORD")
fi
if [[ "$NOTARIZE" == 1 && -z "$IDENTITY" ]]; then
	fail "notarization needs a Developer ID signature: set DEVELOPER_ID_APPLICATION"
fi


[[ "$(uname -s)" == "Darwin" ]] || fail "this script runs on macOS only"
require xcodegen "Install it with: brew install xcodegen"
require xcodebuild "Install Xcode and run: sudo xcode-select -s /Applications/Xcode.app"
require create-dmg "Install it with: brew install create-dmg"
require go "The app's build phase compiles the engine. Install Go: brew install go"

if [[ -n "$IDENTITY" ]]; then
	security find-identity -v -p codesigning | grep -Fq "$IDENTITY" ||
		fail "signing identity not in the keychain: $IDENTITY"
	sign_mode="Developer ID ($IDENTITY)"
else
	sign_mode="ad-hoc"
fi

log "Vaulby $VERSION (build $BUILD_NUMBER), arm64, signing: $sign_mode, notarize: $([[ $NOTARIZE == 1 ]] && echo yes || echo no)"


ARCHIVE="$BUILD_DIR/Vaulby.xcarchive"
STAGING="$BUILD_DIR/dmg-root"
rm -rf "$ARCHIVE" "$STAGING"
mkdir -p "$BUILD_DIR" "$OUT_DIR"

log "Generating the Xcode project"
xcodegen generate --spec "$SPEC" --quiet

log "Archiving"
xcodebuild archive \
	-project "$PROJECT" \
	-scheme "$SCHEME" \
	-configuration Release \
	-destination "generic/platform=macOS" \
	-archivePath "$ARCHIVE" \
	-derivedDataPath "$BUILD_DIR/DerivedData" \
	MARKETING_VERSION="$VERSION" \
	CURRENT_PROJECT_VERSION="$BUILD_NUMBER" \
	CODE_SIGNING_ALLOWED=NO \
	-quiet

ARCHIVED_APP="$ARCHIVE/Products/Applications/$APP_NAME.app"
[[ -d "$ARCHIVED_APP" ]] || fail "$ARCHIVED_APP not found; is the target's INSTALL_PATH /Applications and SKIP_INSTALL NO?"

mkdir -p "$STAGING"
ditto "$ARCHIVED_APP" "$STAGING/$APP_NAME.app"
APP="$STAGING/$APP_NAME.app"
ENGINE="$APP/Contents/Helpers/$ENGINE_NAME"
[[ -x "$ENGINE" ]] || fail "engine missing at $ENGINE; the app's build phase must place it there"

engine_archs="$(lipo -archs "$ENGINE")"
[[ "$engine_archs" == *arm64* ]] || fail "engine is not arm64 (found: $engine_archs)"


sign_args=(--force --options runtime)
if [[ -n "$IDENTITY" ]]; then
	sign_args+=(--timestamp --sign "$IDENTITY")
else
	sign_args+=(--sign -)
fi

# Nested code first. The engine runs on its own under launchd: hardened runtime, no entitlements.
log "Signing the engine"
codesign "${sign_args[@]}" --identifier "com.aerixity.Vaulby.engine" "$ENGINE"

log "Signing the app"
codesign "${sign_args[@]}" --entitlements "$ENTITLEMENTS" "$APP"

log "Verifying the app signature"
codesign --verify --deep --strict --verbose=2 "$APP"


DMG="$OUT_DIR/$APP_NAME-$VERSION-arm64.dmg"
rm -f "$DMG" "$DMG.sha256"

dmg_args=(
	--volname "$APP_NAME"
	--window-pos 200 120
	# 400pt of background plus Finder's 28pt title bar.
	--window-size 660 428
	--icon-size 128
	--text-size 13
	--icon "$APP_NAME.app" 180 216
	--hide-extension "$APP_NAME.app"
	--app-drop-link 480 216
	--no-internet-enable
	# 1x and 2x images from the brand kit, label plates 4pt lower where Finder draws labels.
	--background "$DMG_ASSETS/background.tiff"
	--volicon "$DMG_ASSETS/VolumeIcon.icns"
)
# create-dmg scripts Finder for the layout; DMG_SKIP_FINDER=1 skips it where that
# can't run (no GUI session or no Automation permission).
if [[ "${DMG_SKIP_FINDER:-}" == "1" ]]; then
	dmg_args+=(--skip-jenkins)
fi

log "Creating $DMG"
create-dmg "${dmg_args[@]}" "$DMG" "$STAGING"

if [[ -n "$IDENTITY" ]]; then
	log "Signing the DMG"
	codesign --force --timestamp --sign "$IDENTITY" "$DMG"
fi


if [[ "$NOTARIZE" == 1 ]]; then
	log "Submitting to the notary service (this can take a few minutes)"
	result="$(xcrun notarytool submit "$DMG" "${notary_args[@]}" --wait --output-format json)" || true
	status="$(plutil -extract status raw -o - - <<<"$result" 2>/dev/null || echo unknown)"
	submission="$(plutil -extract id raw -o - - <<<"$result" 2>/dev/null || echo "")"
	if [[ "$status" != "Accepted" ]]; then
		printf '%s\n' "$result" >&2
		if [[ -n "$submission" ]]; then
			xcrun notarytool log "$submission" "${notary_args[@]}" >&2 || true
		fi
		fail "notarization status: $status"
	fi
	log "Stapling"
	xcrun stapler staple "$DMG"
	xcrun stapler validate "$DMG"
fi


log "Verifying the DMG"
hdiutil verify -quiet "$DMG"

if [[ -n "$IDENTITY" ]]; then
	codesign --verify --strict --verbose=2 "$DMG"
	if [[ "$NOTARIZE" == 1 ]]; then
		spctl -a -vv -t install "$DMG"
	else
		spctl -a -vv -t install "$DMG" ||
			log "spctl rejected the DMG: expected, it is signed but not notarized"
	fi
else
	log "Ad-hoc build: Gatekeeper will block it on other Macs (see docs/macos-distribution.md)"
fi

(cd "$OUT_DIR" && shasum -a 256 "$(basename "$DMG")" >"$(basename "$DMG").sha256")
sha="$(cut -d' ' -f1 "$DMG.sha256")"

if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
	{
		echo "dmg=$DMG"
		echo "sha256=$sha"
	} >>"$GITHUB_OUTPUT"
fi

printf '\n%s\nsha256 %s\n' "$DMG" "$sha"
