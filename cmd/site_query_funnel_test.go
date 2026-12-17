package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/monitor-io/monicli/internal/testutil"
)

func TestParseFunnelStep(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    funnelStep
		wantErr string
	}{
		{
			name: "bare pageview",
			raw:  "pageview",
			want: funnelStep{EventName: "Pageview"},
		},
		{
			name: "case-insensitive pageview",
			raw:  "PAGEVIEW",
			want: funnelStep{EventName: "Pageview"},
		},
		{
			name: "pageview exact path",
			raw:  "pageview:/app/",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "eq", Value: "/app/"}},
			},
		},
		{
			name: "pageview startsWith via trailing wildcard",
			raw:  "Pageview:/app/*",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "startsWith", Value: "/app/"}},
			},
		},
		{
			name: "pageview contains via surrounding wildcards",
			raw:  "pageview:*/settings*",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "contains", Value: "/settings"}},
			},
		},
		{
			name: "pageview path with comma and colon",
			raw:  "pageview:/docs:guide,v2",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "eq", Value: "/docs:guide,v2"}},
			},
		},
		{
			name: "pageview with label",
			raw:  "pageview:/app/ as Opened app",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "eq", Value: "/app/"}},
				Label:     "Opened app",
			},
		},
		{
			name: "pageview startsWith with label",
			raw:  "pageview:/pricing* as Viewed pricing",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "startsWith", Value: "/pricing"}},
				Label:     "Viewed pricing",
			},
		},
		{
			name: "pageview contains with label",
			raw:  "pageview:*/settings* as Settings page",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "contains", Value: "/settings"}},
				Label:     "Settings page",
			},
		},
		{
			name: "bare pageview with label containing as",
			raw:  "pageview as Home as landing",
			want: funnelStep{
				EventName: "Pageview",
				Label:     "Home as landing",
			},
		},
		{
			name: "custom event",
			raw:  "event:signup_completed",
			want: funnelStep{EventName: "signup_completed"},
		},
		{
			name: "custom event case-insensitive prefix with colons and label",
			raw:  "EVENT:auth:signup:v2 as Signed up",
			want: funnelStep{
				EventName: "auth:signup:v2",
				Label:     "Signed up",
			},
		},
		{
			name: "event name at 64 multi-byte runes",
			raw:  "event:" + strings.Repeat("é", 64),
			want: funnelStep{EventName: strings.Repeat("é", 64)},
		},
		{
			name: "path value at 1024 runes",
			raw:  "pageview:" + strings.Repeat("a", 1024),
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "path", Operator: "eq", Value: strings.Repeat("a", 1024)}},
			},
		},
		{
			name: "label at 128 runes",
			raw:  "pageview as " + strings.Repeat("x", 128),
			want: funnelStep{
				EventName: "Pageview",
				Label:     strings.Repeat("x", 128),
			},
		},
		{
			name:    "lone star rejected",
			raw:     "pageview:*",
			wantErr: "empty",
		},
		{
			name:    "double star rejected",
			raw:     "pageview:**",
			wantErr: "empty",
		},
		{
			name:    "leading star without trailing star rejected",
			raw:     "pageview:*/settings",
			wantErr: "use *value* for contains",
		},
		{
			name:    "unknown prefix shows accepted forms",
			raw:     "click:/btn",
			wantErr: "pageview",
		},
		{
			name:    "bare event without colon rejected",
			raw:     "event",
			wantErr: "event:<name>",
		},
		{
			name:    "pageview suffix without colon rejected",
			raw:     "pageview_extra",
			wantErr: "pageview:<path>",
		},
		{
			name:    "empty step rejected",
			raw:     "",
			wantErr: "pageview",
		},
		{
			name:    "empty pageview path",
			raw:     "pageview:",
			wantErr: "empty",
		},
		{
			name:    "empty pageview path before label",
			raw:     "pageview: as Home",
			wantErr: "empty",
		},
		{
			name:    "empty event name",
			raw:     "event:",
			wantErr: "event name cannot be empty",
		},
		{
			name:    "empty event name before label",
			raw:     "event: as Signup",
			wantErr: "event name cannot be empty",
		},
		{
			name:    "empty label after as with trailing space",
			raw:     "pageview:/app/ as ",
			wantErr: "label",
		},
		{
			name:    "event name over 64 runes",
			raw:     "event:" + strings.Repeat("é", 65),
			wantErr: "1..64",
		},
		{
			name:    "path value over 1024 runes",
			raw:     "pageview:" + strings.Repeat("a", 1025),
			wantErr: "1024",
		},
		{
			name:    "label over 128 runes",
			raw:     "pageview as " + strings.Repeat("x", 129),
			wantErr: "128",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFunnelStep(1, tc.raw)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil (step=%+v)", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				if !strings.Contains(err.Error(), "step 1") {
					t.Errorf("error %q should include step number", err.Error())
				}
				if tc.raw != "" && !strings.Contains(err.Error(), tc.raw) {
					t.Errorf("error %q should include step text %q", err.Error(), tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseFunnelStep_WhereClause(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    funnelStep
		wantErr string
	}{
		{
			name: "label that repeats the where clause text",
			raw:  "event:x where value>=100 as Orders where value>=100",
			want: funnelStep{
				EventName: "x",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "gte", Value: "100"}},
				Label:     "Orders where value>=100",
			},
		},
		{
			name:    "where clause after label",
			raw:     "event:x as Big where value>=100",
			wantErr: "put the where clause before",
		},
		{
			name: "event with where gte",
			raw:  "event:checkout_completed where value>=100",
			want: funnelStep{
				EventName: "checkout_completed",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "gte", Value: "100"}},
			},
		},
		{
			name: "event with where and label",
			raw:  "event:checkout_completed where value>=100 as Large order",
			want: funnelStep{
				EventName: "checkout_completed",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "gte", Value: "100"}},
				Label:     "Large order",
			},
		},
		{
			name: "pageview path with where appended after path",
			raw:  "pageview:/checkout/* where value>0",
			want: funnelStep{
				EventName: "Pageview",
				Filters: []funnelStepFilter{
					{Dimension: "path", Operator: "startsWith", Value: "/checkout/"},
					{Dimension: "value", Operator: "gt", Value: "0"},
				},
			},
		},
		{
			name: "bare pageview with where eq",
			raw:  "pageview where value=42",
			want: funnelStep{
				EventName: "Pageview",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "eq", Value: "42"}},
			},
		},
		{
			name: "spaces around operator",
			raw:  "event:checkout_completed where value >= 100",
			want: funnelStep{
				EventName: "checkout_completed",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "gte", Value: "100"}},
			},
		},
		{
			name: "operator eq negative integer",
			raw:  "event:refund where value = -12",
			want: funnelStep{
				EventName: "refund",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "eq", Value: "-12"}},
			},
		},
		{
			name: "operator gt",
			raw:  "event:order where value>5",
			want: funnelStep{
				EventName: "order",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "gt", Value: "5"}},
			},
		},
		{
			name: "operator lt",
			raw:  "event:order where value<50",
			want: funnelStep{
				EventName: "order",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "lt", Value: "50"}},
			},
		},
		{
			name: "operator lte max int64",
			raw:  "event:order where value <= 9223372036854775807",
			want: funnelStep{
				EventName: "order",
				Filters:   []funnelStepFilter{{Dimension: "value", Operator: "lte", Value: "9223372036854775807"}},
			},
		},
		{
			name:    "where dimension not value",
			raw:     "event:checkout where path=/cart",
			wantErr: "only 'value' is supported after where",
		},
		{
			name:    "where non-integer float",
			raw:     "event:checkout where value>=1.5",
			wantErr: "integer",
		},
		{
			name:    "where non-integer text",
			raw:     "event:checkout where value>=abc",
			wantErr: "integer",
		},
		{
			name:    "where leading plus rejected",
			raw:     "event:checkout where value>=+5",
			wantErr: "integer",
		},
		{
			name:    "where missing operator bare value",
			raw:     "event:checkout where value",
			wantErr: "operator",
		},
		{
			name:    "where missing operator with space",
			raw:     "event:checkout where value 100",
			wantErr: "operator",
		},
		{
			name:    "where empty trailing space",
			raw:     "event:checkout where ",
			wantErr: "empty",
		},
		{
			name:    "where empty no trailing space",
			raw:     "event:checkout where",
			wantErr: "empty",
		},
		{
			name:    "where empty value after operator",
			raw:     "event:checkout where value>=",
			wantErr: "integer",
		},
		{
			name:    "where out of int64 range",
			raw:     "event:checkout where value>9223372036854775808",
			wantErr: "64-bit",
		},
		{
			name:    "where double equals rejected",
			raw:     "event:checkout where value==100",
			wantErr: "==",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFunnelStep(1, tc.raw)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil (step=%+v)", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				if !strings.Contains(err.Error(), "step 1") {
					t.Errorf("error %q should include step number", err.Error())
				}
				if !strings.Contains(err.Error(), tc.raw) {
					t.Errorf("error %q should include step text %q", err.Error(), tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseFunnelWindow(t *testing.T) {
	tests := []struct {
		raw     string
		want    int
		wantErr bool
	}{
		{raw: "30m", want: 1800},
		{raw: "1h", want: 3600},
		{raw: "24h", want: 86400},
		{raw: "90s", want: 90},
		{raw: "1800", want: 1800},
		{raw: "60", want: 60},
		{raw: "86400", want: 86400},
		{raw: "59s", wantErr: true},
		{raw: "25h", wantErr: true},
		{raw: "0", wantErr: true},
		{raw: "-5m", wantErr: true},
		{raw: "1.5s", wantErr: true},
		{raw: "abc", wantErr: true},
		{raw: "", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := parseFunnelWindow(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseFunnelWindow(%q) = %d, want error", tc.raw, got)
				}
				if !strings.Contains(err.Error(), "60") || !strings.Contains(err.Error(), "86400") {
					t.Errorf("error %q should mention limits 60..86400", err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("parseFunnelWindow(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseFunnelWindow(%q) = %d, want %d", tc.raw, got, tc.want)
			}
		})
	}
}

func TestSiteQueryFunnel_PayloadBuilding(t *testing.T) {
	payload, err := buildSiteQueryPayload(siteQueryInput{
		Site:  "my-site",
		Kind:  "funnel",
		Time:  "24h",
		Steps: []string{"pageview:/app/", "event:dashboard_opted_in"},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, string(body), `{"site":"my-site","kind":"funnel","time":"24h","steps":[{"event_name":"Pageview","filters":[{"dimension":"path","operator":"eq","value":"/app/"}]},{"event_name":"dashboard_opted_in"}]}`)
	assertNoLegacySiteQueryKeys(t, string(body))

	withWindow, err := buildSiteQueryPayload(siteQueryInput{
		Site:      "my-site",
		Kind:      "funnel",
		Time:      "7d",
		Steps:     []string{"pageview:/app/", "event:dashboard_opted_in"},
		Window:    "30m",
		WindowSet: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	windowBody, err := json.Marshal(withWindow)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, string(windowBody), `{"site":"my-site","kind":"funnel","time":"7d","window_seconds":1800,"steps":[{"event_name":"Pageview","filters":[{"dimension":"path","operator":"eq","value":"/app/"}]},{"event_name":"dashboard_opted_in"}]}`)
	assertNoLegacySiteQueryKeys(t, string(windowBody))
}

func TestSiteQueryFunnel_StepCountErrors(t *testing.T) {
	_, err := buildSiteQueryPayload(siteQueryInput{
		Site:  "my-site",
		Kind:  "funnel",
		Time:  "24h",
		Steps: []string{"pageview:/app/"},
	})
	if err == nil || !strings.Contains(err.Error(), "at least 2") || !strings.Contains(err.Error(), "got 1") {
		t.Fatalf("expected min-steps error, got %v", err)
	}

	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = "pageview"
	}
	_, err = buildSiteQueryPayload(siteQueryInput{
		Site:  "my-site",
		Kind:  "funnel",
		Time:  "24h",
		Steps: eleven,
	})
	if err == nil || !strings.Contains(err.Error(), "at most 10") {
		t.Fatalf("expected max-steps error, got %v", err)
	}
}

func TestSiteQueryFunnel_FlagConflicts(t *testing.T) {
	twoSteps := []string{"pageview:/app/", "event:signup"}

	cases := []struct {
		name    string
		in      siteQueryInput
		wantErr string
	}{
		{
			name:    "metric with funnel",
			in:      siteQueryInput{Site: "my-site", Kind: "funnel", Metrics: "session_count", Steps: twoSteps},
			wantErr: "--metric",
		},
		{
			name:    "group-by with funnel",
			in:      siteQueryInput{Site: "my-site", Kind: "funnel", GroupBy: "path", Steps: twoSteps},
			wantErr: "--group-by",
		},
		{
			name:    "search with funnel",
			in:      siteQueryInput{Site: "my-site", Kind: "funnel", Search: "", SearchSet: true, Steps: twoSteps},
			wantErr: "--search",
		},
		{
			name:    "order-by with funnel",
			in:      siteQueryInput{Site: "my-site", Kind: "funnel", OrderBy: "-sessions", Steps: twoSteps},
			wantErr: "--order-by",
		},
		{
			name:    "step with aggregation",
			in:      siteQueryInput{Site: "my-site", Kind: "aggregation", Metrics: "session_count", Steps: []string{"pageview"}},
			wantErr: "--step and --window are only valid with --type funnel",
		},
		{
			name:    "window with aggregation",
			in:      siteQueryInput{Site: "my-site", Kind: "aggregation", Metrics: "session_count", Window: "30m", WindowSet: true},
			wantErr: "--step and --window are only valid with --type funnel",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := buildSiteQueryPayload(tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestResolveSiteQueryFormat(t *testing.T) {
	tests := []struct {
		kind    string
		format  string
		asJSON  bool
		want    string
		wantErr bool
	}{
		{kind: "funnel", format: "", asJSON: false, want: "table"},
		{kind: "funnel", format: "table", asJSON: false, want: "table"},
		{kind: "funnel", format: "json", asJSON: false, want: "json"},
		{kind: "funnel", format: "", asJSON: true, want: "json"},
		{kind: "funnel", format: "json", asJSON: true, want: "json"},
		{kind: "funnel", format: "table", asJSON: true, wantErr: true},
		{kind: "aggregation", format: "", asJSON: false, want: "json"},
		{kind: "aggregation", format: "", asJSON: true, want: "json"},
		{kind: "aggregation", format: "table", asJSON: false, want: "table"},
		{kind: "aggregation", format: "table", asJSON: true, wantErr: true},
	}

	for _, tc := range tests {
		got, err := resolveSiteQueryFormat(tc.kind, tc.format, tc.asJSON)
		if tc.wantErr {
			if err == nil {
				t.Errorf("resolveSiteQueryFormat(%q, %q, %v) = %q, want error", tc.kind, tc.format, tc.asJSON, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("resolveSiteQueryFormat(%q, %q, %v) unexpected error: %v", tc.kind, tc.format, tc.asJSON, err)
		}
		if got != tc.want {
			t.Errorf("resolveSiteQueryFormat(%q, %q, %v) = %q, want %q", tc.kind, tc.format, tc.asJSON, got, tc.want)
		}
	}
}

func TestRenderQueryTable_Funnel(t *testing.T) {
	resetSiteQueryState()
	t.Cleanup(resetSiteQueryState)

	fixture := []byte(`{
		"data": [
			{
				"step": 1,
				"event_name": "Pageview",
				"filters": [{"dimension": "path", "operator": "eq", "value": "/app/"}],
				"label": "",
				"sessions": 120,
				"conversion_from_previous": 1.0,
				"conversion_from_start": 1.0,
				"dropoff_from_previous": 0,
				"dropoff_rate_from_previous": 0.0
			},
			{
				"step": 2,
				"event_name": "dashboard_opted_in",
				"filters": [],
				"label": "",
				"sessions": 72,
				"conversion_from_previous": 0.6,
				"conversion_from_start": 0.6,
				"dropoff_from_previous": 48,
				"dropoff_rate_from_previous": 0.4
			},
			{
				"step": 3,
				"event_name": "signup_completed",
				"filters": [],
				"label": "Signed up",
				"sessions": 36,
				"conversion_from_previous": 0.5,
				"conversion_from_start": 0.3,
				"dropoff_from_previous": 36,
				"dropoff_rate_from_previous": 0.5
			}
		]
	}`)

	out := testutil.CaptureStdout(func() {
		renderQueryTable(fixture, "funnel", nil, "")
	})

	for _, want := range []string{
		"STEP", "LABEL", "SESSIONS", "FROM PREV", "FROM START", "DROP-OFF",
		"Pageview (path eq /app/)",
		"dashboard_opted_in",
		"Signed up",
		"120", "100.0%",
		"72", "60.0%", "48 (40.0%)",
		"36", "50.0%", "30.0%", "36 (50.0%)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("funnel table missing %q\n%s", want, out)
		}
	}

	if strings.Contains(out, "0 (0.0%)") {
		t.Errorf("step 1 should show '-' for drop-off, got:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 4 {
		t.Fatalf("expected header + 3 rows, got %d lines:\n%s", len(lines), out)
	}
	if strings.Count(lines[1], "-") < 2 {
		t.Errorf("expected '-' for FROM PREV and DROP-OFF on step 1 row: %q", lines[1])
	}
}

func TestFormatFunnelLabel_ValueFilter(t *testing.T) {
	got := formatFunnelLabel(map[string]interface{}{
		"event_name": "checkout_completed",
		"filters": []interface{}{
			map[string]interface{}{"dimension": "value", "operator": "gte", "value": "100"},
		},
	})
	if got != "checkout_completed (value gte 100)" {
		t.Errorf("formatFunnelLabel = %q, want %q", got, "checkout_completed (value gte 100)")
	}
}

func TestFormatFunnelLabel_NumericValueFilter(t *testing.T) {
	var row map[string]interface{}
	body := "{\"event_name\":\"checkout_completed\",\"filters\":[{\"dimension\":\"value\",\"operator\":\"gte\",\"value\":100}]}"
	if err := json.Unmarshal([]byte(body), &row); err != nil {
		t.Fatal(err)
	}
	if got, want := formatFunnelLabel(row), "checkout_completed (value gte 100)"; got != want {
		t.Errorf("formatFunnelLabel = %q, want %q", got, want)
	}
}

func TestRenderQueryTable_FunnelNoData(t *testing.T) {
	resetSiteQueryState()
	t.Cleanup(resetSiteQueryState)

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "empty array", body: `{"data":[]}`},
		{name: "missing data", body: `{}`},
		{name: "non-array data", body: `{"data":{"session_count":{"value":0}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := testutil.CaptureStdout(func() {
				renderQueryTable([]byte(tc.body), "funnel", nil, "")
			})
			if strings.TrimSpace(out) != "No data" {
				t.Errorf("got %q, want %q", strings.TrimSpace(out), "No data")
			}
		})
	}
}

func TestSiteQueryFunnel_DefaultTableAndJSONFlag(t *testing.T) {
	funnelResp := `{"data":[{"step":1,"event_name":"Pageview","filters":[{"dimension":"path","operator":"eq","value":"/app/"}],"label":"","sessions":120,"conversion_from_previous":1.0,"conversion_from_start":1.0,"dropoff_from_previous":0,"dropoff_rate_from_previous":0.0},{"step":2,"event_name":"dashboard_opted_in","filters":[],"label":"","sessions":72,"conversion_from_previous":0.6,"conversion_from_start":0.6,"dropoff_from_previous":48,"dropoff_rate_from_previous":0.4}]}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(funnelResp))
	}))
	t.Cleanup(server.Close)

	cleanup := setupIntegrationTest(server.URL)
	t.Cleanup(cleanup)

	resetSiteQueryState()
	t.Cleanup(func() {
		resetSiteQueryState()
		RootCmd.SetArgs([]string{"--help"})
	})

	tableOut, err := executeCmd("site", "query", "--site", "my-site", "--type", "funnel", "--step", "pageview:/app/", "--step", "event:dashboard_opted_in")
	if err != nil {
		t.Fatalf("execute default table: %v\n%s", err, tableOut)
	}
	for _, want := range []string{"STEP", "LABEL", "SESSIONS", "48 (40.0%)"} {
		if !strings.Contains(tableOut, want) {
			t.Errorf("default funnel output missing %q\n%s", want, tableOut)
		}
	}

	resetSiteQueryState()
	jsonOut, err := executeCmd("site", "query", "--site", "my-site", "--type", "funnel", "--step", "pageview:/app/", "--step", "event:dashboard_opted_in", "--json")
	if err != nil {
		t.Fatalf("execute --json: %v\n%s", err, jsonOut)
	}
	assertJSONEqual(t, jsonOut, funnelResp)
}
