package lib

import (
	"os"
	"strings"

	"github.com/spf13/viper"
)

// GetConfigString returns the value for primaryKey (e.g. MONITORIO_API_KEY),
// falling back to legacyKey (e.g. CRONITOR_API_KEY) when primaryKey is empty.
func GetConfigString(primaryKey, legacyKey string) string {
	if v := viper.GetString(primaryKey); v != "" {
		return v
	}
	if legacyKey != "" {
		return viper.GetString(legacyKey)
	}
	return ""
}

// GetEnvFallback checks environment variables in order and returns the first
// non-empty trimmed value.
func GetEnvFallback(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
