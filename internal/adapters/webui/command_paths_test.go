package webui

import (
	"runtime"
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
