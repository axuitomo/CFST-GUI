package updatecore

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const UpdateManifestName = "cfst-gui-update-manifest.json"
const LatestReleaseBase = "https://github.com/axuitomo/CFST-GUI/releases/latest/download/"

type AppInfo struct {
	CurrentVersion string `json:"current_version"`
	InstallMode    string `json:"install_mode"`
	Platform       string `json:"platform"`
	ReleaseURL     string `json:"release_url"`
}

type UpdateInfo struct {
	AppInfo
	AssetName         string `json:"asset_name"`
	DownloadURL       string `json:"download_url"`
	DockerImage       string `json:"docker_image"`
	LatestVersion     string `json:"latest_version"`
	PlatformSupported bool   `json:"platform_supported"`
	ReleaseName       string `json:"release_name"`
	ReleaseURL        string `json:"release_url"`
	SHA256            string `json:"sha256"`
	UpdateAvailable   bool   `json:"update_available"`
}

type Release struct {
	Assets     []ReleaseAsset `json:"assets"`
	Draft      bool           `json:"draft"`
	HTMLURL    string         `json:"html_url"`
	Name       string         `json:"name"`
	Prerelease bool           `json:"prerelease"`
	TagName    string         `json:"tag_name"`
}

type ReleaseAsset struct {
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	Name               string `json:"name"`
}

type Manifest struct {
	Assets      []ManifestAsset `json:"assets"`
	DockerImage string          `json:"docker_image"`
}

type ManifestAsset struct {
	DownloadURL  string `json:"download_url"`
	DockerImage  string `json:"-"`
	GoArch       string `json:"goarch"`
	GoOS         string `json:"goos"`
	InstallMode  string `json:"install_mode"`
	MinOSVersion string `json:"min_os_version"`
	Name         string `json:"name"`
	Platform     string `json:"platform"`
	SHA256       string `json:"sha256"`
}

type UpdateInstallResult struct {
	UpdateInfo
	DownloadedPath string `json:"downloaded_path"`
	InstallStarted bool   `json:"install_started"`
	NextAction     string `json:"next_action"`
}

func UpdateInfoFromRelease(release Release, currentVersion, releaseURL, platform, installMode string) UpdateInfo {
	stableRelease := !release.Draft && !release.Prerelease && IsStableVersionTag(release.TagName)
	available := stableRelease && CompareVersions(release.TagName, currentVersion) > 0
	latestVersion := NormalizeVersion(release.TagName)
	targetOS, targetArch := splitPlatform(platform)
	supported := ReleaseSupportsTarget(release, targetOS, targetArch)
	dockerImage := ""
	if strings.EqualFold(strings.TrimSpace(installMode), "docker_compose") || (!supported && strings.EqualFold(targetOS, "linux")) {
		if latestVersion != "" {
			dockerImage = "ghcr.io/axuitomo/cfst-gui:" + latestVersion
		}
	}
	return UpdateInfo{
		AppInfo:           AppInfo{CurrentVersion: strings.TrimSpace(currentVersion), InstallMode: strings.TrimSpace(installMode), Platform: strings.TrimSpace(platform), ReleaseURL: strings.TrimSpace(releaseURL)},
		DockerImage:       dockerImage,
		LatestVersion:     latestVersion,
		PlatformSupported: supported,
		ReleaseName:       strings.TrimSpace(release.Name),
		ReleaseURL:        firstNonEmpty(release.HTMLURL, releaseURL),
		UpdateAvailable:   available,
	}
}

func splitPlatform(platform string) (string, string) {
	trimmed := strings.TrimSpace(platform)
	if trimmed == "" {
		return "", ""
	}
	osPart, archPart, found := strings.Cut(trimmed, "/")
	if !found {
		return strings.TrimSpace(osPart), ""
	}
	return strings.TrimSpace(osPart), strings.TrimSpace(archPart)
}

// ReleaseSupportsTarget checks single-request /releases/latest asset names for target platform availability.
func ReleaseSupportsTarget(release Release, targetOS, targetArch string) bool {
	if len(release.Assets) == 0 || strings.TrimSpace(targetOS) == "" {
		return true
	}
	assetMap := ReleaseAssetMap(release.Assets)
	if _, ok := assetMap[DefaultReleaseAssetName(targetOS, targetArch)]; ok {
		return true
	}
	if strings.EqualFold(targetOS, "android") {
		if _, ok := assetMap["cfst-gui-android-release.apk"]; ok {
			return true
		}
	}
	if strings.EqualFold(targetOS, "windows") && strings.EqualFold(targetArch, "amd64") {
		if _, ok := assetMap["cfst-gui-windows-amd64-portable.exe"]; ok {
			return true
		}
	}
	hasPlatformAsset := false
	for _, asset := range release.Assets {
		name := strings.TrimSpace(asset.Name)
		if strings.HasPrefix(name, "cfst-gui-") && name != UpdateManifestName {
			hasPlatformAsset = true
			break
		}
	}
	return !hasPlatformAsset
}

func MatchManifestAsset(manifest Manifest, targetOS, targetArch, fallbackInstallMode string) (ManifestAsset, bool) {
	fallbackInstallMode = firstNonEmpty(fallbackInstallMode, DefaultInstallMode(targetOS))
	for _, asset := range manifest.Assets {
		if strings.EqualFold(asset.GoOS, targetOS) && strings.EqualFold(asset.GoArch, targetArch) {
			asset.InstallMode = firstNonEmpty(asset.InstallMode, fallbackInstallMode)
			asset.Platform = firstNonEmpty(asset.Platform, targetOS+"/"+targetArch)
			return asset, true
		}
		if strings.EqualFold(asset.Platform, targetOS+"/"+targetArch) {
			asset.GoOS = firstNonEmpty(asset.GoOS, targetOS)
			asset.GoArch = firstNonEmpty(asset.GoArch, targetArch)
			asset.InstallMode = firstNonEmpty(asset.InstallMode, fallbackInstallMode)
			return asset, true
		}
	}
	return ManifestAsset{}, false
}

func ReleaseAssetMap(assets []ReleaseAsset) map[string]ReleaseAsset {
	result := make(map[string]ReleaseAsset, len(assets))
	for _, asset := range assets {
		result[asset.Name] = asset
	}
	return result
}

func DefaultReleaseAssetName(goos, goarch string) string {
	switch goos {
	case "windows":
		return fmt.Sprintf("cfst-gui-windows-%s.exe", goarch)
	case "linux":
		return fmt.Sprintf("cfst-gui-linux-%s.tar.gz", goarch)
	case "darwin":
		return fmt.Sprintf("cfst-gui-darwin-%s.app.zip", goarch)
	case "ios":
		return fmt.Sprintf("cfst-gui-ios-%s.ipa", goarch)
	case "android":
		switch strings.ToLower(strings.TrimSpace(goarch)) {
		case "arm64", "arm64-v8a":
			return "cfst-gui-android-arm64-v8a-release.apk"
		case "arm", "armeabi-v7a":
			return "cfst-gui-android-armeabi-v7a-release.apk"
		default:
			return "cfst-gui-android-release.apk"
		}
	default:
		return fmt.Sprintf("cfst-gui-%s-%s", goos, goarch)
	}
}

func LatestAssetDownloadURL(assetName string) string {
	return LatestReleaseBase + url.PathEscape(strings.TrimSpace(assetName))
}

func DefaultInstallMode(goos string) string {
	switch goos {
	case "windows":
		return "windows_exe"
	case "linux":
		return "replace_binary"
	case "darwin":
		return "replace_app"
	case "ios":
		return "ios_ipa"
	case "android":
		return "android_apk"
	default:
		return "manual"
	}
}

func CompareVersions(left, right string) int {
	leftParts := parseVersionParts(left)
	rightParts := parseVersionParts(right)
	maxLen := len(leftParts)
	if len(rightParts) > maxLen {
		maxLen = len(rightParts)
	}
	for len(leftParts) < maxLen {
		leftParts = append(leftParts, 0)
	}
	for len(rightParts) < maxLen {
		rightParts = append(rightParts, 0)
	}
	for index := 0; index < maxLen; index++ {
		if leftParts[index] > rightParts[index] {
			return 1
		}
		if leftParts[index] < rightParts[index] {
			return -1
		}
	}
	return 0
}

func parseVersionParts(value string) []int {
	normalized := NormalizeVersion(value)
	if cut := strings.IndexAny(normalized, "-+"); cut >= 0 {
		normalized = normalized[:cut]
	}
	rawParts := strings.Split(normalized, ".")
	parts := make([]int, 0, len(rawParts))
	for _, part := range rawParts {
		digits := leadingDigits(part)
		if digits == "" {
			parts = append(parts, 0)
			continue
		}
		var parsed int
		for _, digit := range digits {
			parsed = parsed*10 + int(digit-'0')
		}
		parts = append(parts, parsed)
	}
	if len(parts) == 0 {
		return []int{0}
	}
	return parts
}

func NormalizeVersion(value string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(value), "v"), "V")
}

// IsStableVersionTag reports whether tag represents a stable release without semver prerelease markers.
func IsStableVersionTag(tag string) bool {
	normalized := NormalizeVersion(tag)
	if normalized == "" {
		return false
	}
	if cut := strings.IndexByte(normalized, '+'); cut >= 0 {
		normalized = normalized[:cut]
	}
	if strings.ContainsRune(normalized, '-') {
		return false
	}
	return leadingDigits(normalized) != ""
}

func leadingDigits(value string) string {
	var builder strings.Builder
	for _, char := range value {
		if char < '0' || char > '9' {
			break
		}
		builder.WriteRune(char)
	}
	return builder.String()
}

func ValidateAssetFileName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return "", errors.New(i18n.Text("更新资产文件名无效", "Invalid update asset filename"))
	}
	if strings.ContainsAny(trimmed, "/\\:\x00") {
		return "", errors.New(i18n.Textf("更新资产文件名包含非法路径字符: %q", "Update asset filename contains invalid path characters: %q", trimmed))
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", errors.New(i18n.Textf("更新资产文件名包含控制字符: %q", "Update asset filename contains control characters: %q", trimmed))
		}
	}
	if filepath.Base(trimmed) != trimmed || !filepath.IsLocal(trimmed) {
		return "", errors.New(i18n.Textf("更新资产文件名不安全: %q", "Unsafe update asset filename: %q", trimmed))
	}
	return trimmed, nil
}

func ParseSHA256Digest(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len(s) >= 7 && strings.EqualFold(s[:7], "sha256:") {
		s = strings.TrimSpace(s[7:])
	}
	s = strings.ToLower(s)
	if len(s) != 64 {
		return "", errors.New(i18n.Text("更新包缺少有效的 64 位 SHA256 校验值", "Update package is missing a valid 64-character SHA256 checksum"))
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return "", errors.New(i18n.Text("更新包 SHA256 校验值格式无效", "Invalid update package SHA256 checksum format"))
		}
	}
	return s, nil
}

func IsOfficialMetadataURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.User != nil {
		return false
	}
	port := parsed.Port()
	if port != "" && port != "443" {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "github.com", "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
