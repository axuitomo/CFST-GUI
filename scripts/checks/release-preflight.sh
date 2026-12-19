#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=scripts/lib/common.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../lib/common.sh"

version="${CFST_VERSION:-$(cfst_default_version)}"
allow_dirty=0
check_android_signing=0
run_checks=0

usage() {
  cat <<'EOF'
usage: scripts/checks/release-preflight.sh [version] [--allow-dirty] [--android-signing] [--run-checks]

Validates release readiness without building release artifacts by default.

Options:
  --allow-dirty      Do not fail when the git worktree has changes.
  --android-signing  Require Android release signing environment variables.
  --run-checks       Run scripts/checks/ci-local.sh as part of preflight.
EOF
}

while (($# > 0)); do
  case "$1" in
    --allow-dirty)
      allow_dirty=1
      ;;
    --android-signing)
      check_android_signing=1
      ;;
    --run-checks)
      run_checks=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      printf 'unknown option: %s\n' "$1" >&2
      usage >&2
      exit 2
      ;;
    *)
      version="$1"
      ;;
  esac
  shift
done

version="${version#v}"
errors=0

fail() {
  printf 'fail    %s\n' "$*" >&2
  errors=$((errors + 1))
}

ok() {
  printf 'ok      %s\n' "$*"
}

cfst_log "Checking release version $version"
if [[ "$version" =~ ^[0-9]+(\.[0-9]+){1,2}(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$ ]]; then
  ok "version format: $version"
else
  fail "version must look like 1.7.2 or 1.7.2-preview.1"
fi

notes="$ROOT_DIR/docs/release-notes/v$version.md"
if [[ -f "$notes" ]]; then
  ok "release notes exist: docs/release-notes/v$version.md"
  # 发布说明会原样成为 GitHub Release 正文，占位模板或空文件会发布出空正文。
  if grep -Fq -- "待补充" "$notes"; then
    fail "release notes still contain the version-bump placeholder: docs/release-notes/v$version.md"
  elif [[ "$(grep -cvE '^[[:space:]]*(#|$)' "$notes" || true)" -lt 3 ]]; then
    fail "release notes have too little content: docs/release-notes/v$version.md"
  else
    ok "release notes have real content"
    for required in "## 最低系统要求" "Windows" "macOS" "Linux" "Android" "iOS"; do
      if grep -Fq -- "$required" "$notes"; then
        ok "release notes declare minimum requirement: $required"
      else
        fail "release notes missing minimum requirement content ($required): docs/release-notes/v$version.md"
      fi
    done
  fi
else
  fail "release notes missing: docs/release-notes/v$version.md"
fi

check_contains() {
  local path="$1"
  local pattern="$2"
  local label="$3"
  if grep -Fq -- "$pattern" "$path"; then
    ok "$label"
  else
    fail "$label missing pattern: $pattern"
  fi
}

check_contains "$ROOT_DIR/scripts/build/build-release.sh" "VERSION=\"\${CFST_VERSION:-$version}\"" "build-release default version"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "default: \"$version\"" "release workflow input default"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-windows-amd64.exe" "release workflow Windows asset"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-windows-amd64-portable.exe" "release workflow Windows portable asset"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-darwin-amd64.app.zip" "release workflow macOS amd64 asset"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-darwin-arm64.app.zip" "release workflow macOS arm64 asset"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-android-arm64-v8a-release.apk" "release workflow Android asset"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-ios-arm64.ipa" "release workflow iOS asset"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "-o \"\$WINDOWS_RELEASE_ASSET\" ./apps/installer" "build-release compiles the Go installer"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'WINDOWS_INSTALLER_PAYLOAD="$WINDOWS_INSTALLER_PKG/payload/cfst-gui.exe"' "installer embeds the app binary as payload"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "wails3 generate syso" "build-release generates the installer version resource"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'sign_windows_installer "$WINDOWS_RELEASE_ASSET"' "installer is code-signed after build"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'build/windows/installer.exe.manifest' "build-release embeds the installer manifest"
if grep -Fq -- "makensis" "$ROOT_DIR/scripts/build/build-release.sh"; then
  fail "build-release must not call makensis any more"
else
  ok "build-release no longer depends on NSIS"
fi
check_contains "$ROOT_DIR/build/windows/installer.exe.manifest" 'level="requireAdministrator"' "installer manifest requests elevation"
check_contains "$ROOT_DIR/build/windows/installer.exe.manifest" 'dpiAware' "installer manifest declares DPI awareness"
check_contains "$ROOT_DIR/apps/installer/payload/placeholder.txt" "go build" "installer payload keeps a build-time placeholder"
check_contains "$ROOT_DIR/apps/installer/main.go" 'errNoPayload' "installer refuses to build without a payload"
if grep -Fq -- "no PE ProductVersion resource; application version is injected" "$ROOT_DIR/.github/workflows/release.yml"; then
  fail "release workflow must fail when the Windows asset has no PE version resource"
else
  ok "release workflow requires the Windows installer PE version resource"
fi
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'scripts/checks/windows-signature.ps1' "release workflow uses the shared Windows signature check"
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'windows-signature.test.ps1' "release workflow runs the Windows signature regression test"
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'Get-CfstWindowsSignature' "release workflow verifies Windows code signatures"
check_contains "$ROOT_DIR/scripts/checks/windows-signature.ps1" 'UntrustedRoot' "Windows signature check recognizes self-signed chains"
check_contains "$ROOT_DIR/scripts/checks/windows-signature.ps1" 'RequireTimestamp' "Windows signature check requires timestamps"
check_contains "$ROOT_DIR/scripts/checks/windows-signed-install.ps1" 'Get-CfstWindowsSignature' "signed install check uses the shared signature check"
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'CFST_WINDOWS_ALLOW_SELF_SIGNED' "release workflow allows self-signed Windows certificates"
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'New-SelfSignedCertificate' "release workflow can generate a CI self-signed certificate"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'New-SelfSignedCertificate' "build-release can generate a local self-signed certificate"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'warnings only; continuing' "signtool warnings do not fail the build"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "/tr http://timestamp.digicert.com /td SHA256" "Windows binaries use RFC 3161 timestamps"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'require_file "$windows" "Windows asset missing"' "manifest requires Windows asset"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'require_file "$darwin_amd64" "macOS amd64 asset missing"' "manifest requires macOS amd64 asset"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'require_file "$darwin_arm64" "macOS arm64 asset missing"' "manifest requires macOS arm64 asset"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'require_file "$android_arm64" "Android arm64 asset missing"' "manifest requires Android asset"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'require_file "$ios_arm64" "iOS arm64 asset missing"' "manifest requires iOS asset"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" 'RELEASE_TARGETS="${CFST_RELEASE_TARGETS:-windows,linux,macos,android,ios}"' "default multi-platform release targets"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "require_release_targets" "multi-platform artifact gate"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "- test" "release workflow test preview trigger"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "prerelease:" "release workflow marks preview releases"
check_contains "$ROOT_DIR/.github/workflows/android-release-resubmit.yml" "default: \"$version\"" "Android resubmit workflow input default"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "java-version: \"25\"" "release workflow Android JDK 25"
check_contains "$ROOT_DIR/.github/workflows/android-release-resubmit.yml" "java-version: \"25\"" "Android resubmit workflow JDK 25"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "gradle/actions/setup-gradle@v6" "release workflow Gradle cache"
check_contains "$ROOT_DIR/.github/workflows/android-release-resubmit.yml" "gradle/actions/setup-gradle@v6" "Android resubmit workflow Gradle cache"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "xcrun notarytool submit" "macOS Release notarization"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "xcrun stapler staple" "macOS Release stapling"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "uses: ./.github/workflows/container.yml" "main Release calls Container workflow"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "publish_latest: \${{ needs.metadata.outputs.prerelease != 'true' }}" "preview releases disable latest"
if grep -Fq -- "cfst-gui-windows-amd64-cli.exe" "$ROOT_DIR/.github/workflows/release.yml"; then
  fail "GitHub Release must not publish the Windows CLI asset"
else
  ok "GitHub Release excludes the Windows CLI asset"
fi
check_contains "$ROOT_DIR/.github/workflows/container.yml" "docker version" "Container workflow verifies Docker version"
check_contains "$ROOT_DIR/.github/workflows/container.yml" "docker buildx version" "Container workflow verifies Docker Buildx version"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "target: darwin-amd64" "release workflow includes macOS amd64 matrix target"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "target: darwin-arm64" "release workflow includes macOS arm64 matrix target"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "name: iOS" "release workflow includes iOS job"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" '\"goos\":\"darwin\"' "update manifest includes macOS assets"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" '\"goos\":\"ios\"' "update manifest includes iOS asset"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "CODE_SIGNING_ALLOWED=NO" "iOS archive skips Apple code signing"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "codesign --force --deep --sign -" "iOS IPA is ad-hoc signed before packaging"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "LC_CODE_SIGNATURE" "iOS IPA signature segment is verified"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "LC_CODE_SIGNATURE" "release workflow verifies iOS signature segment"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "generate-ios-source.mjs" "iOS AltStore/SideStore source JSON is generated"
check_contains "$ROOT_DIR/scripts/build/generate-ios-source.mjs" "io.github.axuitomo.cfstgui" "iOS source JSON uses the real bundle identifier"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "cfst-gui-ios-source.json" "release workflow publishes iOS source JSON"
check_contains "$ROOT_DIR/scripts/build/templates/darwin/Info.plist" "CFBundleIdentifier" "macOS Info.plist template exists"
check_contains "$ROOT_DIR/apps/ios/App/App/CfstPlugin.swift" "CfstPlugin" "iOS Capacitor plugin exists"
check_contains "$ROOT_DIR/apps/ios/App/App/CfstPlugin.swift" "SetLanguage" "iOS plugin syncs native language"
check_contains "$ROOT_DIR/apps/ios/App/App/CfstPlugin.swift" "shareddocuments://" "iOS opens the Files directory"
check_contains "$ROOT_DIR/scripts/lib/common.sh" 'CFST_MIN_WINDOWS_VERSION="10.0.17763"' "Windows minimum supported version baseline"
check_contains "$ROOT_DIR/scripts/lib/common.sh" 'CFST_MIN_MACOS_VERSION="12.0"' "macOS minimum supported version baseline"
check_contains "$ROOT_DIR/scripts/lib/common.sh" 'CFST_MIN_ANDROID_API="26"' "Android minimum supported API baseline"
check_contains "$ROOT_DIR/scripts/lib/common.sh" 'CFST_MIN_IOS_VERSION="16.4"' "iOS minimum supported version baseline"
check_contains "$ROOT_DIR/apps/android/variables.gradle" "minSdkVersion = 26" "Android minSdk matches declared minimum"
check_contains "$ROOT_DIR/scripts/build/templates/darwin/Info.plist" "<string>12.0</string>" "macOS LSMinimumSystemVersion matches declared minimum"
check_contains "$ROOT_DIR/apps/ios/App/App.xcodeproj/project.pbxproj" "IPHONEOS_DEPLOYMENT_TARGET = 16.4" "iOS deployment target matches declared minimum"
check_contains "$ROOT_DIR/scripts/build/generate-ios-source.mjs" 'IOS_MIN_OS_VERSION = "16.4"' "iOS source JSON minimum OS matches declared minimum"
# shellcheck disable=SC2016
check_contains "$ROOT_DIR/scripts/build/build-release.sh" '-iosversion "$CFST_MIN_IOS_VERSION"' "gomobile iOS binding matches declared minimum"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "min_os_version" "update manifest declares minimum OS versions"
check_contains "$ROOT_DIR/.github/workflows/release.yml" 'CFST_MANIFEST_INCLUDE_LINUX: "0"' "release manifest excludes Linux tar.gz assets"
check_contains "$ROOT_DIR/scripts/build/version-bump.sh" "## 最低系统要求" "release notes template declares minimum system requirements"
check_contains "$ROOT_DIR/.github/workflows/release.yml" "## 最低系统要求" "release workflow enforces minimum system requirements"
check_contains "$ROOT_DIR/apps/ios/App/App/Info.plist" "apple-magnifier" "iOS Info.plist declares TrollStore URL scheme query"
check_contains "$ROOT_DIR/apps/ios/App/App/en.lproj/InfoPlist.strings" "NSLocalNetworkUsageDescription" "iOS English InfoPlist strings exist"
check_contains "$ROOT_DIR/apps/ios/App/App/zh-Hans.lproj/InfoPlist.strings" "NSLocalNetworkUsageDescription" "iOS Simplified Chinese InfoPlist strings exist"
check_contains "$ROOT_DIR/apps/ios/App/App/CfstPlugin.swift" "apple-magnifier" "iOS plugin hands downloaded IPA to TrollStore"

if grep -Fq -- "github.com/jchv/go-winloader" "$ROOT_DIR/go.mod"; then
  fail "Windows desktop build must not depend on go-winloader"
else
  ok "Windows desktop build has no go-winloader dependency"
fi
bash "$ROOT_DIR/scripts/checks/check-android-fileprovider-resources.sh"
check_contains "$ANDROID_DIR/app/build.gradle" "? \"$version\"" "Android default versionName"
check_contains "$ROOT_DIR/internal/adapters/host/cli.go" "var version = \"$version\"" "runtime default version"
check_contains "$ROOT_DIR/apps/installer/main.go" "var version = \"$version\"" "installer default version"
check_contains "$ANDROID_DIR/build.gradle" "com.android.tools.build:gradle:9.5.3" "Android Gradle plugin 9.5.3"
check_contains "$ROOT_DIR/scripts/build/patch-android-gradle-warnings.mjs" 'CFST_ANDROID_GRADLE_PLUGIN_VERSION || "9.5.3"' "Capacitor generated Gradle patch AGP 9.5.3"
check_contains "$ANDROID_DIR/build.gradle" "JavaVersion.VERSION_25" "Android JDK 25 requirement"
check_contains "$ANDROID_DIR/build.gradle" "ext.androidJavaBytecodeVersion = JavaVersion.VERSION_25" "Android Java 25 bytecode target"
check_contains "$ANDROID_DIR/build.gradle" "org.jetbrains.kotlin:kotlin-gradle-plugin:2.5.0" "Android Kotlin Gradle plugin 2.5.0"
if grep -Fq -- "apply plugin: 'org.jetbrains.kotlin.android'" "$ANDROID_DIR/app/build.gradle"; then
  fail "Android AGP 9 built-in Kotlin should not apply org.jetbrains.kotlin.android in app/build.gradle"
else
  ok "Android AGP 9 built-in Kotlin without legacy module plugin"
fi
if grep -Fq -- "JvmTarget.JVM_25" "$ANDROID_DIR/app/build.gradle"; then
  fail "Android AGP 9 built-in Kotlin should follow Java compile target instead of explicit KotlinCompile JvmTarget"
else
  ok "Android AGP 9 built-in Kotlin follows Java compile target"
fi
check_contains "$ANDROID_DIR/gradle/wrapper/gradle-wrapper.properties" "gradle-9.9.3-bin.zip" "Android Gradle wrapper 9.9.3"
check_contains "$ANDROID_DIR/gradle.properties" "org.gradle.parallel=true" "Android Gradle parallel builds"
check_contains "$ANDROID_DIR/gradle.properties" "org.gradle.caching=true" "Android Gradle build cache"
check_contains "$ANDROID_DIR/gradle.properties" "org.gradle.configuration-cache=true" "Android Gradle configuration cache"
check_contains "$ANDROID_DIR/gradle.properties" "org.gradle.configuration-cache.problems=warn" "Android Gradle configuration cache warning mode"
if grep -Fq -- "android.suppressUnsupportedCompileSdk" "$ANDROID_DIR/gradle.properties"; then
  fail "Android compile SDK 37 should not need AGP warning suppression under AGP 9.5.3"
else
  ok "Android compile SDK 37 without AGP warning suppression"
fi
check_contains "$ROOT_DIR/scripts/build/build-android-mobile.sh" "check-android-apk-manifest.sh" "Android debug APK manifest check"
check_contains "$ROOT_DIR/scripts/build/build-release.sh" "check-android-apk-manifest.sh" "Android release APK manifest check"
check_contains "$ROOT_DIR/scripts/checks/check-android-apk-manifest.sh" "androidx.work.impl.background.systemjob.SystemJobService" "Android WorkManager APK manifest check"
check_contains "$ROOT_DIR/scripts/checks/check-android-apk-manifest.sh" "require_component_attribute" "Android APK exported component manifest check"
check_contains "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt" "controller.show(WindowInsetsCompat.Type.systemBars())" "Android status and navigation bars remain visible"
check_contains "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt" "LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES" "Android display cutout short-edge layout"
check_contains "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt" "WebSettings.FORCE_DARK_OFF" "Android WebView force dark disabled"
check_contains "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt" "isAlgorithmicDarkeningAllowed = false" "Android WebView algorithmic darkening disabled"
check_contains "$ANDROID_DIR/app/src/main/res/values-v29/styles.xml" "android:forceDarkAllowed" "Android API 29+ theme force dark disabled"
if grep -Fq -- "hide(WindowInsetsCompat.Type.statusBars())" "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt" ||
  grep -Fq -- "hide(WindowInsetsCompat.Type.systemBars())" "$ANDROID_DIR/app/src/main/java/io/github/axuitomo/cfstgui/MainActivity.kt"; then
  fail "Android release must not hide status/system bars"
else
  ok "Android release keeps status/system bars visible"
fi
if grep -Fq -- 'scrollIntoView({ block: "center"' "$ROOT_DIR/packages/frontend/src/App.vue"; then
  fail "Android input focus must not force centered scrolling"
else
  ok "Android input focus avoids centered scroll jumps"
fi
if grep -Fq -- "--cfst-visual-viewport-height" "$ROOT_DIR/packages/frontend/src/styles.css"; then
  fail "Android app height must not be driven by visualViewport"
else
  ok "Android app height stays stable during keyboard viewport changes"
fi
check_contains "$ROOT_DIR/scripts/checks/android-doctor.sh" "check-android-device-smoke.sh" "Android device smoke check entrypoint"
check_contains "$ROOT_DIR/scripts/checks/check-android-device-smoke.sh" "POST_NOTIFICATIONS" "Android 13 notification device smoke check"
check_contains "$ANDROID_DIR/variables.gradle" "compileSdkVersion = 37" "Android compile SDK 37"
check_contains "$ANDROID_DIR/variables.gradle" "targetSdkVersion = 37" "Android target SDK 37"
check_contains "$ANDROID_DIR/variables.gradle" "androidxActivityVersion = '1.13.0'" "AndroidX Activity 1.13.0"
check_contains "$ANDROID_DIR/variables.gradle" "androidxCoreVersion = '1.19.1'" "AndroidX Core 1.19.1"
check_contains "$ANDROID_DIR/variables.gradle" "androidxFragmentVersion = '1.9.1'" "AndroidX Fragment 1.9.1"
check_contains "$ANDROID_DIR/variables.gradle" "androidxWebkitVersion = '1.18.0'" "AndroidX WebKit 1.18.0"
check_contains "$ANDROID_DIR/variables.gradle" "cordovaAndroidVersion = '15.1.0'" "Cordova Android 15.1 baseline"
check_contains "$ROOT_DIR/packages/frontend/package.json" "\"@capacitor/core\": \"^9.1.0\"" "Capacitor core 9.1.0"
check_contains "$ROOT_DIR/packages/frontend/package.json" "\"@capacitor/android\": \"^9.1.1\"" "Capacitor Android 9.1.1"
check_contains "$ROOT_DIR/packages/frontend/package.json" "\"@capacitor/cli\": \"^9.1.1\"" "Capacitor CLI 9.1.1"
check_contains "$ROOT_DIR/packages/frontend/package.json" "\"@capacitor/ios\": \"^9.2.0\"" "Capacitor iOS 9.2.0"
check_contains "$ROOT_DIR/pnpm-lock.yaml" "@capacitor/android@9.1.1" "Capacitor Android 9.1.1 lock entry"
check_contains "$ROOT_DIR/pnpm-lock.yaml" "@capacitor/cli@9.1.1" "Capacitor CLI 9.1.1 lock entry"
check_contains "$ROOT_DIR/pnpm-lock.yaml" "@capacitor/core@9.1.0" "Capacitor core 9.1.0 lock entry"
check_contains "$ROOT_DIR/pnpm-lock.yaml" "@capacitor/ios@9.2.0" "Capacitor iOS 9.2.0 lock entry"

if ((allow_dirty == 0)); then
  if [[ -n "$(git -C "$ROOT_DIR" status --porcelain)" ]]; then
    fail "git worktree is dirty; use --allow-dirty for local preflight"
  else
    ok "git worktree clean"
  fi
else
  cfst_warn "git dirty check disabled by --allow-dirty"
fi

if ((check_android_signing)); then
  cfst_log "Checking Android signing environment"
  for name in CFST_ANDROID_KEYSTORE CFST_ANDROID_KEYSTORE_PASSWORD CFST_ANDROID_KEY_ALIAS CFST_ANDROID_KEY_PASSWORD; do
    if [[ -n "${!name:-}" ]]; then
      ok "$name is set"
    else
      fail "$name is not set"
    fi
  done
  if [[ -n "${CFST_ANDROID_KEYSTORE:-}" && -f "$CFST_ANDROID_KEYSTORE" ]]; then
    ok "Android keystore exists"
  elif [[ -n "${CFST_ANDROID_KEYSTORE:-}" ]]; then
    fail "Android keystore file not found: $CFST_ANDROID_KEYSTORE"
  fi
fi

cfst_log "Checking required release tools"
for cmd in git go pnpm wails3; do
  if command -v "$cmd" >/dev/null 2>&1; then
    ok "$cmd available"
  else
    fail "$cmd missing"
  fi
done

if ((run_checks)); then
  bash "$ROOT_DIR/scripts/checks/ci-local.sh"
fi

if ((errors > 0)); then
  printf '\nRelease preflight failed with %d issue(s).\n' "$errors" >&2
  exit 1
fi

cfst_log "Release preflight passed"
