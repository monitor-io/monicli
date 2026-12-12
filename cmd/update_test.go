package cmd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindAssetPicksPlatform(t *testing.T) {
	release := &GithubRelease{}
	for _, name := range []string{
		"monicli_linux_amd64.tar.gz.md5",
		"monicli_linux_amd64.tar.gz",
		"monicli_linux_amd64.tar.gz.sha256",
		"monicli_darwin_arm64.tar.gz",
	} {
		release.Assets = append(release.Assets, struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		}{name, "https://example.test/" + name})
	}
	if got, _ := findAsset(release, "linux", "amd64"); got != "monicli_linux_amd64.tar.gz" {
		t.Errorf("monicli asset = %q", got)
	}
	if got, _ := findAsset(release, "darwin", "arm64"); got != "monicli_darwin_arm64.tar.gz" {
		t.Errorf("darwin asset = %q", got)
	}
	if got, _ := findAsset(release, "freebsd", "arm"); got != "" {
		t.Errorf("missing asset matched %q", got)
	}
}

func TestIsNewerSemver(t *testing.T) {
	if !isNewer("1.0.0", "0.1.0") {
		t.Error("expected 1.0.0 > 0.1.0")
	}
	if !isNewer("0.1.1", "0.1.0") {
		t.Error("expected 0.1.1 > 0.1.0")
	}
	if isNewer("0.1.0", "0.1.0") {
		t.Error("expected 0.1.0 == 0.1.0")
	}
	if isNewer("0.0.9", "0.1.0") {
		t.Error("expected 0.0.9 < 0.1.0")
	}
}

func fakeRelease(t *testing.T) {
	t.Helper()
	platform := runtime.GOOS + "_" + runtime.GOARCH
	asset := "monicli_" + platform + ".tar.gz"
	archive := tarGz(t, "#!/bin/sh\n# new monicli\nexit 0\n")
	sum := sha256.Sum256(archive)
	files := map[string][]byte{
		asset:             archive,
		asset + ".sha256": []byte(hex.EncodeToString(sum[:]) + "\n"),
	}
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			release := GithubRelease{TagName: "v999.0.0"}
			for name := range files {
				release.Assets = append(release.Assets, struct {
					Name               string `json:"name"`
					BrowserDownloadURL string `json:"browser_download_url"`
				}{name, server.URL + "/" + name})
			}
			json.NewEncoder(w).Encode(release)
			return
		}
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	oldURL := releaseURL
	releaseURL = server.URL + "/latest"
	t.Cleanup(func() { releaseURL = oldURL })
}

func tarGz(t *testing.T, script string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "monicli", Mode: 0755, Size: int64(len(script))})
	tw.Write([]byte(script))
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func TestMonicliUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fixtures")
	}
	fakeRelease(t)
	dir := t.TempDir()
	cli := filepath.Join(dir, "monicli")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\n# old\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	oldPath := executablePath
	executablePath = func() (string, error) { return cli, nil }
	t.Cleanup(func() { executablePath = oldPath })

	status, err := checkForUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if err := performUpdate(status); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(cli)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "new monicli") {
		t.Errorf("monicli = %q, want new monicli", b)
	}
}
