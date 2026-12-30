package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/domain/updatecore"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

const (
	githubLatestReleaseAPI = "https://api.github.com/repos/axuitomo/CFST-GUI/releases/latest"
	latestReleaseBase      = updatecore.LatestReleaseBase
	ReleasePageURL         = "https://github.com/axuitomo/CFST-GUI/releases/latest"
	releasePageURL         = ReleasePageURL
	updateManifestName     = updatecore.UpdateManifestName
	updateMetadataTimeout  = 8 * time.Second
	updateDownloadTimeout  = 10 * time.Minute
	maxUpdateMetadataBytes = 4 << 20
)

var httpClientForUpdates = httpclient.NewClient(httpclient.Options{
	DisableProxy: true,
	Protocol:     httpclient.ProtocolTCP,
	Profile:      httpcfg.Resolve("", "", "", "", false),
	Timeout:      0,
	CheckRedirect: func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New(i18n.Text("更新包下载重定向次数过多", "Too many update package download redirects"))
		}
		if nextReq.URL == nil || !strings.EqualFold(nextReq.URL.Scheme, "https") || nextReq.URL.User != nil {
			return errors.New(i18n.Textf("拒绝不安全的更新包下载重定向: %s", "Rejected unsafe update package download redirect: %s", nextReq.URL))
		}
		return nil
	},
})

func closeUpdateIdleConnections() {
	if httpClientForUpdates != nil {
		httpClientForUpdates.CloseIdleConnections()
	}
}

type AppInfo = updatecore.AppInfo

type UpdateInfo = updatecore.UpdateInfo

type UpdateInstallResult = updatecore.UpdateInstallResult

type githubRelease = updatecore.Release
type githubReleaseAsset = updatecore.ReleaseAsset
type updateManifest = updatecore.Manifest
type updateManifestAsset = updatecore.ManifestAsset

func AppVersion() string {
	if strings.TrimSpace(version) == "" {
		return "1.0"
	}
	return strings.TrimSpace(version)
}

func appVersion() string {
	return AppVersion()
}

func appInfoPayload() AppInfo {
	return appInfoPayloadFor(DefaultInstallMode(runtime.GOOS))
}

func appInfoPayloadFor(installMode string) AppInfo {
	if strings.TrimSpace(installMode) == "" {
		installMode = DefaultInstallMode(runtime.GOOS)
	}
	return AppInfo{
		CurrentVersion: AppVersion(),
		InstallMode:    installMode,
		Platform:       runtime.GOOS + "/" + runtime.GOARCH,
		ReleaseURL:     ReleasePageURL,
	}
}

func checkGitHubReleaseForUpdate(ctx context.Context) (UpdateInfo, error) {
	return checkGitHubReleaseForUpdateWithInstallMode(ctx, DefaultInstallMode(runtime.GOOS))
}

func checkGitHubReleaseForUpdateWithInstallMode(ctx context.Context, installMode string) (UpdateInfo, error) {
	_, info, err := latestReleaseUpdateInfoWithInstallMode(ctx, installMode)
	return info, err
}

func resolveGitHubReleaseUpdate(ctx context.Context) (UpdateInfo, error) {
	return resolveGitHubReleaseUpdateWithInstallMode(ctx, DefaultInstallMode(runtime.GOOS))
}

func resolveGitHubReleaseUpdateWithInstallMode(ctx context.Context, installMode string) (UpdateInfo, error) {
	release, info, err := latestReleaseUpdateInfoWithInstallMode(ctx, installMode)
	if err != nil {
		return UpdateInfo{}, err
	}
	if !info.UpdateAvailable || !info.PlatformSupported {
		return info, nil
	}
	asset, err := selectReleaseAssetWithInstallMode(ctx, release, installMode)
	if err != nil {
		return info, err
	}
	sha256Hex, err := updatecore.ParseSHA256Digest(asset.SHA256)
	if err != nil {
		return info, err
	}
	info.AssetName = asset.Name
	info.DownloadURL = asset.DownloadURL
	info.DockerImage = asset.DockerImage
	info.SHA256 = sha256Hex
	info.InstallMode = FirstNonEmpty(asset.InstallMode, info.InstallMode)
	return info, nil
}

func latestReleaseUpdateInfoWithInstallMode(ctx context.Context, installMode string) (githubRelease, UpdateInfo, error) {
	release, err := fetchLatestGitHubRelease(ctx)
	if err != nil {
		return githubRelease{}, UpdateInfo{}, err
	}
	return release, updateInfoFromReleaseWithInstallMode(release, installMode), nil
}

func updateInfoFromReleaseWithInstallMode(release githubRelease, installMode string) UpdateInfo {
	if strings.TrimSpace(installMode) == "" {
		installMode = DefaultInstallMode(runtime.GOOS)
	}
	return updatecore.UpdateInfoFromRelease(release, AppVersion(), ReleasePageURL, runtime.GOOS+"/"+runtime.GOARCH, installMode)
}

func doOfficialMetadataRequest(ctx context.Context, rawURL, accept string) (*http.Response, context.CancelFunc, error) {
	if !updatecore.IsOfficialMetadataURL(rawURL) {
		return nil, nil, errors.New(i18n.Textf("拒绝非官方更新元数据地址: %s", "Rejected unofficial update metadata URL: %s", rawURL))
	}
	requestCtx, cancel := context.WithTimeout(ctx, updateMetadataTimeout)
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	if strings.TrimSpace(accept) != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "CFST-GUI/"+appVersion())
	var transport http.RoundTripper
	if httpClientForUpdates != nil {
		transport = httpClientForUpdates.Transport
	}
	metadataClient := &http.Client{
		Transport: transport,
		CheckRedirect: func(nextReq *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New(i18n.Text("更新元数据重定向次数过多", "Too many update metadata redirects"))
			}
			if !updatecore.IsOfficialMetadataURL(nextReq.URL.String()) {
				return errors.New(i18n.Textf("拒绝重定向到非官方更新地址: %s", "Rejected redirect to unofficial update URL: %s", nextReq.URL.String()))
			}
			return nil
		},
	}
	res, err := metadataClient.Do(req)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	return res, cancel, nil
}

func fetchLatestGitHubRelease(ctx context.Context) (githubRelease, error) {
	res, cancel, err := doOfficialMetadataRequest(ctx, githubLatestReleaseAPI, "application/vnd.github+json")
	if err != nil {
		return githubRelease{}, err
	}
	defer cancel()
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return githubRelease{}, errors.New(i18n.Textf("GitHub Releases 返回状态 %s", "GitHub Releases returned status %s", res.Status))
	}
	var release githubRelease
	if err := json.NewDecoder(io.LimitReader(res.Body, maxUpdateMetadataBytes)).Decode(&release); err != nil {
		return githubRelease{}, err
	}
	if strings.TrimSpace(release.TagName) == "" {
		return githubRelease{}, errors.New(i18n.Text("GitHub Release 缺少 tag_name", "GitHub Release is missing tag_name"))
	}
	if release.HTMLURL == "" {
		release.HTMLURL = releasePageURL
	}
	return release, nil
}

func selectReleaseAsset(ctx context.Context, release githubRelease) (updateManifestAsset, error) {
	return selectReleaseAssetWithInstallMode(ctx, release, DefaultInstallMode(runtime.GOOS))
}

func selectReleaseAssetWithInstallMode(ctx context.Context, release githubRelease, installMode string) (updateManifestAsset, error) {
	if strings.TrimSpace(installMode) == "" {
		installMode = DefaultInstallMode(runtime.GOOS)
	}
	assetMap := releaseAssetMap(release.Assets)
	if manifestAsset, ok := assetMap[updatecore.UpdateManifestName]; ok && manifestAsset.BrowserDownloadURL != "" {
		manifest, err := fetchUpdateManifest(ctx, manifestAsset.BrowserDownloadURL)
		if err != nil {
			return updateManifestAsset{}, err
		}
		if selected, ok := MatchManifestAssetForTargetWithInstallMode(manifest, runtime.GOOS, runtime.GOARCH, installMode); ok {
			safeName, err := updatecore.ValidateAssetFileName(selected.Name)
			if err != nil {
				return updateManifestAsset{}, err
			}
			selected.Name = safeName
			selected.DockerImage = strings.TrimSpace(manifest.DockerImage)
			if selected.DownloadURL == "" {
				if releaseAsset, exists := assetMap[selected.Name]; exists {
					selected.DownloadURL = releaseAsset.BrowserDownloadURL
				}
			}
			if selected.DownloadURL == "" {
				selected.DownloadURL = latestAssetDownloadURL(selected.Name)
			}
			if !updatecore.IsOfficialMetadataURL(selected.DownloadURL) {
				return updateManifestAsset{}, errors.New(i18n.Textf("更新包下载地址不受信任: %s", "Untrusted update package download URL: %s", selected.DownloadURL))
			}
			sha256Hex, err := updatecore.ParseSHA256Digest(selected.SHA256)
			if err != nil {
				if releaseAsset, exists := assetMap[selected.Name]; exists {
					sha256Hex, err = updatecore.ParseSHA256Digest(releaseAsset.Digest)
				}
			}
			if err != nil {
				return updateManifestAsset{}, fmt.Errorf("%s: %w", i18n.Textf("更新资产 %s 缺少有效的官方 SHA256 校验值", "Update asset %s is missing a valid official SHA256 checksum", selected.Name), err)
			}
			selected.SHA256 = sha256Hex
			return selected, nil
		}
		return updateManifestAsset{}, errors.New(i18n.Textf("更新 manifest 没有匹配当前平台 %s/%s 的资产", "Update manifest has no matching asset for platform %s/%s", runtime.GOOS, runtime.GOARCH))
	}

	rawName := defaultReleaseAssetName(runtime.GOOS, runtime.GOARCH)
	asset, ok := assetMap[rawName]
	name, err := updatecore.ValidateAssetFileName(FirstNonEmpty(asset.Name, rawName))
	if err != nil {
		return updateManifestAsset{}, err
	}
	downloadURL := ""
	if ok {
		downloadURL = strings.TrimSpace(asset.BrowserDownloadURL)
	}
	if downloadURL == "" {
		downloadURL = latestAssetDownloadURL(name)
	}
	if !updatecore.IsOfficialMetadataURL(downloadURL) {
		return updateManifestAsset{}, errors.New(i18n.Textf("更新包下载地址不受信任: %s", "Untrusted update package download URL: %s", downloadURL))
	}
	sha256Hex := ""
	if strings.TrimSpace(asset.Digest) != "" {
		sha256Hex, err = updatecore.ParseSHA256Digest(asset.Digest)
		if err != nil {
			return updateManifestAsset{}, fmt.Errorf("%s: %w", i18n.Textf("更新资产 %s 缺少有效的官方 SHA256 校验值", "Update asset %s is missing a valid official SHA256 checksum", name), err)
		}
	}
	return updateManifestAsset{
		DownloadURL: downloadURL,
		GoArch:      runtime.GOARCH,
		GoOS:        runtime.GOOS,
		InstallMode: installMode,
		Name:        name,
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		SHA256:      sha256Hex,
	}, nil
}

func fetchUpdateManifest(ctx context.Context, manifestURL string) (updateManifest, error) {
	res, cancel, err := doOfficialMetadataRequest(ctx, manifestURL, "application/json")
	if err != nil {
		return updateManifest{}, err
	}
	defer cancel()
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return updateManifest{}, errors.New(i18n.Textf("更新 manifest 返回状态 %s (%s)", "Update manifest returned status %s (%s)", res.Status, manifestURL))
	}
	var manifest updateManifest
	if err := json.NewDecoder(io.LimitReader(res.Body, maxUpdateMetadataBytes)).Decode(&manifest); err != nil {
		return updateManifest{}, err
	}
	return manifest, nil
}

func matchManifestAsset(manifest updateManifest) (updateManifestAsset, bool) {
	return MatchManifestAssetForTargetWithInstallMode(manifest, runtime.GOOS, runtime.GOARCH, DefaultInstallMode(runtime.GOOS))
}

func matchManifestAssetForTarget(manifest updateManifest, targetOS, targetArch string) (updateManifestAsset, bool) {
	return MatchManifestAssetForTargetWithInstallMode(manifest, targetOS, targetArch, updatecore.DefaultInstallMode(targetOS))
}

func MatchManifestAssetForTargetWithInstallMode(manifest updateManifest, targetOS, targetArch, fallbackInstallMode string) (updateManifestAsset, bool) {
	return updatecore.MatchManifestAsset(manifest, targetOS, targetArch, fallbackInstallMode)
}

func matchManifestAssetForTargetWithInstallMode(manifest updateManifest, targetOS, targetArch, fallbackInstallMode string) (updateManifestAsset, bool) {
	return MatchManifestAssetForTargetWithInstallMode(manifest, targetOS, targetArch, fallbackInstallMode)
}

func releaseAssetMap(assets []githubReleaseAsset) map[string]githubReleaseAsset {
	return updatecore.ReleaseAssetMap(assets)
}

func defaultReleaseAssetName(goos, goarch string) string {
	return updatecore.DefaultReleaseAssetName(goos, goarch)
}

func latestAssetDownloadURL(assetName string) string {
	return updatecore.LatestAssetDownloadURL(assetName)
}

func DefaultInstallMode(goos string) string {
	return updatecore.DefaultInstallMode(goos)
}

func defaultInstallMode(goos string) string {
	return DefaultInstallMode(goos)
}

func compareSemver(left, right string) int {
	return updatecore.CompareVersions(left, right)
}

func normalizeDisplayVersion(value string) string {
	return updatecore.NormalizeVersion(value)
}

func FirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
