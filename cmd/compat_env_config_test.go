package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

func TestEnvVarFallback_MonitorioWinsOverCronitor(t *testing.T) {
	resetConfigureTestState(t)
	viperUnset(varApiKey, varPingApiKey, varEnv, varPingApiHost)
	bindEnvVars()
	viper.AutomaticEnv()

	t.Setenv("CRONITOR_API_KEY", "legacy-cronitor-key")
	if got := viper.GetString(varApiKey); got != "legacy-cronitor-key" {
		t.Fatalf("CRONITOR_API_KEY fallback = %q, want legacy-cronitor-key", got)
	}

	t.Setenv("MONITORIO_API_KEY", "primary-monitorio-key")
	if got := viper.GetString(varApiKey); got != "primary-monitorio-key" {
		t.Fatalf("MONITORIO_API_KEY precedence = %q, want primary-monitorio-key", got)
	}

	t.Setenv("CRONITOR_ENV", "legacy-staging")
	if got := viper.GetString(varEnv); got != "legacy-staging" {
		t.Fatalf("CRONITOR_ENV fallback = %q, want legacy-staging", got)
	}
	t.Setenv("MONITORIO_ENV", "prod")
	if got := viper.GetString(varEnv); got != "prod" {
		t.Fatalf("MONITORIO_ENV precedence = %q, want prod", got)
	}
}

func TestIngestKeyEnv_PingKeyPrecedence(t *testing.T) {
	resetConfigureTestState(t)
	viperUnset(varPingApiKey)
	bindEnvVars()

	// Lowest precedence first: each variable must win over the ones before it.
	for _, name := range []string{
		"CRONITOR_INGEST_KEY",
		"MONITORIO_INGEST_KEY",
		"CRONITOR_PING_API_KEY",
		"MONITORIO_PING_API_KEY",
	} {
		t.Setenv(name, "value-of-"+name)
		if got := viper.GetString(varPingApiKey); got != "value-of-"+name {
			t.Fatalf("ping key with %s set = %q, want value-of-%s", name, got, name)
		}
	}
}

func TestIngestKeyEnv_NotUsedForManagementAPI(t *testing.T) {
	fake := &compatFake{}
	withCompatTest(t, fake)
	viperUnset(varApiKey, varPingApiKey)
	bindEnvVars()
	t.Setenv("MONITORIO_API_KEY", "")
	t.Setenv("CRONITOR_API_KEY", "")
	t.Setenv("MONITORIO_INGEST_KEY", compatPingOnlyKey)

	sendPing("ok", compatMonitorKey, "", "", 0, nil, nil, nil, "", nil)
	if !fake.sawPathPrefix("/ping/" + compatPingOnlyKey + "/" + compatMonitorKey) {
		t.Fatal("ping should use the ingest key")
	}
	if getMonitorioAPI().ApiKey == compatPingOnlyKey {
		t.Fatal("Management API calls must not use the ingest key")
	}
	viper.Set(varApiKey, "")
	if got := logUploadKey(); got != compatPingOnlyKey {
		t.Fatalf("logUploadKey() without an API key = %q, want the ingest key", got)
	}
	viper.Set(varApiKey, compatFullKey)
	if got := logUploadKey(); got != compatFullKey {
		t.Fatalf("logUploadKey() with an API key = %q, want the API key", got)
	}
}

func TestIngestKeyConfig_ReadsFromJsonConfigAndSkipsEmptyLogUpload(t *testing.T) {
	resetConfigureTestState(t)
	prevCfg := viper.GetString(varConfig)
	t.Cleanup(func() {
		viper.Set(varConfig, prevCfg)
		viper.SetDefault(varPingApiKey, "")
	})
	t.Setenv("MONITORIO_API_KEY", "")
	t.Setenv("CRONITOR_API_KEY", "")
	t.Setenv("MONITORIO_PING_API_KEY", "")
	t.Setenv("CRONITOR_PING_API_KEY", "")
	t.Setenv("MONITORIO_INGEST_KEY", "")
	t.Setenv("CRONITOR_INGEST_KEY", "")

	if got := logUploadKey(); got != "" {
		t.Fatalf("logUploadKey() with no keys = %q, want empty", got)
	}

	viperUnset(varPingApiKey, varConfig)
	path := filepath.Join(t.TempDir(), "monicli.json")
	if err := os.WriteFile(path, []byte(`{"MONITORIO_INGEST_KEY":"file-ingest-key"}`), 0600); err != nil {
		t.Fatal(err)
	}
	viper.Set(varConfig, path)
	initConfig()
	if got := viper.GetString(varPingApiKey); got != "file-ingest-key" {
		t.Fatalf("ping key from JSON MONITORIO_INGEST_KEY = %q, want file-ingest-key", got)
	}
	if got := logUploadKey(); got != "file-ingest-key" {
		t.Fatalf("logUploadKey() from JSON MONITORIO_INGEST_KEY = %q, want file-ingest-key", got)
	}
}

func TestConfigFile_PingKeyNamesHaveFixedPrecedence(t *testing.T) {
	resetConfigureTestState(t)
	prevCfg := viper.GetString(varConfig)
	t.Cleanup(func() {
		viper.Set(varConfig, prevCfg)
		viper.SetDefault(varPingApiKey, "")
	})
	for _, name := range []string{"MONITORIO_PING_API_KEY", "CRONITOR_PING_API_KEY", "MONITORIO_INGEST_KEY", "CRONITOR_INGEST_KEY"} {
		t.Setenv(name, "")
	}
	viperUnset(varPingApiKey)

	path := filepath.Join(t.TempDir(), "monicli.json")
	both := `{"CRONITOR_INGEST_KEY":"legacy-ingest","MONITORIO_INGEST_KEY":"ingest","CRONITOR_PING_API_KEY":"legacy-ping"}`
	if err := os.WriteFile(path, []byte(both), 0600); err != nil {
		t.Fatal(err)
	}
	viper.Set(varConfig, path)
	for i := 0; i < 20; i++ {
		initConfig()
		if got := viper.GetString(varPingApiKey); got != "legacy-ping" {
			t.Fatalf("load %d: ping key = %q, want legacy-ping", i, got)
		}
	}
}

func TestConfigFallback_ReadsLegacyCronitorKeys(t *testing.T) {
	resetConfigureTestState(t)
	viperUnset(varApiKey, varPingApiKey, varEnv, varHostname, varConfig)
	prevCfg := viper.GetString(varConfig)
	t.Cleanup(func() {
		viper.Set(varConfig, prevCfg)
		viper.SetDefault(varApiKey, "")
		viper.SetDefault(varEnv, "")
		viper.SetDefault(varHostname, "")
	})

	path := filepath.Join(t.TempDir(), "cronitor.json")
	if err := os.WriteFile(path, []byte(`{"CRONITOR_API_KEY":"file-legacy-key","CRONITOR_ENV":"legacy-env"}`), 0600); err != nil {
		t.Fatal(err)
	}
	viper.Set(varConfig, path)
	initConfig()

	if got := viper.GetString(varApiKey); got != "file-legacy-key" {
		t.Fatalf("legacy JSON CRONITOR_API_KEY = %q, want file-legacy-key", got)
	}
	if got := viper.GetString(varEnv); got != "legacy-env" {
		t.Fatalf("legacy JSON CRONITOR_ENV = %q, want legacy-env", got)
	}

	// MONITORIO_* env var still overrides legacy JSON keys.
	t.Setenv("MONITORIO_API_KEY", "env-wins-over-legacy-file")
	if got := viper.GetString(varApiKey); got != "env-wins-over-legacy-file" {
		t.Fatalf("env override = %q, want env-wins-over-legacy-file", got)
	}
}

func TestPluralCommandAliases(t *testing.T) {
	for alias, canonical := range map[string]string{
		"monitors":      "monitor",
		"statuspages":   "statuspage",
		"issues":        "issue",
		"groups":        "group",
		"sites":         "site",
		"environments":  "environment",
		"notifications": "notification",
		"integrations":  "integration",
		"teams":         "team",
		"apikeys":       "apikey",
		"metrics":       "metric",
	} {
		found, _, err := RootCmd.Find([]string{alias})
		if err != nil {
			t.Errorf("Find(%q) error = %v", alias, err)
			continue
		}
		if found == nil || found.Name() != canonical {
			t.Errorf("Find(%q) = %v, want %q", alias, found, canonical)
		}
	}
}
