package cmd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type GithubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type UpdateStatus struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	DownloadURL    string `json:"download_url,omitempty"`
	AssetName      string `json:"asset_name,omitempty"`
	Error          string `json:"error,omitempty"`
}

const (
	checksumExtension = ".sha256"
)

var releaseURL = "https://api.github.com/repos/monitor-io/monicli/releases/latest"

var executablePath = func() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(executable)
}

// findAsset returns the release archive for a platform.
func findAsset(release *GithubRelease, goos, goarch string) (string, string) {
	prefixes := []string{
		"monicli_" + goos + "_" + goarch + ".",
		goos + "_" + goarch + ".",
	}
	for _, prefix := range prefixes {
		for _, asset := range release.Assets {
			if strings.HasPrefix(asset.Name, prefix) && !strings.HasSuffix(asset.Name, checksumExtension) && !strings.HasSuffix(asset.Name, ".md5") {
				return asset.Name, asset.BrowserDownloadURL
			}
		}
	}
	return "", ""
}

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update to the latest version",
	Run:   runUpdate,
}

func init() {
	RootCmd.AddCommand(updateCmd)
}

func runUpdate(cmd *cobra.Command, args []string) {
	status, err := checkForUpdate()
	if err != nil {
		fatal(fmt.Sprintf("Error checking for updates: %v", err), 1)
	}

	if !status.HasUpdate {
		fmt.Printf("You are already on the latest version (%s)\n", status.CurrentVersion)
		return
	}

	fmt.Printf("Updating from version %s to %s...\n", status.CurrentVersion, status.LatestVersion)

	if err := performUpdate(status); err != nil {
		fatal(fmt.Sprintf("Error during update: %v", err), 1)
	}

	fmt.Printf("Update complete! You are now on version %s\n", status.LatestVersion)
}

// checkForUpdate checks if a new version is available
func checkForUpdate() (*UpdateStatus, error) {
	currentVersion := Version
	status := &UpdateStatus{
		CurrentVersion: currentVersion,
	}

	release, err := getLatestRelease()
	if err != nil {
		status.Error = err.Error()
		return status, err
	}

	latestVersion := strings.TrimPrefix(release.TagName, "v")
	status.LatestVersion = latestVersion
	status.HasUpdate = isNewer(latestVersion, currentVersion)

	if status.HasUpdate {
		status.AssetName, status.DownloadURL = findAsset(release, runtime.GOOS, runtime.GOARCH)

		if status.DownloadURL == "" {
			err := fmt.Errorf("no release found for %s/%s", runtime.GOOS, runtime.GOARCH)
			status.Error = err.Error()
			return status, err
		}
	}

	return status, nil
}

// performUpdate installs the update.
func performUpdate(status *UpdateStatus) error {
	if !status.HasUpdate {
		return fmt.Errorf("no update available")
	}

	release, err := getLatestRelease()
	if err != nil {
		return err
	}

	executable, err := executablePath()
	if err != nil {
		return fmt.Errorf("error getting executable path: %v", err)
	}
	return updateExecutable(release, executable, status.AssetName, status.DownloadURL)
}

// updateExecutable replaces executable with the binary in a release asset.
func updateExecutable(release *GithubRelease, executable, assetName, downloadURL string) error {
	checksum, err := downloadChecksum(release, assetName+checksumExtension)
	if err != nil {
		return fmt.Errorf("error downloading checksum: %v", err)
	}

	tmpFile := executable + ".new"
	if err := downloadAndVerifyFile(downloadURL, tmpFile, strings.TrimSpace(string(checksum))); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("error downloading update: %v", err)
	}

	if err := os.Chmod(tmpFile, 0755); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("error setting permissions: %v", err)
	}

	execCmd := exec.Command(tmpFile, "--help")
	if err := execCmd.Run(); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("error verifying new binary: %v", err)
	}

	if err := replaceExecutable(executable, tmpFile); err != nil {
		os.Remove(tmpFile)
		return fmt.Errorf("error installing new version: %v", err)
	}

	return nil
}

// replaceExecutable safely replaces the current executable with the new one
func replaceExecutable(currentPath, newPath string) error {
	oldFile := currentPath + ".old"
	if err := os.Rename(currentPath, oldFile); err != nil {
		return fmt.Errorf("error backing up current version: %v", err)
	}

	if err := os.Rename(newPath, currentPath); err != nil {
		os.Rename(oldFile, currentPath)
		return fmt.Errorf("error installing new version: %v", err)
	}

	os.Remove(oldFile)
	return nil
}

func getLatestRelease() (*GithubRelease, error) {
	resp, err := http.Get(releaseURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var release GithubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, err
	}

	return &release, nil
}

func downloadChecksum(release *GithubRelease, checksumFile string) ([]byte, error) {
	for _, asset := range release.Assets {
		if asset.Name == checksumFile {
			resp, err := http.Get(asset.BrowserDownloadURL)
			if err != nil {
				return nil, err
			}
			defer resp.Body.Close()

			return io.ReadAll(resp.Body)
		}
	}
	return nil, fmt.Errorf("checksum file not found for release")
}

func downloadAndVerifyFile(url, dest, expectedChecksum string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("error reading response: %v", err)
	}

	hasher := sha256.New()
	hasher.Write(body)
	actualChecksum := hex.EncodeToString(hasher.Sum(nil))
	if actualChecksum != expectedChecksum {
		return fmt.Errorf("checksum verification failed (expected: %s, got: %s)", expectedChecksum, actualChecksum)
	}

	gzipReader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("error creating gzip reader: %v", err)
	}
	defer gzipReader.Close()

	tarReader := tar.NewReader(gzipReader)

	_, err = tarReader.Next()
	if err != nil {
		return fmt.Errorf("error reading tar: %v", err)
	}

	out, err := os.OpenFile(dest, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, tarReader); err != nil {
		return fmt.Errorf("error extracting file: %v", err)
	}

	return nil
}

func isNewer(latest, current string) bool {
	latestParts := strings.Split(strings.TrimPrefix(latest, "v"), ".")
	currentParts := strings.Split(strings.TrimPrefix(current, "v"), ".")

	maxLen := len(latestParts)
	if len(currentParts) > maxLen {
		maxLen = len(currentParts)
	}
	for i := 0; i < maxLen; i++ {
		var l, c int
		if i < len(latestParts) {
			l, _ = strconv.Atoi(strings.SplitN(latestParts[i], "-", 2)[0])
		}
		if i < len(currentParts) {
			c, _ = strconv.Atoi(strings.SplitN(currentParts[i], "-", 2)[0])
		}
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}
	return false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
