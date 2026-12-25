package webui

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateWebUIBareOutputFileResolvesUnderAllowedRoot(t *testing.T) {
	t.Setenv("CFST_GUI_PORTABLE_ROOT", t.TempDir())
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	if err := validateWebUICommandPayloadPaths([]byte(`{"config":{"probe":{"output_file":"result.csv"}}}`)); err != nil {
		t.Fatalf("bare output filename rejected: %v", err)
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"config":{"probe":{"output_file":".."}}}`)); err == nil {
		t.Fatal("output_file '..' was accepted")
	}
}

func TestValidateWebUIBareOutputFileAllowsColonOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("colon is not valid in Windows file names")
	}
	t.Setenv("CFST_GUI_PORTABLE_ROOT", t.TempDir())
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	if err := validateWebUICommandPayloadPaths([]byte(`{"config":{"probe":{"output_file":"result:part.csv"}}}`)); err != nil {
		t.Fatalf("colon in bare output filename rejected: %v", err)
	}
}

func TestValidateWebUISourceSkipsInactiveKindPath(t *testing.T) {
	t.Setenv("CFST_GUI_PORTABLE_ROOT", t.TempDir())
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	outside := "/outside/secret.txt"
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"kind":"url","url":"https://example.com/a.txt","path":"` + outside + `"}]}`)); err != nil {
		t.Fatalf("url source with stale path rejected: %v", err)
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"kind":"inline","content":"1.1.1.1","path":"` + outside + `"}]}`)); err != nil {
		t.Fatalf("inline source with stale path rejected: %v", err)
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"type":"url","url":"https://example.com/a.txt","path":"` + outside + `"}]}`)); err != nil {
		t.Fatalf("legacy type=url source with stale path rejected: %v", err)
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"type":"file","path":"` + outside + `"}]}`)); err == nil {
		t.Fatal("legacy type=file source with outside path was accepted")
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"kind":"file","path":"` + outside + `"}]}`)); err == nil {
		t.Fatal("file source with outside path was accepted")
	}
	if err := validateWebUICommandPayloadPaths([]byte(`{"sources":[{"path":"` + outside + `"}]}`)); err == nil {
		t.Fatal("omitted-kind source with outside path was accepted")
	}
}

func TestValidateWebUICommandPayloadPathsRejectsMixedCaseKeys(t *testing.T) {
	t.Setenv("CFST_GUI_PORTABLE_ROOT", t.TempDir())
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	outside := "/outside/secret.txt"
	cases := []string{
		`{"Source":{"Kind":"file","Path":"` + outside + `"}}`,
		`{"Sources":[{"kInD":"file","pAtH":"` + outside + `"}]}`,
		`{"Sources":[{"kind":"url","Kind":"file","path":"` + outside + `"}]}`,
		`{"Store":{"Items":[{"Sources":[{"Kind":"file","Path":"` + outside + `"}]}]}}`,
		`{"Config_Snapshot":{"Export":{"Target_Dir":"` + outside + `"}}}`,
		"{\"\u017fource\":{\"kind\":\"file\",\"path\":\"" + outside + "\"}}",
		"{\"sources\":[{\"kind\":\"url\",\"\u212aind\":\"file\",\"path\":\"" + outside + "\"}]}",
		"{\"\u017ftore\":{\"items\":[{\"sources\":[{\"kind\":\"file\",\"path\":\"" + outside + "\"}]}]}}",
	}
	for _, payload := range cases {
		err := validateWebUICommandPayloadPaths([]byte(payload))
		if err == nil {
			t.Fatalf("case-folded payload bypassed path validation: %s", payload)
		}
		if !errors.Is(err, errWebUIPathForbidden) || strings.HasPrefix(err.Error(), errWebUIPathForbidden.Error()+":") {
			t.Fatalf("unexpected forbidden error wrapping: %v", err)
		}
	}
}

func TestOpenWebUIAllowedPathRejectsOutsideRootWithoutStatOracle(t *testing.T) {
	t.Setenv("CFST_GUI_PORTABLE_ROOT", t.TempDir())
	t.Setenv("CFST_WEBUI_ALLOWED_ROOTS", "")
	outside := filepath.Join(t.TempDir(), "missing", "secret.txt")
	file, _, err := openWebUIAllowedPath(outside)
	if file != nil {
		_ = file.Close()
		t.Fatal("expected outside path to be rejected")
	}
	if !errors.Is(err, errWebUIPathForbidden) {
		t.Fatalf("expected forbidden error for outside path, got %v", err)
	}
}
