package cmd

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/monitor-io/monicli/internal/testutil"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	errorTestKey       = "err_0123456789abcdef"
	errorTestApp       = "app_0123456789abcdef"
	errorTestEvent     = "7ed21b04c0dcde1c638e5c8480ad0026"
	errorTestIngestKey = "0123456789abcdef0123456789abcdef"
)

func resetErrorFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		if list, ok := f.Value.(pflag.SliceValue); ok {
			list.Replace(nil)
		} else {
			f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	cmd.PersistentFlags().VisitAll(reset)
	cmd.Flags().VisitAll(reset)
	for _, child := range cmd.Commands() {
		resetErrorFlags(child)
	}
}

func newErrorTest(t *testing.T) *testutil.MockAPI {
	t.Helper()
	mock := testutil.NewMockAPI()
	t.Cleanup(mock.Close)
	withAccountTest(t, mock)
	resetErrorFlags(errorCmd)
	t.Cleanup(func() { resetErrorFlags(errorCmd) })
	return mock
}

func TestErrorCommandRequests(t *testing.T) {
	group, app := "/errors/"+errorTestKey, "/error-apps/"+errorTestApp
	cases := []struct {
		args   string
		method string
		uri    string
		body   string
	}{
		{"list", "GET", "/errors", ""},
		{"list --app " + errorTestApp + " --env prod --status open --level error,fatal --alerted --start 1 --end 2 --search boom --order-by -event_count --page 2 --page-size 100",
			"GET", "/errors?alerted=true&app=" + errorTestApp + "&end=2&env=prod&level=error%2Cfatal&orderBy=-event_count&page=2&pageSize=100&q=boom&start=1&status=open", ""},
		{"list --alerted=false", "GET", "/errors?alerted=false", ""},
		{"get " + errorTestKey + " --env prod", "GET", group + "?env=prod", ""},
		{"update " + errorTestKey + " --status resolved --env prod", "PATCH", group, `{"env":"prod","status":"resolved"}`},
		{"event list " + errorTestKey + " --env prod --app " + errorTestApp + " --cursor 1:" + errorTestEvent + " --limit 20",
			"GET", group + "/events?app=" + errorTestApp + "&cursor=1%3A" + errorTestEvent + "&env=prod&limit=20", ""},
		{"event get " + errorTestKey + " " + errorTestEvent, "GET", group + "/events/" + errorTestEvent, ""},
		{"app list --page 2 --page-size 10", "GET", "/error-apps?page=2&pageSize=10", ""},
		{"app get " + errorTestApp, "GET", app, ""},
		{`app create --data {"name":"Web","allow_pings":false}`, "POST", "/error-apps", `{"name":"Web","allow_pings":false}`},
		{"app update " + errorTestApp + ` --data {"name":"API"}`, "PATCH", app, `{"name":"API"}`},
		{"app rotate-key " + errorTestApp + " --yes", "POST", app + "/rotate-key", ""},
		{"app delete " + errorTestApp + " --yes", "DELETE", app, ""},
		{"sourcemap list " + errorTestApp + " --release 1.4.2 --page 3", "GET", app + "/sourcemaps?page=3&release=1.4.2", ""},
		{"sourcemap delete " + errorTestApp + " abc_123", "DELETE", app + "/sourcemaps/abc_123", ""},
	}
	for _, tc := range cases {
		t.Run(tc.args, func(t *testing.T) {
			mock := newErrorTest(t)
			output, code, err := executeWithExit(append([]string{"error"}, strings.Fields(tc.args)...)...)
			if err != nil || code != 0 {
				t.Fatalf("exit %d err %v\n%s", code, err, output)
			}
			req := mock.LastRequest()
			if mock.RequestCount() != 1 || req.Method != tc.method || req.RequestURI != tc.uri || req.Body != tc.body {
				t.Errorf("got %d requests, last %s %s %q\nwant %s %s %q",
					mock.RequestCount(), req.Method, req.RequestURI, req.Body, tc.method, tc.uri, tc.body)
			}
		})
	}
}

func TestErrorListTableDropsTerminalEscapes(t *testing.T) {
	mock := newErrorTest(t)
	mock.On("GET", "/errors", 200, `{"page":1,"page_count":1,"total_count":1,"data":[{
		"key":"`+errorTestKey+`","app":{"key":"`+errorTestApp+`","name":"Billing API"},
		"title":"ValueError: \u001b]0;owned\u0007bad card","level":"error","event_count":12,
		"last_seen":"2026-12-01T10:20:30.123456Z",
		"environments":[{"key":"production","status":"open"},{"key":"staging","status":"resolved"}]}]}`)

	output, code, err := executeWithExit("error", "list")
	if err != nil || code != 0 {
		t.Fatalf("exit %d err %v\n%s", code, err, output)
	}
	for _, want := range []string{errorTestKey, "Billing API", "production:open staging:resolved", "12",
		"2026-12-01T10:20:30Z", "bad card", "Showing page 1 of 1 • 1 error groups total"} {
		if !strings.Contains(output, want) {
			t.Errorf("expected %q in table:\n%s", want, output)
		}
	}
	if strings.Contains(output, "\x1b]0;") || strings.Contains(output, "\x07") {
		t.Errorf("table kept a terminal escape: %q", output)
	}
}

func TestErrorAppListTableMasksIngestKeys(t *testing.T) {
	mock := newErrorTest(t)
	body := `{"page":1,"page_count":1,"total_count":2,"data":[
		{"key":"` + errorTestApp + `","name":"Full","ingest_key":"` + errorTestIngestKey + `"},
		{"key":"app_fedcba9876543210","name":"Shortened by the API","ingest_key":"abcd…wxyz"}]}`
	mock.On("GET", "/error-apps", 200, body)

	table, code, err := executeWithExit("error", "app", "list")
	if err != nil || code != 0 {
		t.Fatalf("exit %d err %v\n%s", code, err, table)
	}
	if strings.Contains(table, errorTestIngestKey) || !strings.Contains(table, "0123…cdef") || !strings.Contains(table, "abcd…wxyz") {
		t.Errorf("expected masked ingest keys in table:\n%s", table)
	}

	jsonOutput, code, err := executeWithExit("error", "app", "list", "--format", "json")
	if err != nil || code != 0 {
		t.Fatalf("exit %d err %v\n%s", code, err, jsonOutput)
	}
	if strings.TrimSpace(jsonOutput) != strings.TrimSpace(FormatJSON([]byte(body))) {
		t.Errorf("expected the raw response as JSON, got:\n%s", jsonOutput)
	}
}

func TestErrorAppDestructiveCommandsNeedConfirmation(t *testing.T) {
	for _, action := range []string{"rotate-key", "delete"} {
		mock := newErrorTest(t)
		output, code, _ := executeWithExit("error", "app", action, errorTestApp)
		if code != 1 || mock.RequestCount() != 0 {
			t.Errorf("%s without confirmation: exit %d, %d requests\n%s", action, code, mock.RequestCount(), output)
		}
	}
}

func TestErrorAppCreateKeepsIngestKeyOutOfLogsAndSharedFiles(t *testing.T) {
	mock := newErrorTest(t)
	mock.On("POST", "/error-apps", 201, `{"key":"`+errorTestApp+`","ingest_key":"`+errorTestIngestKey+`"}`)
	path := filepath.Join(t.TempDir(), "app.json")

	output, code, err := executeWithExit("error", "app", "create", "--data", `{"name":"API"}`, "--output", path, "--verbose")
	if err != nil || code != 0 {
		t.Fatalf("exit %d err %v\n%s", code, err, output)
	}
	if !strings.Contains(output, "Response Body") || strings.Contains(output, errorTestIngestKey) {
		t.Errorf("expected verbose output with the ingest key redacted:\n%s", output)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var app map[string]string
	if json.Unmarshal(data, &app) != nil || app["ingest_key"] != errorTestIngestKey {
		t.Errorf("file = %s, want the app JSON with its ingest key", data)
	}
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestErrorSourcemapUploadSendsMultipart(t *testing.T) {
	mock := newErrorTest(t)
	dir := t.TempDir()
	args := []string{"error", "sourcemap", "upload", errorTestApp}
	for _, name := range []string{"a", "b"} {
		path := filepath.Join(dir, name, "index.js.map")
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("map "+name), 0644); err != nil {
			t.Fatal(err)
		}
		args = append(args, path)
	}
	args = append(args, "--release", "1.4.2", "--name", "a/index.js", "--name", "b/index.js")

	output, code, err := executeWithExit(args...)
	if err != nil || code != 0 {
		t.Fatalf("exit %d err %v\n%s", code, err, output)
	}
	req := mock.LastRequest()
	if req.Method != "POST" || req.Path != "/error-apps/"+errorTestApp+"/sourcemaps" {
		t.Fatalf("got %s %s", req.Method, req.Path)
	}
	_, params, err := mime.ParseMediaType(req.Headers.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	form, err := multipart.NewReader(strings.NewReader(req.Body), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	wantFields := map[string][]string{"release": {"1.4.2"}, "name": {"a/index.js", "b/index.js"}}
	if !reflect.DeepEqual(form.Value, wantFields) {
		t.Errorf("fields = %v, want %v", form.Value, wantFields)
	}
	var contents []string
	for _, header := range form.File["file"] {
		f, err := header.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(f)
		f.Close()
		contents = append(contents, header.Filename+"="+string(data))
	}
	if want := []string{"index.js.map=map a", "index.js.map=map b"}; !reflect.DeepEqual(contents, want) {
		t.Errorf("files = %v, want %v", contents, want)
	}
}

func TestErrorGetMalformedKeyHidesHTML(t *testing.T) {
	mock := newErrorTest(t)
	mock.On("GET", "/errors/nope", 404, "<!doctype html><title>Page not found</title>")

	output, code, _ := executeWithExit("error", "get", "nope")
	if code != 1 || strings.Contains(output, "<") || !strings.Contains(output, "not found") {
		t.Errorf("exit %d output:\n%s", code, output)
	}
}

func TestErrorPluralAliases(t *testing.T) {
	cases := []struct {
		args []string
		uri  string
	}{
		{[]string{"errors", "list"}, "/errors"},
		{[]string{"errors", "events", "list", errorTestKey}, "/errors/" + errorTestKey + "/events"},
		{[]string{"errors", "apps", "list"}, "/error-apps"},
		{[]string{"errors", "sourcemaps", "list", errorTestApp}, "/error-apps/" + errorTestApp + "/sourcemaps"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			mock := newErrorTest(t)
			output, code, err := executeWithExit(tc.args...)
			if err != nil || code != 0 {
				t.Fatalf("exit %d err %v\n%s", code, err, output)
			}
			req := mock.LastRequest()
			if mock.RequestCount() != 1 || req.Method != "GET" || req.RequestURI != tc.uri {
				t.Errorf("got %d requests, last %s %s, want GET %s", mock.RequestCount(), req.Method, req.RequestURI, tc.uri)
			}
		})
	}
}

func TestErrorAppCreateNameFlag(t *testing.T) {
	t.Run("sends JSON with name", func(t *testing.T) {
		mock := newErrorTest(t)
		output, code, err := executeWithExit("error", "app", "create", "--name", "Billing API")
		if err != nil || code != 0 {
			t.Fatalf("exit %d err %v\n%s", code, err, output)
		}
		req := mock.LastRequest()
		if mock.RequestCount() != 1 || req.Method != "POST" || req.RequestURI != "/error-apps" || req.Body != `{"name":"Billing API"}` {
			t.Errorf("got %d requests, last %s %s %q", mock.RequestCount(), req.Method, req.RequestURI, req.Body)
		}
	})

	t.Run("rejects name and data together", func(t *testing.T) {
		mock := newErrorTest(t)
		output, code, _ := executeWithExit("error", "app", "create", "--name", "Billing API", "--data", `{"name":"Other"}`)
		if code != 1 || mock.RequestCount() != 0 || !strings.Contains(output, "not both") {
			t.Errorf("exit %d, %d requests, output:\n%s", code, mock.RequestCount(), output)
		}
	})

	t.Run("rejects empty name", func(t *testing.T) {
		mock := newErrorTest(t)
		output, code, _ := executeWithExit("error", "app", "create", "--name", "   ")
		if code != 1 || mock.RequestCount() != 0 {
			t.Errorf("exit %d, %d requests, output:\n%s", code, mock.RequestCount(), output)
		}
	})

	t.Run("requires name or data", func(t *testing.T) {
		mock := newErrorTest(t)
		output, code, _ := executeWithExit("error", "app", "create")
		if code != 1 || mock.RequestCount() != 0 {
			t.Errorf("exit %d, %d requests, output:\n%s", code, mock.RequestCount(), output)
		}
	})
}

func TestSourcemapFormValidatesBeforeReadingFiles(t *testing.T) {
	many := make([]string, 51)
	for i := range many {
		many[i] = "/nonexistent/file.js.map"
	}
	if _, _, err := sourcemapForm(many, nil, "1.0.0", ""); err == nil || !strings.Contains(err.Error(), "at most 50") {
		t.Errorf("51 files err = %v, want max-files error before reading disk", err)
	}

	if _, _, err := sourcemapForm([]string{"/nonexistent/a.js.map", "/nonexistent/b.js.map"}, []string{"a.js"}, "1.0.0", ""); err == nil || !strings.Contains(err.Error(), "one --name per file") {
		t.Errorf("mismatched names err = %v, want mismatched-names error before reading disk", err)
	}
}
