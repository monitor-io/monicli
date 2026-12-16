package lib

import (
	"regexp"
	"testing"
)

func TestUserAgentFormat(t *testing.T) {
	SetUserAgentVersion("34.0.2")
	got := UserAgent()
	want := regexp.MustCompile(`^monitorio-cli/34\.0\.2 \(go/[^;]+; [a-z]+/[A-Za-z0-9_]+\)$`)
	if !want.MatchString(got) {
		t.Fatalf("unexpected User-Agent %q", got)
	}
}
