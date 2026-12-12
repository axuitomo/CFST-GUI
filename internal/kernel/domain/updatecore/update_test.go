package updatecore

import (
	"strings"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"v1.0.0", "1.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"v2.0", "1.9.9", 1},
		{"1.0.0", "1.1", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.left, tc.right); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.left, tc.right, got, tc.want)
		}
	}
}

func TestMatchManifestAssetSupportsGoAndPlatformFields(t *testing.T) {
	manifest := Manifest{Assets: []ManifestAsset{
		{Name: "amd64", GoOS: "linux", GoArch: "amd64", InstallMode: "docker_compose"},
		{Name: "arm64", Platform: "linux/arm64"},
	}}

	amd64, ok := MatchManifestAsset(manifest, "linux", "amd64", DefaultInstallMode("linux"))
	if !ok || amd64.Platform != "linux/amd64" || amd64.InstallMode != "docker_compose" {
		t.Fatalf("unexpected amd64 asset: %#v", amd64)
	}

	arm64, ok := MatchManifestAsset(manifest, "linux", "arm64", DefaultInstallMode("linux"))
	if !ok || arm64.GoOS != "linux" || arm64.GoArch != "arm64" || arm64.InstallMode != "replace_binary" {
		t.Fatalf("unexpected arm64 asset: %#v", arm64)
	}
}

func TestUpdateInfoFromRelease(t *testing.T) {
	info := UpdateInfoFromRelease(Release{
		TagName: "v1.2.0",
		Name:    "CFST-GUI 1.2.0",
		HTMLURL: "https://example.invalid/release",
	}, "1.1.0", "https://example.invalid/latest", "linux/amd64", "replace_binary")

	if !info.UpdateAvailable || info.LatestVersion != "1.2.0" || info.ReleaseName != "CFST-GUI 1.2.0" {
		t.Fatalf("unexpected update info: %#v", info)
	}
	if info.Platform != "linux/amd64" || info.InstallMode != "replace_binary" || !info.PlatformSupported {
		t.Fatalf("platform metadata was not preserved: %#v", info)
	}
}

func TestUpdateInfoFromReleaseMarksUnsupportedLinuxReleaseAssets(t *testing.T) {
	release := Release{
		TagName: "v2.3.0",
		Name:    "CFST-GUI 2.3.0",
		Assets: []ReleaseAsset{
			{Name: "cfst-gui-windows-amd64.exe"},
			{Name: "cfst-gui-android-arm64-v8a-release.apk"},
			{Name: UpdateManifestName},
		},
	}

	linuxInfo := UpdateInfoFromRelease(release, "2.2.5", "https://example.invalid/latest", "linux/amd64", "docker_compose")
	if !linuxInfo.UpdateAvailable || linuxInfo.PlatformSupported {
		t.Fatalf("expected linux/amd64 to be marked platform_supported=false when only windows/android assets exist: %#v", linuxInfo)
	}
	if linuxInfo.DockerImage != "ghcr.io/axuitomo/cfst-gui:2.3.0" {
		t.Fatalf("expected docker_image suggestion, got %q", linuxInfo.DockerImage)
	}

	winInfo := UpdateInfoFromRelease(release, "2.2.5", "https://example.invalid/latest", "windows/amd64", "windows_exe")
	if !winInfo.PlatformSupported {
		t.Fatalf("expected windows/amd64 to be supported: %#v", winInfo)
	}

	androidInfo := UpdateInfoFromRelease(release, "2.2.5", "https://example.invalid/latest", "android/arm64", "android_apk")
	if !androidInfo.PlatformSupported {
		t.Fatalf("expected android/arm64 to be supported: %#v", androidInfo)
	}
}

func TestDefaultReleaseAssetNameAndroidArm64(t *testing.T) {
	if got := DefaultReleaseAssetName("android", "arm64"); got != "cfst-gui-android-arm64-v8a-release.apk" {
		t.Fatalf("DefaultReleaseAssetName(android, arm64) = %q", got)
	}
	if got := DefaultReleaseAssetName("ios", "arm64"); got != "cfst-gui-ios-arm64.ipa" {
		t.Fatalf("DefaultReleaseAssetName(ios, arm64) = %q", got)
	}
	if got := DefaultInstallMode("ios"); got != "ios_ipa" {
		t.Fatalf("DefaultInstallMode(ios) = %q", got)
	}
}

func TestIsOfficialMetadataURL(t *testing.T) {
	valid := []string{
		"https://api.github.com/repos/axuitomo/CFST-GUI/releases/latest",
		"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json",
		"https://objects.githubusercontent.com/github-production-release-asset/foo",
		"https://release-assets.githubusercontent.com/foo?token=bar",
	}
	for _, raw := range valid {
		if !IsOfficialMetadataURL(raw) {
			t.Errorf("IsOfficialMetadataURL(%q) = false, want true", raw)
		}
	}
	invalid := []string{
		"",
		"http://github.com/axuitomo/CFST-GUI/releases/latest",
		"https://user:pass@github.com/axuitomo/CFST-GUI/releases/latest",
		"https://github.com:8443/axuitomo/CFST-GUI/releases/latest",
		"https://ghproxy.vip/https://github.com/axuitomo/CFST-GUI/releases/latest",
		"https://evil.github.com/cfst",
	}
	for _, raw := range invalid {
		if IsOfficialMetadataURL(raw) {
			t.Errorf("IsOfficialMetadataURL(%q) = true, want false", raw)
		}
	}
}

func TestValidateAssetFileNameAndParseSHA256(t *testing.T) {
	if got, err := ValidateAssetFileName("cfst-gui-windows-amd64.exe"); err != nil || got != "cfst-gui-windows-amd64.exe" {
		t.Fatalf("unexpected valid filename result: %q, %v", got, err)
	}
	for _, bad := range []string{"", ".", "..", "../evil.exe", "dir/evil.exe", `dir\evil.exe`, "C:evil.exe"} {
		if _, err := ValidateAssetFileName(bad); err == nil {
			t.Errorf("ValidateAssetFileName(%q) expected error", bad)
		}
	}
	hex64 := strings.Repeat("aB01", 16)
	got, err := ParseSHA256Digest("SHA256:" + hex64)
	if err != nil || got != strings.ToLower(hex64) {
		t.Fatalf("ParseSHA256Digest failed: got=%q err=%v", got, err)
	}
	for _, bad := range []string{"", "abc", strings.Repeat("z", 64)} {
		if _, err := ParseSHA256Digest(bad); err == nil {
			t.Errorf("ParseSHA256Digest(%q) expected error", bad)
		}
	}
}

func TestUpdateInfoFromReleaseAllowsStableOnly(t *testing.T) {
	cases := []struct {
		name    string
		release Release
		want    bool
	}{
		{name: "stable release", release: Release{TagName: "v2.4.0"}, want: true},
		{name: "draft release", release: Release{TagName: "v2.4.0", Draft: true}, want: false},
		{name: "prerelease flag", release: Release{TagName: "v2.4.0", Prerelease: true}, want: false},
		{name: "rc tag", release: Release{TagName: "v2.4.0-rc.1"}, want: false},
		{name: "beta tag", release: Release{TagName: "v2.4.0-beta"}, want: false},
	}
	for _, tc := range cases {
		info := UpdateInfoFromRelease(tc.release, "2.3.0", "https://example.invalid/latest", "windows/amd64", "windows_exe")
		if info.UpdateAvailable != tc.want {
			t.Fatalf("%s: UpdateAvailable = %v, want %v (info=%#v)", tc.name, info.UpdateAvailable, tc.want, info)
		}
	}
}
