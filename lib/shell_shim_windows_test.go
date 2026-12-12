//go:build windows

package lib

import (
	"strings"
	"testing"
)

func TestWindowsWriteDoesNotEmitShim(t *testing.T) {
	ct := parseContent(t, "15 * * * * /bin/true")
	ct.WriteMode = WriteModeShim
	got := ct.Write()
	if strings.Contains(got, "CRONITOR=") || strings.Contains(got, "MONITORIO=") || strings.Contains(got, "monicli/shell") || strings.Contains(got, "cronitor/shell") || strings.Contains(got, "MONITORIO_SHELL") || strings.Contains(got, "CRONITOR_SHELL") {
		t.Fatalf("windows wrote a shim:\n%s", got)
	}
}
