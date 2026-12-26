package colodict

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpcfg"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/httpclient"
	"github.com/axuitomo/CFST-GUI/internal/kernel/infra/i18n"
)

func defaultUpdateHTTPClient() *http.Client {
	return httpclient.NewClient(httpclient.Options{
		BlockLinkLocal:        true,
		DisableProxy:          true,
		Profile:               httpcfg.Resolve("", "", "", "", false),
		Protocol:              httpclient.ProtocolTCP,
		ResponseHeaderTimeout: 30 * time.Second,
	})
}

const (
	// updateAltSourceTimeout bounds the optional alternate naming source download.
	updateAltSourceTimeout = 20 * time.Second
	maxUpdateBodyBytes     = 64 << 20
)

type updateSourceDownload struct {
	key     string
	label   string
	raw     []byte
	url     string
	err     error
	timeout time.Duration
}

func fetchUpdateSources(ctx context.Context, client *http.Client, urlCandidates func(string) []string, sourceURL, locationsURL, locationsAltURL, countryURL string) ([]byte, []byte, []byte, []byte, []string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	sources := []updateSourceDownload{
		{key: "geofeed", label: "GEOFEED", url: sourceURL},
		{key: "locations", label: "COLO locations", url: locationsURL},
		{key: "country", label: "country", url: countryURL},
	}
	if strings.TrimSpace(locationsAltURL) != "" {
		// A third-party mirror must not stall the whole update, so bound this one.
		sources = append(sources, updateSourceDownload{
			key:     "locations_alt",
			label:   i18n.Text("备用 COLO locations", "Fallback COLO locations"),
			url:     locationsAltURL,
			timeout: updateAltSourceTimeout,
		})
	}
	results := make(chan updateSourceDownload, len(sources))
	for _, source := range sources {
		go func() {
			requestCtx := fetchCtx
			if source.timeout > 0 {
				var cancelSource context.CancelFunc
				requestCtx, cancelSource = context.WithTimeout(fetchCtx, source.timeout)
				defer cancelSource()
			}
			raw, err := fetchURL(requestCtx, client, urlCandidates, source.url, source.label)
			if err != nil {
				err = fmt.Errorf("%s: %w", i18n.Textf("%s 下载失败", "Failed to download %s", source.label), err)
			}
			source.raw = raw
			source.err = err
			results <- source
		}()
	}

	var geofeedRaw []byte
	var locationRaw []byte
	var locationAltRaw []byte
	var countryRaw []byte
	warnings := make([]string, 0, 2)
	for range sources {
		result := <-results
		if result.err != nil {
			if result.key == "geofeed" {
				return nil, nil, nil, nil, nil, result.err
			}
			warnings = append(warnings, i18n.Textf(
				"%v，处理词典时会使用上次本地文件或内置映射。",
				"%v; the previous local file or built-in mapping will be used when processing the dictionary.",
				result.err,
			))
			continue
		}
		switch result.key {
		case "geofeed":
			geofeedRaw = result.raw
		case "locations":
			locationRaw = result.raw
		case "locations_alt":
			locationAltRaw = result.raw
		case "country":
			countryRaw = result.raw
		}
	}
	if (len(locationRaw) == 0 && len(locationAltRaw) == 0) || len(countryRaw) == 0 {
		warnings = append(warnings, i18n.Text(
			"辅助 COLO 映射源未完整拉取；处理词典时会使用上次本地文件或内置映射。",
			"Auxiliary COLO mapping sources were not fully fetched; the previous local file or built-in mapping will be used when processing the dictionary.",
		))
	}
	return geofeedRaw, locationRaw, locationAltRaw, countryRaw, dedupeWarnings(warnings), nil
}

// mergeLocationSources unions the primary and alternate COLO location lists so a
// geofeed city name matches whichever naming style the source uses (Ashburn vs
// Dulles). Records are deduped by country and normalized city, and the primary
// list wins when the two sources disagree.
func mergeLocationSources(primary, alt []byte) ([]byte, []string, error) {
	warnings := make([]string, 0, 2)
	primaryRecords, primaryErr := parseLocationRecords(primary)
	altRecords, altErr := parseLocationRecords(alt)
	if altErr != nil {
		warnings = append(warnings, i18n.Textf(
			"备用 COLO locations 解析失败，已仅使用主源：%v",
			"Failed to parse fallback COLO locations; using primary source only: %v",
			altErr,
		))
		altRecords = nil
	}
	if primaryErr != nil {
		if len(bytes.TrimSpace(primary)) > 0 {
			// Keep the primary file untouched so Process reports its parse error as before.
			return primary, warnings, nil
		}
		primaryRecords = nil
	}

	merged := make([]map[string]any, 0, len(primaryRecords)+len(altRecords))
	seen := make(map[string]string, cap(merged))
	for _, records := range [][]map[string]any{primaryRecords, altRecords} {
		for _, record := range records {
			iata := normalizeColo(jsonStringField(record, "iata"))
			key := strings.ToUpper(jsonStringField(record, "cca2")) + "|" + normalizeName(jsonStringField(record, "city"))
			if previous, ok := seen[key]; ok {
				if previous != "" && iata != "" && previous != iata {
					warnings = append(warnings, i18n.Textf(
						"COLO locations 命名冲突：%s 同时对应 %s 与 %s，已保留 %s。",
						"COLO locations naming conflict: %s maps to both %s and %s; kept %s.",
						key, previous, iata, previous,
					))
				}
				continue
			}
			seen[key] = iata
			merged = append(merged, record)
		}
	}
	if len(merged) == 0 {
		return nil, warnings, nil
	}
	raw, err := json.Marshal(merged)
	if err != nil {
		return nil, warnings, err
	}
	return append(raw, '\n'), warnings, nil
}

func parseLocationRecords(raw []byte) ([]map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var records []map[string]any
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func jsonStringField(record map[string]any, key string) string {
	value, _ := record[key].(string)
	return strings.TrimSpace(value)
}

func dedupeWarnings(warnings []string) []string {
	if len(warnings) == 0 {
		return nil
	}
	result := make([]string, 0, len(warnings))
	seen := make(map[string]struct{}, len(warnings))
	for _, warning := range warnings {
		warning = strings.TrimSpace(warning)
		if warning == "" {
			continue
		}
		if _, exists := seen[warning]; exists {
			continue
		}
		seen[warning] = struct{}{}
		result = append(result, warning)
	}
	return result
}

func fetchURL(ctx context.Context, client *http.Client, urlCandidates func(string) []string, sourceURL, label string) ([]byte, error) {
	candidates := urlCandidates(sourceURL)
	if len(candidates) == 0 {
		return nil, errors.New(i18n.Textf("%s 缺少下载地址", "%s is missing a download URL", label))
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	attempts := make(chan updateSourceFetchAttempt, len(candidates))
	for _, candidate := range candidates {
		go func() {
			raw, err := fetchURLCandidate(raceCtx, client, candidate, label)
			attempts <- updateSourceFetchAttempt{raw: raw, err: err}
		}()
	}

	errs := make([]error, 0, len(candidates))
	for range candidates {
		attempt := <-attempts
		if attempt.err != nil {
			errs = append(errs, attempt.err)
			continue
		}
		cancel()
		return attempt.raw, nil
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return nil, errors.New(i18n.Textf("%s 下载失败", "Failed to download %s", label))
}

type updateSourceFetchAttempt struct {
	err error
	raw []byte
}

func fetchURLCandidate(ctx context.Context, client *http.Client, candidate, label string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, errors.New(i18n.Textf("%s 更新返回状态 %s (%s)", "%s update returned status %s (%s)", label, response.Status, candidate))
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxUpdateBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxUpdateBodyBytes {
		return nil, fmt.Errorf("%s", i18n.Textf("%s 更新文件超过大小上限 (%d bytes)", "%s update exceeds size limit (%d bytes)", label, maxUpdateBodyBytes))
	}
	return raw, nil
}
