package webui

import (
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
