package lib

import (
	"fmt"
	"runtime"
	"strings"
)

const userAgentSDK = "monitorio-cli"

var userAgentVersion = "unknown"

// SetUserAgentVersion records the CLI version reported in every request's User-Agent.
func SetUserAgentVersion(version string) {
	if version != "" {
		userAgentVersion = version
	}
}

// UserAgent returns the unified User-Agent:
// monitorio-cli/<version> (go/<go-version>; <os>/<arch>)
func UserAgent() string {
	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "x86_64"
	case "386":
		arch = "x86"
	}
	return fmt.Sprintf("%s/%s (go/%s; %s/%s)", userAgentSDK, userAgentVersion, strings.TrimPrefix(runtime.Version(), "go"), runtime.GOOS, arch)
}
