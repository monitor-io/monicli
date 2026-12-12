package lib

import (
	"strings"
	"testing"
)

func TestSplitShimSettings(t *testing.T) {
	for _, tc := range []struct {
		in       string
		settings string
		job      string
	}{
		{"MONITORIO_ENV=staging ./b.sh", "MONITORIO_ENV=staging", "./b.sh"},
		{"MONITORIO_NO_STDOUT=1  MONITORIO_API_KEY=abc123\t./b.sh x", "MONITORIO_NO_STDOUT=1 MONITORIO_API_KEY=abc123", "./b.sh x"},
		{"MONITORIO_PING_API_KEY=p1 MONITORIO_HOSTNAME=web-1.local ./b.sh", "MONITORIO_PING_API_KEY=p1 MONITORIO_HOSTNAME=web-1.local", "./b.sh"},
		{"CRONITOR_ENV=staging CRONITOR_NO_STDOUT=1 ./b.sh", "CRONITOR_ENV=staging CRONITOR_NO_STDOUT=1", "./b.sh"},
		{"MONITORIO_FOO=1 ./b.sh", "", "MONITORIO_FOO=1 ./b.sh"},
		{"MONITORIO_ENV='a b' ./b.sh", "", "MONITORIO_ENV='a b' ./b.sh"},
		{"MONITORIO_ENV=$X ./b.sh", "", "MONITORIO_ENV=$X ./b.sh"},
		{"./b.sh MONITORIO_ENV=x", "", "./b.sh MONITORIO_ENV=x"},
		{"MONITORIO_ENV=staging", "", "MONITORIO_ENV=staging"},
		{"FOO=1 MONITORIO_ENV=x ./b.sh", "", "FOO=1 MONITORIO_ENV=x ./b.sh"},
	} {
		settings, job := SplitShimSettings(tc.in)
		if got := strings.Join(settings, " "); got != tc.settings || job != tc.job {
			t.Errorf("SplitShimSettings(%q) = %q, %q; want %q, %q", tc.in, got, job, tc.settings, tc.job)
		}
	}
}

func TestExecSettings(t *testing.T) {
	for _, tc := range []struct {
		line     string
		settings string
		ok       bool
	}{
		{"monicli exec k1 /bin/true", "", true},
		{"monicli exec --no-stdout k1 /bin/true", "MONITORIO_NO_STDOUT=1", true},
		{"monicli --no-stdout exec k1 /bin/true", "MONITORIO_NO_STDOUT=1", true},
		{"monicli --env staging exec k1 /bin/true", "MONITORIO_ENV=staging", true},
		{"monicli --env=staging exec k1 /bin/true", "MONITORIO_ENV=staging", true},
		{"/usr/local/bin/monicli -k abc123 exec k1 /bin/true", "MONITORIO_API_KEY=abc123", true},
		{"monicli -kabc123 exec k1 /bin/true", "MONITORIO_API_KEY=abc123", true},
		{"monicli --api-key=abc123 exec k1 /bin/true", "MONITORIO_API_KEY=abc123", true},
		{"monicli -p p1 --hostname web1 exec k1 /bin/true", "MONITORIO_PING_API_KEY=p1 MONITORIO_HOSTNAME=web1", true},
		{"monicli -n web1 exec --no-stdout k1 /bin/true", "MONITORIO_HOSTNAME=web1 MONITORIO_NO_STDOUT=1", true},
		{"cronitor --env staging exec --no-stdout k1 /bin/true", "MONITORIO_ENV=staging MONITORIO_NO_STDOUT=1", true},
		{"monicli --config /etc/x.json exec k1 /bin/true", "", false},
		{"monicli -v exec k1 /bin/true", "", false},
	} {
		ct := parseContent(t, "0 * * * * "+tc.line)
		var line *Line
		for _, l := range ct.Lines {
			if l.IsJob {
				line = l
			}
		}
		if line == nil || line.Integration != IntegrationExec {
			t.Fatalf("%q: not parsed as an exec line", tc.line)
		}
		settings, ok := line.execSettings()
		if got := strings.Join(settings, " "); got != tc.settings || ok != tc.ok {
			t.Errorf("%q: execSettings = %q, %v; want %q, %v", tc.line, got, ok, tc.settings, tc.ok)
		}
	}
}
