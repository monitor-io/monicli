package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

type ConfigFile struct {
	ApiKey                string   `json:"MONITORIO_API_KEY"`
	PingApiAuthKey        string   `json:"MONITORIO_PING_API_KEY"`
	PingApiHost           string   `json:"MONITORIO_PING_API_HOST,omitempty"`
	ExcludeText           []string `json:"MONITORIO_EXCLUDE_TEXT,omitempty"`
	Hostname              string   `json:"MONITORIO_HOSTNAME"`
	Log                   string   `json:"MONITORIO_LOG"`
	Env                   string   `json:"MONITORIO_ENV"`
	Users                 string   `json:"MONITORIO_USERS"`
	ApiVersion            string   `json:"MONITORIO_API_VERSION,omitempty"`
	AuthManaged           bool     `json:"MONITORIO_AUTH_MANAGED,omitempty"`
	MachineCredentialName string   `json:"MONITORIO_MACHINE_CREDENTIAL_NAME,omitempty"`
}

// configureCmd represents the configure command
var configureCmd = &cobra.Command{
	Use:   "configure",
	Short: "Save configuration variables to the config file",
	Long: `
Optionally write configuration options to a JSON file.

By default, configuration is saved per user:
  Linux/macOS  ~/.config/monicli/config.json (respects $XDG_CONFIG_HOME)
  Windows      %APPDATA%\monicli\config.json

When reading configuration without --config or MONITORIO_CONFIG, monicli also checks
~/.monicli.json, /etc/monicli/config.json, and legacy Cronitor config files
(~/.cronitor.json, ~/.config/cronitor/cronitor.json, /etc/cronitor/cronitor.json).

New config files are created owner-only (mode 0600; owner-restricted ACL on Windows). An existing file keeps its current permissions when saved, so upgrading never changes which users can read it. If the file is readable by other users, configure prints a note after saving.

To make an existing file owner-only, run: monicli configure --restrict
Jobs that run as another user then need MONITORIO_API_KEY (and MONITORIO_PING_API_KEY if set) in their crontab or service environment, or their own file via --config / MONITORIO_CONFIG.

Monicli configuration can be supplied from a file, environment variables, or command line flags.
You can use a default config file for some things and environment variables or command line arguments for others -- the goal is flexibility.

WARNING: --api-key and --ping-api-key appear in shell history and process lists. Prefer environment variables set outside the transcript (export MONITORIO_API_KEY=... in your profile, crontab, or service unit).

Environment variables that are read (CRONITOR_* equivalents are also accepted as fallback):
  MONITORIO_INGEST_KEY (sends pings; uploads exec job output when no API key is set)
  MONITORIO_API_KEY (manages monitors via sync, monitor create, etc.)
  MONITORIO_PING_API_KEY (legacy alias for MONITORIO_INGEST_KEY)
  MONITORIO_PING_API_HOST
  MONITORIO_CONFIG
  MONITORIO_EXCLUDE_TEXT
  MONITORIO_HOSTNAME
  MONITORIO_LOG
  MONITORIO_ENV
  MONITORIO_USERS
  MONITORIO_API_VERSION

Example setting your API key (preferred):
  $ export MONITORIO_API_KEY
  $ monicli configure

Example setting common exclude text for use with 'monicli sync':
  $ monicli configure -e "/var/app/code/path/" -e "/var/app/bin/" -e "> /dev/null"`,
	Run: func(cmd *cobra.Command, args []string) {
		clearManagedAuthMetadataIfReplacingKey(cmd)

		configData := configFromViper()

		fmt.Println("\nConfiguration File:")
		fmt.Println(configFilePath())

		fmt.Println("\nVersion:")
		fmt.Println(Version)

		fmt.Println("\nAPI Key:")
		fmt.Println(secretPresenceLabel(configData.ApiKey))

		fmt.Println("\nAuth Managed:")
		if configData.AuthManaged {
			fmt.Println("Yes")
		} else {
			fmt.Println("No")
		}

		fmt.Println("\nMachine Credential:")
		if configData.MachineCredentialName == "" {
			fmt.Println("Not Set")
		} else {
			fmt.Println(configData.MachineCredentialName)
		}

		fmt.Println("\nPing API Key:")
		fmt.Println(secretPresenceLabel(configData.PingApiAuthKey))

		fmt.Println("\nPing API Host:")
		fmt.Println(normalizePingApiHost(configData.PingApiHost))

		fmt.Println("\nEnvironment:")
		if configData.Env == "" {
			fmt.Println("Not Set")
		} else {
			fmt.Println(configData.Env)
		}

		fmt.Println("\nHostname:")
		fmt.Println(effectiveHostname())

		fmt.Println("\nTimezone Location:")
		fmt.Println(effectiveTimezoneLocationName())

		fmt.Println("\nDebug Log:")
		if viper.GetString(varLog) == "" {
			fmt.Println("Off")
		} else {
			fmt.Println(viper.GetString(varLog))
		}

		fmt.Println("\nUsers:")
		if configData.Users == "" {
			fmt.Println("Current user only")
		} else {
			fmt.Println(configData.Users)
		}

		fmt.Println("\nAPI Version:")
		if configData.ApiVersion == "" {
			fmt.Println("Not Set (API default)")
		} else {
			fmt.Println(configData.ApiVersion)
		}

		if verbose {
			printMonicliEnvSources()
		}

		b, err := json.MarshalIndent(configData, "", "    ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		configPath := configFilePath()
		if err := persistConfigFileMode(configPath, b, configureRestrict); err != nil {
			fmt.Fprintf(os.Stderr, "\nERROR: %v\n\n", err)
			os.Exit(126)
		}
	},
}

var configureRestrict bool

func init() {
	RootCmd.AddCommand(configureCmd)
	configureCmd.Flags().BoolVar(&configureRestrict, "restrict", false, "Make the config file owner-only (0600 / owner-restricted ACL), even if it already exists with broader access")
	configureCmd.Flags().StringSliceP("exclude-from-name", "e", []string{}, "Substring to always exclude from generated monitor name e.g. $ monicli configure -e '> /dev/null' -e '/path/to/app'")
	configureCmd.Flags().String("ping-api-key", "", "Your Monitor.io Ping API key (appears in shell history and process lists; prefer MONITORIO_PING_API_KEY)")
	configureCmd.Flags().String("ping-api-host", "", "Telemetry host for pings, e.g. eu.ingest.monitor.io (default: ingest.monitor.io)")
	configureCmd.Flags().String("log", "", "Path to debug log file")
	configureCmd.Flags().String("env", "", "Environment name (e.g. staging, production)")
	configureCmd.Flags().String("users", "", "Comma-separated list of users whose crontabs to include")

	viper.BindPFlag(varExcludeText, configureCmd.Flags().Lookup("exclude-from-name"))
	viper.BindPFlag(varPingApiKey, configureCmd.Flags().Lookup("ping-api-key"))
	viper.BindPFlag(varPingApiHost, configureCmd.Flags().Lookup("ping-api-host"))
	viper.BindPFlag(varLog, configureCmd.Flags().Lookup("log"))
	viper.BindPFlag(varEnv, configureCmd.Flags().Lookup("env"))
	viper.BindPFlag(varUsers, configureCmd.Flags().Lookup("users"))
}
