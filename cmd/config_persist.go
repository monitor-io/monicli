package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// New credential-bearing files use owner-only mode 0600 on Unix; Windows
// applies an owner-restricted ACL instead. Existing files keep whatever
// access they already have unless the caller asks to restrict them.
const configModeOwnerOnly os.FileMode = 0600

// configMigrationGuidance is appended to persist errors (directory/write
// failures). This text is for when the write itself cannot complete.
const configMigrationGuidance = `Use --config or MONITORIO_CONFIG if you need a user-writable config file.
Preferred: inject MONITORIO_API_KEY and MONITORIO_PING_API_KEY in the crontab or service environment (do not store keys in the JSON file).
On Windows, set those variables on the scheduled task or Windows service.`

// configSharedReadableNotice is printed to stderr after a save leaves a
// credential file readable by users other than its owner. It never changes
// the file; it tells the operator how to, and what jobs need if they do.
const configSharedReadableNotice = `Note: this configuration file is readable by other users on this host.
It may contain your API key. To make it owner-only run:
  monicli configure --restrict
Jobs that run as another user then need MONITORIO_API_KEY (and MONITORIO_PING_API_KEY if set) in their crontab or service environment, or their own file via --config / MONITORIO_CONFIG.`

// configNewFileNotice is printed to stderr once, when a credential file is
// created. New files are owner-only, so an operator with jobs on other accounts
// learns about it at the moment of creation rather than from a failing job.
const configNewFileNotice = `Note: created this configuration file owner-only (mode 0600), so other users on this host cannot read it.
If jobs run as another user, give them MONITORIO_API_KEY (and MONITORIO_PING_API_KEY if set) in their crontab or service environment, point them at their own file with --config / MONITORIO_CONFIG, or chmod this file yourself to share it.`

// persistTestHook is invoked after the temp file is fully written and closed,
// immediately before the atomic rename. Tests set this to simulate a failure
// that must leave the previous valid file in place.
var persistTestHook func() error

// monicliEnvAllowlist is the only environment variable names that may appear
// in verbose configure output. Values are never printed.
var monicliEnvAllowlist = []string{
	"MONITORIO_API_KEY",
	"MONITORIO_PING_API_KEY",
	"MONITORIO_INGEST_KEY",
	"MONITORIO_PING_API_HOST",
	"MONITORIO_INGEST_URL",
	"MONITORIO_CONFIG",
	"MONITORIO_EXCLUDE_TEXT",
	"MONITORIO_HOSTNAME",
	"MONITORIO_LOG",
	"MONITORIO_ENV",
	"MONITORIO_USERS",
	"MONITORIO_API_VERSION",
	"MONITORIO_AUTH_MANAGED",
	"MONITORIO_MACHINE_CREDENTIAL_NAME",
	"MONITORIO_WORKOS_CLIENT_ID",
	"MONITORIO_WORKOS_AUTHKIT_URL",
	"CRONITOR_API_KEY",
	"CRONITOR_PING_API_KEY",
	"CRONITOR_INGEST_KEY",
	"CRONITOR_PING_API_HOST",
	"CRONITOR_CONFIG",
	"CRONITOR_EXCLUDE_TEXT",
	"CRONITOR_HOSTNAME",
	"CRONITOR_LOG",
	"CRONITOR_ENV",
	"CRONITOR_USERS",
	"CRONITOR_API_VERSION",
	"CRONITOR_AUTH_MANAGED",
	"CRONITOR_MACHINE_CREDENTIAL_NAME",
	"CRONITOR_WORKOS_CLIENT_ID",
	"CRONITOR_WORKOS_AUTHKIT_URL",
}

func wrapPersistWriteError(path string, err error) error {
	return fmt.Errorf("the configuration file %s could not be written: %w\n\n%s", path, err, configMigrationGuidance)
}

func wrapPersistDirError(dir string, err error) error {
	return fmt.Errorf("the configuration directory %s could not be created: %w\n\n%s", dir, err, configMigrationGuidance)
}

// persistConfigFile writes credential-bearing Monicli JSON using an atomic
// replace. A new file is created owner-only. An existing file keeps its
// current mode (Unix) or ACL (Windows); nothing narrows access the operator
// did not ask for. Unrelated 0644 writes (debug logs, crontabs) must not use
// this helper.
func persistConfigFile(path string, data []byte) error {
	return persistConfigFileMode(path, data, false)
}

// persistConfigFileMode is persistConfigFile with an explicit choice: when
// restrict is true the written file is owner-only even if it already existed
// with broader access.
func persistConfigFileMode(path string, data []byte, restrict bool) error {
	if path == "" {
		return fmt.Errorf("configuration file path is empty\n\n%s", configMigrationGuidance)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return wrapPersistDirError(dir, err)
	}

	info, err := os.Lstat(path)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return wrapPersistWriteError(path, err)
	}
	if exists {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write configuration through unexpected symlink %s", path)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("configuration path %s is not a regular file", path)
		}
	}

	ownerOnly := !exists || restrict
	if err := atomicWriteConfigFile(path, data, info, exists, ownerOnly); err != nil {
		return err
	}
	switch {
	case !exists:
		fmt.Fprintf(os.Stderr, "\n%s\n%s\n\n", path, configNewFileNotice)
	case !ownerOnly && configReadableByOthers(path, info):
		fmt.Fprintf(os.Stderr, "\n%s\n%s\n\n", path, configSharedReadableNotice)
	}
	return nil
}

// persistCreateTemp makes the staging file next to the destination so the
// final rename stays on one filesystem.
func persistCreateTemp(path string) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(path), ".monicli-config-*.tmp")
}

// persistWriteFn writes the config bytes to the temp file. Tests replace it
// to simulate a failing write and prove the previous file is untouched.
var persistWriteFn = func(f *os.File, data []byte) (int, error) {
	return f.Write(data)
}

// atomicWriteConfigFile stages the new content in a sibling temp file and
// renames it over the destination, so readers see either the old file or the
// new one and a failed write leaves the old file intact.
func atomicWriteConfigFile(path string, data []byte, existing os.FileInfo, exists, ownerOnly bool) error {
	tmp, err := persistCreateTemp(path)
	if err != nil {
		return wrapPersistWriteError(path, err)
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		_ = tmp.Close()
		if !renamed {
			_ = os.Remove(tmpName)
		}
	}()

	if ownerOnly {
		// Restrict before the first byte of the secret is written, and drop
		// any ACL the directory's default ACL put on the new file.
		if err := persistApplyMode(tmp, tmpName, configModeOwnerOnly); err != nil {
			return wrapPersistWriteError(path, err)
		}
		if err := persistClearACL(tmpName); err != nil {
			return wrapPersistWriteError(path, err)
		}
	} else if err := persistCloneAccess(tmpName, path, existing); err != nil {
		return wrapPersistWriteError(path, err)
	}

	if _, err := persistWriteFn(tmp, data); err != nil {
		return wrapPersistWriteError(path, err)
	}
	if err := tmp.Sync(); err != nil {
		return wrapPersistWriteError(path, err)
	}
	if err := tmp.Close(); err != nil {
		return wrapPersistWriteError(path, err)
	}

	if persistTestHook != nil {
		if err := persistTestHook(); err != nil {
			return wrapPersistWriteError(path, err)
		}
	}

	if err := persistReplaceFile(tmpName, path); err != nil {
		return wrapPersistWriteError(path, err)
	}
	renamed = true
	return nil
}

func configFromViper() ConfigFile {
	configData := ConfigFile{}
	configData.ApiKey = viper.GetString(varApiKey)
	configData.PingApiAuthKey = viper.GetString(varPingApiKey)
	configData.PingApiHost = viper.GetString(varPingApiHost)
	configData.ExcludeText = viper.GetStringSlice(varExcludeText)
	configData.Hostname = viper.GetString(varHostname)
	configData.Log = viper.GetString(varLog)
	configData.Env = viper.GetString(varEnv)
	configData.Users = viper.GetString(varUsers)
	configData.ApiVersion = viper.GetString(varApiVersion)
	configData.AuthManaged = viper.GetBool(varAuthManaged)
	configData.MachineCredentialName = viper.GetString(varMachineCredentialName)

	return configData
}

func persistCurrentConfig() error {
	b, err := json.MarshalIndent(configFromViper(), "", "    ")
	if err != nil {
		return err
	}
	return persistConfigFile(configFilePath(), b)
}

// saveSignupCredentials stores the keys returned by signup. It merges them
// into the existing file's JSON so settings the ConfigFile struct does not
// model survive.
func saveSignupCredentials(respApiKey, respPingApiKey string) error {
	viper.Set(varApiKey, respApiKey)
	viper.Set(varPingApiKey, respPingApiKey)

	path := configFilePath()
	merged := map[string]interface{}{}
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &merged) != nil {
			return persistCurrentConfig()
		}
	} else if !os.IsNotExist(err) {
		return wrapPersistWriteError(path, err)
	} else {
		return persistCurrentConfig()
	}
	for k := range merged {
		if strings.EqualFold(k, varApiKey) || strings.EqualFold(k, varPingApiKey) ||
			strings.EqualFold(k, "CRONITOR_API_KEY") || strings.EqualFold(k, "CRONITOR_PING_API_KEY") {
			delete(merged, k)
		}
	}
	merged[varApiKey] = respApiKey
	merged[varPingApiKey] = respPingApiKey
	b, err := json.MarshalIndent(merged, "", "    ")
	if err != nil {
		return err
	}
	return persistConfigFile(path, b)
}

func formatSignupPersistError(writeErr error) error {
	if writeErr == nil {
		return fmt.Errorf("your account was created but credentials could not be saved. Sign in at https://monitor.io or retry authorization. Use --config or MONITORIO_CONFIG if you need a user-writable config file.\n\n%s", configMigrationGuidance)
	}
	return fmt.Errorf("%w\n\nyour account was created but credentials could not be saved. Sign in at https://monitor.io or retry authorization. Use --config or MONITORIO_CONFIG if you need a user-writable config file.\n\n%s", writeErr, configMigrationGuidance)
}

func signupSuccessClientMessage() map[string]string {
	return map[string]string{
		"status":  "ok",
		"message": "Account created. Credentials have been saved.",
	}
}

func secretPresenceLabel(value string) string {
	if value == "" {
		return "Not Set"
	}
	return "Set"
}

func printMonicliEnvSources() {
	fmt.Println("\nEnvironment Variables:")
	for _, name := range monicliEnvAllowlist {
		if _, ok := os.LookupEnv(name); ok {
			fmt.Printf("%s: Set\n", name)
		} else {
			fmt.Printf("%s: Not Set\n", name)
		}
	}
}
