package host

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		left  string
		want  int
		right string
	}{
		{left: "v1.0.0", want: 0, right: "1.0"},
		{left: "1.0.1", want: 1, right: "1.0.0"},
		{left: "v2.0", want: 1, right: "1.9.9"},
		{left: "1.0.0", want: -1, right: "1.1"},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.left, tc.right); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.left, tc.right, got, tc.want)
		}
	}
}

func TestLatestAssetDownloadURL(t *testing.T) {
	got := latestAssetDownloadURL("cfst-gui-linux-amd64.tar.gz")
	want := "https://github.com/axuitomo/CFST-GUI/releases/latest/download/cfst-gui-linux-amd64.tar.gz"
	if got != want {
		t.Fatalf("latestAssetDownloadURL() = %q, want %q", got, want)
	}
}

func TestSelectReleaseAssetFromManifest(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()
	validSHA := strings.Repeat("a1", 32)
	requests := []string{}
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests = append(requests, req.URL.String())
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body: io.NopCloser(strings.NewReader(`{
					"docker_image": "ghcr.io/axuitomo/cfst-gui:1.1.0",
					"assets": [
						{"goos":"plan9","goarch":"amd64","name":"skip","download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/skip","sha256":"bad"},
						{"goos":"` + runtime.GOOS + `","goarch":"` + runtime.GOARCH + `","name":"matched","download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/matched","sha256":"` + validSHA + `","install_mode":"manual"}
					]
				}`)),
				Header: make(http.Header),
			}, nil
		}),
	}

	manifestURL := "https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json"
	asset, err := selectReleaseAsset(t.Context(), githubRelease{
		Assets: []githubReleaseAsset{
			{Name: updateManifestName, BrowserDownloadURL: manifestURL},
			{Name: "matched", BrowserDownloadURL: "https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/fallback"},
		},
		TagName: "v1.1.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if asset.Name != "matched" || asset.DownloadURL != "https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/matched" || asset.SHA256 != validSHA {
		t.Fatalf("unexpected asset: %#v", asset)
	}
	if asset.DockerImage != "ghcr.io/axuitomo/cfst-gui:1.1.0" {
		t.Fatalf("manifest docker image was not preserved: %#v", asset)
	}
	if len(requests) != 1 || requests[0] != manifestURL {
		t.Fatalf("manifest should only be fetched directly from official URL, got %#v", requests)
	}
}

func TestCheckGitHubReleaseForUpdate(t *testing.T) {
	oldClient := httpClientForUpdates
	oldVersion := version
	requests := []string{}
	defer func() {
		httpClientForUpdates = oldClient
		version = oldVersion
	}()
	version = "1.0"
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests = append(requests, req.URL.Path)
			var body string
			switch req.URL.Path {
			case "/repos/axuitomo/CFST-GUI/releases/latest":
				body = `{"tag_name":"v1.1.0","name":"CFST-GUI 1.1.0","html_url":"https://github.com/axuitomo/CFST-GUI/releases/tag/v1.1.0","assets":[{"name":"cfst-gui-update-manifest.json","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json"},{"name":"matched","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/matched"}]}`
			default:
				t.Fatalf("unexpected URL: %s", req.URL.String())
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	info, err := checkGitHubReleaseForUpdate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "1.1.0" || !info.PlatformSupported {
		t.Fatalf("unexpected update info: %#v", info)
	}
	if info.AssetName != "" || info.DownloadURL != "" || info.SHA256 != "" {
		t.Fatalf("check should not resolve install asset: %#v", info)
	}
	if len(requests) != 1 || requests[0] != "/repos/axuitomo/CFST-GUI/releases/latest" {
		t.Fatalf("check should only request latest release, got %#v", requests)
	}
}

func TestResolveGitHubReleaseUpdate(t *testing.T) {
	oldClient := httpClientForUpdates
	oldVersion := version
	defer func() {
		httpClientForUpdates = oldClient
		version = oldVersion
	}()
	version = "1.0"
	validSHA := strings.Repeat("b2", 32)
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			var body string
			switch req.URL.Path {
			case "/repos/axuitomo/CFST-GUI/releases/latest":
				body = `{"tag_name":"v1.1.0","name":"CFST-GUI 1.1.0","html_url":"https://github.com/axuitomo/CFST-GUI/releases/tag/v1.1.0","assets":[{"name":"cfst-gui-update-manifest.json","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json"},{"name":"matched","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/matched"}]}`
			case "/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json":
				body = `{"docker_image":"ghcr.io/axuitomo/cfst-gui:1.1.0","assets":[{"goos":"` + runtime.GOOS + `","goarch":"` + runtime.GOARCH + `","name":"matched","sha256":"` + validSHA + `","install_mode":"manual"}]}`
			default:
				t.Fatalf("unexpected URL: %s", req.URL.String())
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
			}, nil
		}),
	}

	info, err := resolveGitHubReleaseUpdate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "1.1.0" || info.AssetName != "matched" {
		t.Fatalf("unexpected update info: %#v", info)
	}
	if info.DownloadURL != "https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/matched" {
		t.Fatalf("manifest asset should inherit release download URL, got %q", info.DownloadURL)
	}
	if info.SHA256 != validSHA {
		t.Fatalf("unexpected sha256: got %q, want %q", info.SHA256, validSHA)
	}
	if info.DockerImage != "ghcr.io/axuitomo/cfst-gui:1.1.0" {
		t.Fatalf("manifest docker image should be returned, got %q", info.DockerImage)
	}
}

func TestResolveGitHubReleaseUpdateRejectsUntrustedManifestAndEmptySHA(t *testing.T) {
	oldClient := httpClientForUpdates
	oldVersion := version
	defer func() {
		httpClientForUpdates = oldClient
		version = oldVersion
	}()
	version = "1.0"

	t.Run("rejects third-party manifest URL without contacting mirrors", func(t *testing.T) {
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "api.github.com" {
					t.Fatalf("should not contact non-official host %s", req.URL.String())
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.1.0","assets":[{"name":"cfst-gui-update-manifest.json","browser_download_url":"https://ghproxy.vip/manifest.json"}]}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		if _, err := resolveGitHubReleaseUpdate(t.Context()); err == nil {
			t.Fatal("expected error for non-official manifest URL")
		}
	})

	t.Run("rejects redirect to non-official manifest host", func(t *testing.T) {
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "api.github.com" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Status:     "200 OK",
						Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.1.0","assets":[{"name":"cfst-gui-update-manifest.json","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json"}]}`)),
						Header:     make(http.Header),
					}, nil
				}
				if req.URL.Host == "github.com" {
					header := make(http.Header)
					header.Set("Location", "https://evil.example/manifest.json")
					return &http.Response{
						StatusCode: http.StatusFound,
						Status:     "302 Found",
						Body:       io.NopCloser(strings.NewReader("")),
						Header:     header,
					}, nil
				}
				t.Fatalf("unexpected redirected request to %s", req.URL.String())
				return nil, nil
			}),
		}
		if _, err := resolveGitHubReleaseUpdate(t.Context()); err == nil {
			t.Fatal("expected error when manifest redirects to non-official host")
		}
	})

	t.Run("falls back to official asset digest and rejects empty digest", func(t *testing.T) {
		validSHA := strings.Repeat("c3", 32)
		assetName := defaultReleaseAssetName(runtime.GOOS, runtime.GOARCH)
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.1.0","assets":[{"name":"` + assetName + `","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/` + assetName + `","digest":"sha256:` + validSHA + `"}]}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		info, err := resolveGitHubReleaseUpdate(t.Context())
		if err != nil {
			t.Fatalf("expected official release digest to satisfy SHA256: %v", err)
		}
		if info.SHA256 != validSHA {
			t.Fatalf("SHA256 = %q, want %q", info.SHA256, validSHA)
		}

		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.1.0","assets":[]}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		if _, err := resolveGitHubReleaseUpdate(t.Context()); err == nil {
			t.Fatal("expected resolveGitHubReleaseUpdate to fail without official SHA256")
		}
	})

	t.Run("rejects unsafe manifest asset name", func(t *testing.T) {
		validSHA := strings.Repeat("d4", 32)
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host == "api.github.com" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Status:     "200 OK",
						Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.1.0","assets":[{"name":"cfst-gui-update-manifest.json","browser_download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/cfst-gui-update-manifest.json"}]}`)),
						Header:     make(http.Header),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"assets":[{"goos":"` + runtime.GOOS + `","goarch":"` + runtime.GOARCH + `","name":"../evil.exe","download_url":"https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/evil.exe","sha256":"` + validSHA + `"}]}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		if _, err := resolveGitHubReleaseUpdate(t.Context()); err == nil {
			t.Fatal("expected unsafe asset name to be rejected")
		}
	})
}

func TestUpdateMetadataRequestsUseShortTimeout(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()

	assertMetadataDeadline := func(t *testing.T, req *http.Request) {
		t.Helper()
		deadline, ok := req.Context().Deadline()
		if !ok {
			t.Fatalf("metadata request for %s has no context deadline", req.URL.String())
		}
		remaining := time.Until(deadline)
		if remaining <= 0 || remaining > updateMetadataTimeout {
			t.Fatalf("metadata request timeout = %s, want within %s", remaining, updateMetadataTimeout)
		}
	}

	t.Run("latest release", func(t *testing.T) {
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				assertMetadataDeadline(t, req)
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v1.0.0","html_url":"https://github.com/axuitomo/CFST-GUI/releases/tag/v1.0.0"}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		if _, err := fetchLatestGitHubRelease(t.Context()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("manifest", func(t *testing.T) {
		httpClientForUpdates = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				assertMetadataDeadline(t, req)
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader(`{"assets":[]}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
		if _, err := fetchUpdateManifest(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.0.0/cfst-gui-update-manifest.json"); err != nil {
			t.Fatal(err)
		}
	})
}

func TestUpdateHTTPClientDoesNotUseEnvironmentProxy(t *testing.T) {
	transport, ok := httpClientForUpdates.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("update transport = %T, want *http.Transport", httpClientForUpdates.Transport)
	}
	if transport.Proxy != nil {
		t.Fatal("update HTTP client should not use environment proxy")
	}
}

func TestDownloadFileRacesAcrossMirrors(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()
	body := []byte("cfst")
	sum := sha256.Sum256(body)
	attempts := make(chan string, 4)
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			attempts <- req.URL.Host
			switch req.URL.Host {
			case "ghproxy.vip":
				<-req.Context().Done()
				return nil, req.Context().Err()
			case "gh.3w.pm":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(bytes.NewReader(body)),
					Header:     make(http.Header),
				}, nil
			default:
				<-req.Context().Done()
				return nil, req.Context().Err()
			}
		}),
	}
	path := filepath.Join(t.TempDir(), "asset.bin")
	if err := downloadFile(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin", path, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded body = %q, want %q", got, body)
	}
	assertNoUpdatePartFiles(t, filepath.Dir(path))
	seen := map[string]bool{}
	for len(seen) < 4 {
		select {
		case host := <-attempts:
			seen[host] = true
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for racing attempts, saw %#v", seen)
		}
	}
	for _, host := range []string{"ghproxy.vip", "gh.3w.pm", "gh.ddlc.top", "github.com"} {
		if !seen[host] {
			t.Fatalf("missing racing attempt for %s: %#v", host, seen)
		}
	}
}

func TestDownloadFileSkipsChecksumMismatch(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()
	body := []byte("correct")
	sum := sha256.Sum256(body)
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "ghproxy.vip":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(strings.NewReader("wrong")),
					Header:     make(http.Header),
				}, nil
			case "gh.3w.pm":
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(bytes.NewReader(body)),
					Header:     make(http.Header),
				}, nil
			default:
				<-req.Context().Done()
				return nil, req.Context().Err()
			}
		}),
	}
	path := filepath.Join(t.TempDir(), "asset.bin")
	if err := downloadFile(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin", path, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("downloaded body = %q, want %q", got, body)
	}
	assertNoUpdatePartFiles(t, filepath.Dir(path))
}

func TestDownloadFileAllFailuresCleansTempFiles(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusBadGateway,
				Status:     "502 Bad Gateway",
				Body:       io.NopCloser(strings.NewReader("bad gateway")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "asset.bin")
	if err := downloadFile(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin", path, strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected download failure")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target path exists after failure: %v", err)
	}
	assertNoUpdatePartFiles(t, dir)
}

func TestDownloadAndInstallUpdateRejectsMissingSHAOrUnsafePath(t *testing.T) {
	oldClient := httpClientForUpdates
	defer func() { httpClientForUpdates = oldClient }()
	called := false
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			called = true
			return nil, errors.New("should not perform network request")
		}),
	}
	validInfo := UpdateInfo{
		InstallMode: "manual",
		AssetName:   "asset.bin",
		DownloadURL: "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin",
		SHA256:      strings.Repeat("e", 64),
	}

	noSHA := validInfo
	noSHA.SHA256 = ""
	if _, err := downloadAndInstallUpdate(t.Context(), noSHA, t.TempDir()); err == nil {
		t.Fatal("expected empty SHA256 to be rejected")
	}

	badName := validInfo
	badName.AssetName = "../../evil.exe"
	if _, err := downloadAndInstallUpdate(t.Context(), badName, t.TempDir()); err == nil {
		t.Fatal("expected unsafe AssetName to be rejected")
	}

	badURL := validInfo
	badURL.DownloadURL = "https://evil.example/asset.bin"
	if _, err := downloadAndInstallUpdate(t.Context(), badURL, t.TempDir()); err == nil {
		t.Fatal("expected untrusted DownloadURL to be rejected")
	}
	if called {
		t.Fatal("network request should not start when update metadata fails validation")
	}
	if updateDownloadTimeout < 5*time.Minute {
		t.Fatalf("updateDownloadTimeout = %s, want >= 5m", updateDownloadTimeout)
	}
}

func assertNoUpdatePartFiles(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.part"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files were not cleaned: %#v", matches)
	}
}

func TestSelectReleaseAssetFallsBackToLatestRedirect(t *testing.T) {
	asset, err := selectReleaseAsset(t.Context(), githubRelease{
		Assets:  []githubReleaseAsset{},
		TagName: "v1.1.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	name := defaultReleaseAssetName(runtime.GOOS, runtime.GOARCH)
	if asset.Name != name || asset.DownloadURL != latestAssetDownloadURL(name) {
		t.Fatalf("unexpected latest fallback asset: %#v", asset)
	}
}

func TestSelectReleaseAssetRejectsMalformedFallbackDigest(t *testing.T) {
	name := defaultReleaseAssetName(runtime.GOOS, runtime.GOARCH)
	_, err := selectReleaseAsset(t.Context(), githubRelease{
		Assets: []githubReleaseAsset{
			{
				Name:               name,
				BrowserDownloadURL: "https://github.com/axuitomo/CFST-GUI/releases/download/v1.1.0/" + name,
				Digest:             "sha256:bad",
			},
		},
		TagName: "v1.1.0",
	})
	if err == nil {
		t.Fatal("expected malformed fallback asset digest to fail")
	}
}

func TestMatchManifestAssetForTargetLinuxArchitectures(t *testing.T) {
	manifest := updateManifest{
		Assets: []updateManifestAsset{
			{Name: "cfst-gui-linux-amd64.tar.gz", GoOS: "linux", GoArch: "amd64", SHA256: "amd", InstallMode: "docker_compose"},
			{Name: "cfst-gui-linux-arm64.tar.gz", Platform: "linux/arm64", SHA256: "arm"},
		},
	}

	amd64Asset, ok := matchManifestAssetForTarget(manifest, "linux", "amd64")
	if !ok {
		t.Fatal("expected amd64 asset match")
	}
	if amd64Asset.Name != "cfst-gui-linux-amd64.tar.gz" || amd64Asset.Platform != "linux/amd64" || amd64Asset.InstallMode != "docker_compose" {
		t.Fatalf("unexpected amd64 asset: %#v", amd64Asset)
	}

	arm64Asset, ok := matchManifestAssetForTarget(manifest, "linux", "arm64")
	if !ok {
		t.Fatal("expected arm64 asset match")
	}
	if arm64Asset.Name != "cfst-gui-linux-arm64.tar.gz" || arm64Asset.GoOS != "linux" || arm64Asset.GoArch != "arm64" || arm64Asset.InstallMode != "replace_binary" {
		t.Fatalf("unexpected arm64 asset: %#v", arm64Asset)
	}
}

func TestMatchManifestAssetForTargetWithInstallModeUsesRuntimeFallback(t *testing.T) {
	manifest := updateManifest{
		Assets: []updateManifestAsset{
			{Name: "cfst-gui-linux-arm64.tar.gz", Platform: "linux/arm64", SHA256: "arm"},
		},
	}

	asset, ok := matchManifestAssetForTargetWithInstallMode(manifest, "linux", "arm64", "docker_compose")
	if !ok {
		t.Fatal("expected linux arm64 asset match")
	}
	if asset.InstallMode != "docker_compose" {
		t.Fatalf("expected runtime install mode fallback, got %#v", asset)
	}
}

func TestMatchManifestAssetForTargetAndroidArchitectures(t *testing.T) {
	manifest := updateManifest{
		Assets: []updateManifestAsset{
			{Name: "cfst-gui-android-release.apk", GoOS: "android", GoArch: "universal", Platform: "android", SHA256: "uni"},
			{Name: "cfst-gui-android-arm64-v8a-release.apk", GoOS: "android", GoArch: "arm64", Platform: "android", SHA256: "arm64"},
			{Name: "cfst-gui-android-armeabi-v7a-release.apk", GoOS: "android", GoArch: "arm", Platform: "android", SHA256: "armv7"},
		},
	}

	androidAsset, ok := matchManifestAssetForTarget(manifest, "android", "arm64")
	if !ok {
		t.Fatal("expected android arm64 asset match")
	}
	if androidAsset.Name != "cfst-gui-android-arm64-v8a-release.apk" {
		t.Fatalf("unexpected android asset: %#v", androidAsset)
	}
}

func TestDefaultReleaseAssetNameLinuxArchitectures(t *testing.T) {
	if got := defaultReleaseAssetName("linux", "amd64"); got != "cfst-gui-linux-amd64.tar.gz" {
		t.Fatalf("defaultReleaseAssetName(linux, amd64) = %q", got)
	}
	if got := defaultReleaseAssetName("linux", "arm64"); got != "cfst-gui-linux-arm64.tar.gz" {
		t.Fatalf("defaultReleaseAssetName(linux, arm64) = %q", got)
	}
}

func TestDefaultReleaseAssetNameAndroid(t *testing.T) {
	if got := defaultReleaseAssetName("android", "arm64"); got != "cfst-gui-android-arm64-v8a-release.apk" {
		t.Fatalf("defaultReleaseAssetName(android, arm64) = %q", got)
	}
}

func TestDefaultReleaseAssetNameWindowsUsesEXE(t *testing.T) {
	if got := defaultReleaseAssetName("windows", "amd64"); got != "cfst-gui-windows-amd64.exe" {
		t.Fatalf("defaultReleaseAssetName(windows, amd64) = %q", got)
	}
	if got := defaultInstallMode("windows"); got != "windows_exe" {
		t.Fatalf("defaultInstallMode(windows) = %q", got)
	}
}

func TestVerifySHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "asset.bin")
	body := []byte("cfst-gui")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if err := verifySHA256(path, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if err := verifySHA256(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("expected checksum mismatch")
	}
	if err := verifySHA256(path, ""); err == nil {
		t.Fatal("expected empty checksum to fail verification")
	}
}

func TestBuildInstallScripts(t *testing.T) {
	curlyPath := "C:\\Temp\\O\u2019Hara\\cfst.exe"
	cmd := buildWindowsInstallerCommand(curlyPath, 1234)
	script := cmd.Args[len(cmd.Args)-1]
	if !strings.Contains(script, "Start-Process") || !strings.Contains(script, "Remove-Item") || !strings.Contains(script, "$env:CFST_UPDATE_PATH") || !strings.Contains(script, "$env:CFST_OWNER_PID") {
		t.Fatalf("unexpected windows cleanup script: %s", script)
	}
	if strings.Contains(script, "O\u2019Hara") || strings.Contains(script, "1234") {
		t.Fatalf("windows cleanup script must not interpolate path or PID: %s", script)
	}
	var gotPath, gotPID string
	for _, entry := range cmd.Env {
		if value, ok := strings.CutPrefix(entry, "CFST_UPDATE_PATH="); ok {
			gotPath = value
		}
		if value, ok := strings.CutPrefix(entry, "CFST_OWNER_PID="); ok {
			gotPID = value
		}
	}
	if gotPath != curlyPath || gotPID != "1234" {
		t.Fatalf("cmd.Env values = (%q, %q), want (%q, %q)", gotPath, gotPID, curlyPath, "1234")
	}
	unixScript := buildUnixReplaceScript("/opt/cfst-gui/cfst-gui", "/tmp/cfst-gui", "/tmp/cfst-gui-linux-amd64.tar.gz", 1234)
	if !strings.Contains(unixScript, "chmod +x") || !strings.Contains(unixScript, "mv -f") || !strings.Contains(unixScript, "rm -f '/tmp/cfst-gui-linux-amd64.tar.gz'") || !strings.Contains(unixScript, "owner_pid=1234") || !strings.Contains(unixScript, `kill -0 "$owner_pid"`) || !strings.Contains(unixScript, `mv -f "$backup" "$current_exe"`) {
		t.Fatalf("unexpected unix script: %s", unixScript)
	}
}

func TestBuildDarwinReplaceScriptUsesDittoAndRollback(t *testing.T) {
	script := buildDarwinReplaceScript("/Applications/CFST-GUI.app", "/tmp/new/CFST-GUI.app", "/tmp/extract", "/tmp/update.zip", 1234)
	for _, want := range []string{
		`ditto '/tmp/new/CFST-GUI.app' "$staging"`,
		`mv "$app_root" "$backup"`,
		`mv "$staging" "$app_root"`,
		`mv "$backup" "$app_root"`,
		`rm -rf '/tmp/extract'`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("darwin replace script missing %q: %s", want, script)
		}
	}
	if strings.Contains(script, "cp -R") {
		t.Fatalf("darwin replace script must not use cp -R: %s", script)
	}
}

func TestEnsureWritableTarget(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "cfst-gui")
	if err := os.WriteFile(filePath, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensureWritableTarget(filePath); err != nil {
		t.Fatal(err)
	}
	if err := ensureWritableTarget(dir); err != nil {
		t.Fatal(err)
	}
}

func TestBuildUnixReplaceScriptKeepsReplacementUntilCopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script execution is only checked on Unix-like hosts")
	}
	dir := t.TempDir()
	currentExe := filepath.Join(dir, "current")
	replacement := filepath.Join(dir, "replacement")
	if err := os.WriteFile(currentExe, []byte("#!/usr/bin/env sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacement, []byte("#!/usr/bin/env sh\n# updated\nexit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	downloadedPackage := filepath.Join(dir, "cfst-gui-linux-amd64.tar.gz")
	if err := os.WriteFile(downloadedPackage, []byte("package"), 0o600); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(dir, "update.sh")
	if err := os.WriteFile(scriptPath, []byte(buildUnixReplaceScript(currentExe, replacement, downloadedPackage, 0)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("sh", scriptPath).Run(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(currentExe)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "#!/usr/bin/env sh\n# updated\nexit 0\n" {
		t.Fatalf("replacement did not copy expected content: %q", string(body))
	}
	if _, err := os.Stat(replacement); !os.IsNotExist(err) {
		t.Fatalf("replacement should be removed after script, stat err=%v", err)
	}
	if _, err := os.Stat(downloadedPackage); !os.IsNotExist(err) {
		t.Fatalf("downloaded package should be removed after script, stat err=%v", err)
	}
}

func TestArchiveHelpers(t *testing.T) {
	dir := t.TempDir()
	tarGzPath := filepath.Join(dir, "linux.tar.gz")
	if err := writeTestTarGz(tarGzPath, "cfst-gui", []byte("binary")); err != nil {
		t.Fatal(err)
	}
	extracted, cleanup, err := extractLinuxBinary(tarGzPath)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(extracted) != "cfst-gui" {
		t.Fatalf("unexpected extracted binary: %s", extracted)
	}

	zipPath := filepath.Join(dir, "darwin.zip")
	if err := writeTestZip(zipPath, "CFST-GUI.app/Contents/MacOS/cfst-gui", []byte("binary")); err != nil {
		t.Fatal(err)
	}
	unzipDir := filepath.Join(dir, "zip")
	if err := unzip(zipPath, unzipDir); err != nil {
		t.Fatal(err)
	}
	app, err := findFirstAppBundle(unzipDir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(app) != "CFST-GUI.app" {
		t.Fatalf("unexpected app bundle: %s", app)
	}
}

func TestUntarRejectsOversizedEntry(t *testing.T) {
	oldEntry, oldTotal := maxArchiveEntryBytes, maxArchiveTotalBytes
	maxArchiveEntryBytes = 16
	maxArchiveTotalBytes = 4096
	defer func() {
		maxArchiveEntryBytes, maxArchiveTotalBytes = oldEntry, oldTotal
	}()

	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "oversized.bin", Mode: 0o600, Size: 64}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write(make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(buffer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer gzipReader.Close()
	if _, err := untarRegularFiles(gzipReader, t.TempDir()); err == nil {
		t.Fatal("expected oversized entry rejection")
	} else if !strings.Contains(err.Error(), "单文件上限") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUntarRejectsOversizedTotal(t *testing.T) {
	oldEntry, oldTotal := maxArchiveEntryBytes, maxArchiveTotalBytes
	maxArchiveEntryBytes = 32
	maxArchiveTotalBytes = 24
	defer func() {
		maxArchiveEntryBytes, maxArchiveTotalBytes = oldEntry, oldTotal
	}()

	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, name := range []string{"a.bin", "b.bin"} {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 16}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(make([]byte, 16)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(buffer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer gzipReader.Close()
	if _, err := untarRegularFiles(gzipReader, t.TempDir()); err == nil {
		t.Fatal("expected oversized total rejection")
	} else if !strings.Contains(err.Error(), "总大小上限") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUnzipRejectsOversizedEntry(t *testing.T) {
	oldEntry, oldTotal := maxArchiveEntryBytes, maxArchiveTotalBytes
	maxArchiveEntryBytes = 16
	maxArchiveTotalBytes = 4096
	defer func() {
		maxArchiveEntryBytes, maxArchiveTotalBytes = oldEntry, oldTotal
	}()

	dir := t.TempDir()
	zipPath := filepath.Join(dir, "oversized.zip")
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create("oversized.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(make([]byte, 64)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := unzip(zipPath, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected oversized entry rejection")
	} else if !strings.Contains(err.Error(), "单文件上限") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUnzipSkipsEscapingEntries(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "traversal.zip")
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range []string{"../escaped.txt", "safe/inside.txt"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := unzip(zipPath, outDir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.txt")); err == nil {
		t.Fatal("zip entry escaped the target directory")
	}
	body, err := os.ReadFile(filepath.Join(outDir, "safe", "inside.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "safe/inside.txt" {
		t.Fatalf("unexpected entry content: %s", body)
	}
}

func TestUntarSkipsEscapingEntries(t *testing.T) {
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, name := range []string{"../escaped.txt", "safe/inside.txt"} {
		body := []byte(name)
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	gzipReader, err := gzip.NewReader(bytes.NewReader(buffer.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer gzipReader.Close()
	outDir := filepath.Join(t.TempDir(), "out")
	entries, err := untarRegularFiles(gzipReader, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(outDir), "escaped.txt")); err == nil {
		t.Fatal("tar entry escaped the target directory")
	}
	if len(entries) != 1 || filepath.Base(entries[0]) != "inside.txt" {
		t.Fatalf("unexpected extracted entries: %v", entries)
	}
}

func TestCleanupStaleUpdateFilesRemovesExpiredArtifactsAndKeepsFreshOnes(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
	writeFile := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := now.Add(-age)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		return path
	}
	oldPart := writeFile("cfst-gui.zip.0.part", 2*time.Hour)
	oldScript := writeFile("cfst-gui-update-123.sh", 2*time.Hour)
	freshPart := writeFile("cfst-gui.zip.1.part", 10*time.Minute)
	oldPkg := writeFile("cfst-gui-old.exe", 25*time.Hour)
	freshPkg := writeFile("cfst-gui-new.exe", 2*time.Hour)

	cleanupStaleUpdateFiles(dir, now)

	for _, removed := range []string{oldPart, oldScript, oldPkg} {
		if _, err := os.Stat(removed); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be deleted, stat err=%v", removed, err)
		}
	}
	for _, kept := range []string{freshPart, freshPkg} {
		if _, err := os.Stat(kept); err != nil {
			t.Fatalf("expected %s to be kept, stat err=%v", kept, err)
		}
	}
}

func TestDownloadFileRejectsOversizedBodyAndDoesNotOverwriteSymlink(t *testing.T) {
	oldClient := httpClientForUpdates
	oldMax := maxUpdateDownloadBytes
	maxUpdateDownloadBytes = 8
	defer func() {
		httpClientForUpdates = oldClient
		maxUpdateDownloadBytes = oldMax
	}()

	oversized := []byte("0123456789abcdef")
	sum := sha256.Sum256(oversized)
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Status:        "200 OK",
				ContentLength: -1,
				Body:          io.NopCloser(bytes.NewReader(oversized)),
				Header:        make(http.Header),
			}, nil
		}),
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "asset.bin")
	if err := downloadFile(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin", target, hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("expected oversized download to fail")
	}
	assertNoUpdatePartFiles(t, dir)

	maxUpdateDownloadBytes = 64
	small := []byte("ok")
	smallSum := sha256.Sum256(small)
	httpClientForUpdates = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Body:       io.NopCloser(bytes.NewReader(small)),
				Header:     make(http.Header),
			}, nil
		}),
	}
	victim := filepath.Join(t.TempDir(), "victim.txt")
	if err := os.WriteFile(victim, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := target + ".0.part"
	if err := os.Symlink(victim, linkPath); err == nil {
		if err := downloadFile(t.Context(), "https://github.com/axuitomo/CFST-GUI/releases/download/v1.7.1/asset.bin", target, hex.EncodeToString(smallSum[:])); err != nil {
			t.Fatalf("downloadFile failed: %v", err)
		}
		gotVictim, _ := os.ReadFile(victim)
		if string(gotVictim) != "untouched" {
			t.Fatalf("symlink victim was modified: %q", string(gotVictim))
		}
	}
}

func TestExtractLinuxBinaryPrefersExactName(t *testing.T) {
	dir := t.TempDir()
	tarGzPath := filepath.Join(dir, "linux.tar.gz")
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, name := range []string{"aaa-cfst-gui", "cfst-gui"} {
		body := []byte(name)
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tarGzPath, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	extracted, cleanup, err := extractLinuxBinary(tarGzPath)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(extracted) != "cfst-gui" {
		t.Fatalf("extracted binary = %s, want cfst-gui", extracted)
	}
}

func TestUnzipValidatesSymlinkTargets(t *testing.T) {
	for _, tc := range []struct {
		name       string
		linkTarget string
	}{
		{name: "absolute", linkTarget: "/etc/passwd"},
		{name: "escape", linkTarget: "../../outside"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			zipPath := filepath.Join(dir, "bad-link.zip")
			var buffer bytes.Buffer
			writer := zip.NewWriter(&buffer)
			hdr := &zip.FileHeader{Name: "app/link", Method: zip.Store}
			hdr.SetMode(os.ModeSymlink | 0o777)
			entry, err := writer.CreateHeader(hdr)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(tc.linkTarget)); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(zipPath, buffer.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := unzip(zipPath, filepath.Join(dir, "out")); err == nil {
				t.Fatalf("expected symlink target %q to be rejected", tc.linkTarget)
			}
		})
	}
	t.Run("safe relative symlink", func(t *testing.T) {
		dir := t.TempDir()
		zipPath := filepath.Join(dir, "ok-link.zip")
		var buffer bytes.Buffer
		writer := zip.NewWriter(&buffer)
		entry, err := writer.Create("app/target.txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = entry.Write([]byte("hello"))
		hdr := &zip.FileHeader{Name: "app/link.txt", Method: zip.Store}
		hdr.SetMode(os.ModeSymlink | 0o777)
		linkEntry, err := writer.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = linkEntry.Write([]byte("target.txt"))
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(zipPath, buffer.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		outDir := filepath.Join(dir, "out")
		if err := unzip(zipPath, outDir); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink creation unavailable on Windows: %v", err)
			}
			t.Fatal(err)
		}
		got, err := os.Readlink(filepath.Join(outDir, "app", "link.txt"))
		if err != nil || got != "target.txt" {
			t.Fatalf("symlink target = %q, err = %v", got, err)
		}
	})
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func writeTestTarGz(path, name string, body []byte) error {
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(body)),
	}); err != nil {
		return err
	}
	if _, err := tarWriter.Write(body); err != nil {
		return err
	}
	if err := tarWriter.Close(); err != nil {
		return err
	}
	if err := gzipWriter.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buffer.Bytes(), 0o600)
}

func writeTestZip(path, name string, body []byte) error {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create(name)
	if err != nil {
		return err
	}
	if _, err := file.Write(body); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buffer.Bytes(), 0o600)
}
