package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"io/ioutil"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/monitor-io/monicli/lib"

	"github.com/fatih/color"
	"github.com/getsentry/raven-go"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var Version string = "34.3.0"

var cfgFile string
var userAgent string

// Flags that are either global or used in multiple commands
var apiKey string
var environment string
var debugLog string
var dev bool
var hostname string
var pingApiKey string
var verbose bool
var noStdoutPassthru bool
var users string
var pingApiHostFlag string

// RootCmd represents the base command when called without any subcommands
var RootCmd = &cobra.Command{
	Use:   "monicli",
	Short: shortDescription(Version),
	Long: shortDescription(Version) + `

Command line tools for Monitor.io. See https://monitor.io/docs/cli for details.`,
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fatal(err.Error(), 1)
	}
}

var varApiKey = "MONITORIO_API_KEY"
var varEnv = "MONITORIO_ENV"
var varHostname = "MONITORIO_HOSTNAME"
var varLog = "MONITORIO_LOG"
var varPingApiKey = "MONITORIO_PING_API_KEY"
var varPingApiHost = "MONITORIO_PING_API_HOST"
var varExcludeText = "MONITORIO_EXCLUDE_TEXT"
var varConfig = "MONITORIO_CONFIG"
var varUsers = "MONITORIO_USERS"
var varApiVersion = "MONITORIO_API_VERSION"

// legacyConfigKeys pairs a config file name with the setting it supplies. When
// a file holds several names for one setting, the name listed last wins, so
// each setting's names run from lowest precedence to highest, matching the
// environment variable order in bindEnvVars.
var legacyConfigKeys = [][2]string{
	{"CRONITOR_API_KEY", varApiKey},
	{"CRONITOR_ENV", varEnv},
	{"CRONITOR_HOSTNAME", varHostname},
	{"CRONITOR_LOG", varLog},
	{"CRONITOR_INGEST_KEY", varPingApiKey},
	{"MONITORIO_INGEST_KEY", varPingApiKey},
	{"CRONITOR_PING_API_KEY", varPingApiKey},
	{"CRONITOR_INGEST_URL", varPingApiHost},
	{"CRONITOR_PING_API_HOST", varPingApiHost},
	{"MONITORIO_INGEST_URL", varPingApiHost},
	{"CRONITOR_EXCLUDE_TEXT", varExcludeText},
	{"CRONITOR_CONFIG", varConfig},
	{"CRONITOR_USERS", varUsers},
	{"CRONITOR_API_VERSION", varApiVersion},
	{"CRONITOR_AUTH_MANAGED", varAuthManaged},
	{"CRONITOR_MACHINE_CREDENTIAL_NAME", varMachineCredentialName},
}

func bindEnvVars() {
	_ = viper.BindEnv(varApiKey, "MONITORIO_API_KEY", "CRONITOR_API_KEY")
	_ = viper.BindEnv(varEnv, "MONITORIO_ENV", "CRONITOR_ENV")
	_ = viper.BindEnv(varHostname, "MONITORIO_HOSTNAME", "CRONITOR_HOSTNAME")
	_ = viper.BindEnv(varLog, "MONITORIO_LOG", "CRONITOR_LOG")
	_ = viper.BindEnv(varPingApiKey, "MONITORIO_PING_API_KEY", "CRONITOR_PING_API_KEY", "MONITORIO_INGEST_KEY", "CRONITOR_INGEST_KEY")
	_ = viper.BindEnv(varPingApiHost, "MONITORIO_PING_API_HOST", "MONITORIO_INGEST_URL", "CRONITOR_PING_API_HOST", "CRONITOR_INGEST_URL")
	_ = viper.BindEnv(varExcludeText, "MONITORIO_EXCLUDE_TEXT", "CRONITOR_EXCLUDE_TEXT")
	_ = viper.BindEnv(varConfig, "MONITORIO_CONFIG", "CRONITOR_CONFIG")
	_ = viper.BindEnv(varUsers, "MONITORIO_USERS", "CRONITOR_USERS")
	_ = viper.BindEnv(varApiVersion, "MONITORIO_API_VERSION", "CRONITOR_API_VERSION")
	_ = viper.BindEnv(varAuthManaged, "MONITORIO_AUTH_MANAGED", "CRONITOR_AUTH_MANAGED")
	_ = viper.BindEnv(varMachineCredentialName, "MONITORIO_MACHINE_CREDENTIAL_NAME", "CRONITOR_MACHINE_CREDENTIAL_NAME")
}

func init() {
	lib.SetUserAgentVersion(Version)
	userAgent = lib.UserAgent()
	cobra.OnInitialize(initConfig)

	RootCmd.PersistentFlags().StringVarP(&cfgFile, "config", "c", cfgFile, "Config file")
	RootCmd.PersistentFlags().StringVar(&environment, "env", environment, "Monitor.io Environment")
	RootCmd.PersistentFlags().StringVarP(&apiKey, "api-key", "k", apiKey, "Monitor.io API Key (appears in shell history and process lists; prefer MONITORIO_API_KEY)")
	RootCmd.PersistentFlags().StringVarP(&pingApiKey, "ping-api-key", "p", pingApiKey, "Ingest / Ping API Key (appears in shell history and process lists; prefer MONITORIO_INGEST_KEY)")
	RootCmd.PersistentFlags().StringVar(&pingApiHostFlag, "ping-api-host", pingApiHostFlag, "Telemetry host for pings, e.g. eu.ingest.monitor.io (default: ingest.monitor.io)")
	RootCmd.PersistentFlags().StringVarP(&hostname, "hostname", "n", hostname, "A unique identifier for this host (default: system hostname)")
	RootCmd.PersistentFlags().StringVarP(&debugLog, "log", "l", debugLog, "Write debug logs to supplied file")
	RootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", verbose, "Verbose output")
	RootCmd.PersistentFlags().StringVarP(&users, "users", "u", users, "Comma-separated list of users whose crontabs to include (default: current user only)")

	RootCmd.PersistentFlags().String("api-version", "", "Monitor.io API version (e.g. 2025-11-28)")
	RootCmd.PersistentFlags().BoolVar(&dev, "use-dev", dev, "Dev mode")
	RootCmd.PersistentFlags().MarkHidden("use-dev")

	// Bind flags to viper
	viper.BindPFlag(varApiKey, RootCmd.PersistentFlags().Lookup("api-key"))
	viper.BindPFlag(varEnv, RootCmd.PersistentFlags().Lookup("env"))
	viper.BindPFlag(varHostname, RootCmd.PersistentFlags().Lookup("hostname"))
	viper.BindPFlag(varLog, RootCmd.PersistentFlags().Lookup("log"))
	viper.BindPFlag(varPingApiKey, RootCmd.PersistentFlags().Lookup("ping-api-key"))
	viper.BindPFlag(varPingApiHost, RootCmd.PersistentFlags().Lookup("ping-api-host"))
	viper.BindPFlag(varConfig, RootCmd.PersistentFlags().Lookup("config"))
	viper.BindPFlag(varApiVersion, RootCmd.PersistentFlags().Lookup("api-version"))
	viper.BindPFlag(varUsers, RootCmd.PersistentFlags().Lookup("users"))

	bindEnvVars()
}

// initConfig reads in config file and ENV variables if set.
func initConfig() {
	bindEnvVars()
	viper.AutomaticEnv() // read in environment variables that match
	// ParseFlags has already run. Do this before logging the config path:
	// with --verbose that line would otherwise precede the crontab on stdout.
	stdoutIsCrontab = reserveStdoutForCrontab(discoverCmd.Flags().Args())
	configFile := viper.GetString(varConfig)

	// If a custom config file is specified by flag or env var, use it.
	// Otherwise search the standard Monicli config locations, falling back
	// to legacy Cronitor config files if present.
	if len(configFile) > 0 {
		if len(configFile) < 5 || strings.ToLower(configFile[len(configFile)-5:]) != ".json" {
			if stdoutIsCrontab {
				fmt.Fprintln(os.Stderr, "Error: Config file must be a .json file")
			} else {
				fmt.Println("Error: Config file must be a .json file")
			}
		}
		viper.SetConfigFile(configFile)
	} else if resolved := resolveExistingConfigFilePath(); resolved != "" {
		viper.SetConfigFile(resolved)
	} else {
		viper.SetConfigFile(defaultConfigFilePath())
	}

	// If a config file is found, read it in. A missing file is normal. A file
	// that exists but cannot be read (permissions, a directory, bad JSON) is
	// reported once so a job does not silently run without its settings.
	if err := viper.ReadInConfig(); err == nil {
		log("Reading config from " + viper.ConfigFileUsed())
		applyLegacyConfigDefaults(viper.ConfigFileUsed())
	} else if !configFileMissing(err) {
		path := configFile
		if path == "" {
			path = configFilePath()
		}
		fmt.Fprintf(os.Stderr, "Warning: could not read config file %s (%s)\n", path, configReadFailureReason(err))
	}
}

// applyLegacyConfigDefaults populates viper defaults for MONITORIO_* keys from
// legacy CRONITOR_* keys in the loaded JSON config file. Using SetDefault keeps
// flags, MONITORIO_* env vars, CRONITOR_* env vars, and MONITORIO_* config
// entries at higher precedence.
func applyLegacyConfigDefaults(path string) {
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw map[string]interface{}
	if json.Unmarshal(data, &raw) != nil {
		return
	}
	for _, pair := range legacyConfigKeys {
		for k, v := range raw {
			if strings.EqualFold(k, pair[0]) && v != nil {
				viper.SetDefault(pair[1], v)
			}
		}
	}
}

// configReadFailureReason classifies a config read error without repeating
// the parser's diagnostic, which for some formats quotes the offending line
// and could echo a stored secret.
func configReadFailureReason(err error) string {
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.As(err, &pathErr):
		return "file could not be opened"
	default:
		return "file is not valid JSON"
	}
}

func configFileMissing(err error) bool {
	var notFound viper.ConfigFileNotFoundError
	if errors.As(err, &notFound) {
		return true
	}
	return errors.Is(err, fs.ErrNotExist)
}

func sendPing(endpoint string, uniqueIdentifier string, message string, series string, timestamp float64, duration *float64, exitCode *int, metrics map[string]int, schedule string, group *sync.WaitGroup) {
	if group != nil {
		defer group.Done()
	}

	Client := &http.Client{
		Timeout: time.Second * 10,
	}

	hostname := effectiveHostname()
	pingApiAuthKey := viper.GetString(varPingApiKey)
	apiKey := viper.GetString(varApiKey)
	env := viper.GetString(varEnv)
	pingApiHost := ""
	authenticationKey := ""
	formattedStamp := ""
	formattedDuration := ""
	formattedStatusCode := ""
	formattedMetrics := ""
	formattedSchedule := ""

	if timestamp > 0 {
		formattedStamp = fmt.Sprintf("&stamp=%s", formatStamp(timestamp))
	}

	if len(message) > 0 {
		message = fmt.Sprintf("&msg=%s", url.QueryEscape(truncateString(message, 1000)))
	}

	if len(hostname) > 0 {
		hostname = fmt.Sprintf("&host=%s", url.QueryEscape(truncateString(hostname, 50)))
	}

	if len(env) > 0 {
		env = fmt.Sprintf("&env=%s", url.QueryEscape(truncateString(env, 50)))
	}

	// By passing duration up, we save the computation on the server side
	if duration != nil {
		formattedDuration = fmt.Sprintf("&duration=%s", formatStamp(*duration))
	}

	if schedule != "" {
		formattedSchedule = fmt.Sprintf("&schedule=%s", schedule)
	}

	// We aren't using exit code at time of writing, but we have the field available for healthcheck monitors.
	if exitCode != nil {
		formattedStatusCode = fmt.Sprintf("&status_code=%d", *exitCode)
	}

	// The `series` data is used to match run events with complete or fail. Useful if multiple instances of a job are running.
	if len(series) > 0 {
		series = fmt.Sprintf("&series=%s", series)
	}

	if metrics != nil && len(metrics) > 0 {
		values := url.Values{}
		for key, element := range metrics {
			values.Add("metric", fmt.Sprintf("%s:%d", key, element))
		}
		formattedMetrics = "&" + values.Encode()
	}

	// If a user has set a key specifically for pings, use it.
	if len(pingApiAuthKey) > 0 {
		authenticationKey = pingApiAuthKey
	} else {
		authenticationKey = apiKey
	}

	// If we don't have any authentication key we will need to send an unauthenticated ping.
	// This requires that we have a GUID "monitor code" not a per-user "monitor key"
	if len(authenticationKey) == 0 {
		monitorCodeRegex := regexp.MustCompile(`^[A-Za-z0-9]{3,12}$`)
		if ret := monitorCodeRegex.FindStringSubmatch(uniqueIdentifier); ret == nil {
			log("Cannot send ping: you must provide a valid API key with this command or save a key using 'monicli configure'")
			return
		}
	}

	pingSent := false
	uri := ""
	configuredPingApiHost := normalizePingApiHost(viper.GetString(varPingApiHost))
	for i := 1; i <= 6; i++ {
		if lib.PingHostOverride != "" {
			pingApiHost = lib.PingHostOverride
		} else if dev {
			pingApiHost = "http://localhost:8000"
		} else {
			pingApiHost = pingHostForAttempt(configuredPingApiHost, i)
		}

		// After 2 failed attempts, take a brief random break before trying again
		if i > 2 && lib.PingHostOverride == "" {
			time.Sleep(time.Second * time.Duration(float32(i)*1.5*rand.Float32()))
		}

		if len(authenticationKey) > 0 {
			// Authenticated pings when available
			uri = fmt.Sprintf("%s/ping/%s/%s?state=%s&try=%d%s%s%s%s%s%s%s%s%s", pingApiHost, authenticationKey, uniqueIdentifier, endpoint, i, formattedStamp, message, hostname, formattedDuration, series, formattedStatusCode, formattedMetrics, env, formattedSchedule)
		} else {
			// Fallback to sending an unauthenticated ping
			uri = fmt.Sprintf("%s/%s/%s?try=%d%s%s%s%s%s%s%s%s%s", pingApiHost, uniqueIdentifier, endpoint, i, formattedStamp, message, hostname, formattedDuration, series, formattedStatusCode, formattedMetrics, env, formattedSchedule)
		}

		log("Sending ping " + uri)

		request, _ := http.NewRequest("GET", uri, nil)
		request.Header.Add("User-Agent", userAgent)
		response, err := Client.Do(request)

		if err != nil {
			log(err.Error())
			continue
		}

		_, err = ioutil.ReadAll(response.Body)
		response.Body.Close()

		// Any 2xx is considered a successful response
		if response.StatusCode >= 200 && response.StatusCode < 300 {
			pingSent = true
			break
		}

		// Backoff on any 4xx request, e.g. 429 Too Many Requests
		if response.StatusCode >= 400 && response.StatusCode < 500 {
			pingSent = false
			break
		}
	}

	if !pingSent {
		raven.CaptureErrorAndWait(errors.New("Ping failure; retries exhausted: "+uri), nil)
	}
}

const (
	defaultPingApiHost     = "https://ingest.monitor.io"
	legacyPingApiHost      = "https://cronitor.link"
	fallbackPingApiHost    = "https://monitor.io"
	euPingApiHost          = "https://eu.ingest.monitor.io"
	euLegacyPingApiHost    = "https://eu.cronitor.link"
)

// normalizePingApiHost turns MONITORIO_PING_API_HOST into a base URL. A bare
// host such as eu.ingest.monitor.io gets https://; an empty value means the default.
func normalizePingApiHost(host string) string {
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	if host == "" {
		return defaultPingApiHost
	}
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	return host
}

// pingHostForAttempt picks the host for a ping attempt. Monitor.io / Cronitor
// ingest hosts fall back within their region from the third attempt so a
// single-domain outage does not drop pings (US: ingest.monitor.io ->
// cronitor.link -> monitor.io; EU: eu.ingest.monitor.io <-> eu.cronitor.link).
// Other hosts, such as a private proxy, are used for every attempt so traffic
// never bypasses them.
func pingHostForAttempt(configured string, attempt int) string {
	if attempt <= 2 || attempt%2 == 0 {
		return configured
	}
	parsed, err := url.Parse(configured)
	if err != nil {
		return configured
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "ingest.monitor.io":
		if attempt == 3 {
			return legacyPingApiHost
		}
		return fallbackPingApiHost
	case "cronitor.link":
		if attempt == 3 {
			return defaultPingApiHost
		}
		return fallbackPingApiHost
	case "eu.ingest.monitor.io":
		return euLegacyPingApiHost
	case "eu.cronitor.link":
		return euPingApiHost
	default:
		if strings.HasSuffix(host, ".ingest.monitor.io") || strings.HasSuffix(host, ".cronitor.link") {
			return fallbackPingApiHost
		}
		return configured
	}
}

func effectiveHostname() string {
	if len(viper.GetString(varHostname)) > 0 {
		return viper.GetString(varHostname)
	}

	hostname, _ := os.Hostname()
	return hostname
}

func effectiveTimezoneLocationName() lib.TimezoneLocationName {

	if runtime.GOOS == "windows" {
		out, err := exec.Command("powershell", "-NoProfile", "-c", "(Get-TimeZone | Select-Object -First 1 -Property Id).Id | Write-Output").CombinedOutput()
		if err == nil {
			return lib.TimezoneLocationName{strings.TrimSpace(fmt.Sprintf("%s", out))}
		}
	}

	// First, check if a TZ or CRON_TZ environemnt variable is set -- Diff var used by diff distros
	if locale, isSetFlag := os.LookupEnv("TZ"); isSetFlag {
		return lib.TimezoneLocationName{locale}
	}

	if locale, isSetFlag := os.LookupEnv("CRON_TZ"); isSetFlag {
		return lib.TimezoneLocationName{locale}
	}

	// Attempt to parse timedatectl (should work on FreeBSD, many linux distros)
	if output, err := exec.Command("timedatectl").Output(); err == nil {
		outputString := strings.Replace(string(output), "Time zone", "Timezone", -1)
		r := regexp.MustCompile(`(?m:Timezone:\s+(\S+).+$)`)
		if ret := r.FindStringSubmatch(outputString); ret != nil && len(ret) > 1 {
			return lib.TimezoneLocationName{ret[1]}
		}
	}

	// If /etc/localtime is a symlink, check what it is linking to
	if localtimeFile, err := os.Lstat("/etc/localtime"); err == nil && localtimeFile.Mode()&os.ModeSymlink == os.ModeSymlink {
		if symlink, _ := os.Readlink("/etc/localtime"); len(symlink) > 0 {
			if strings.Contains(symlink, "UTC") {
				return lib.TimezoneLocationName{"UTC"}
			}

			symlinkParts := strings.Split(symlink, "/")
			return lib.TimezoneLocationName{strings.Join(symlinkParts[len(symlinkParts)-2:], "/")}
		}
	}

	// If we happen to have an /etc/timezone, no guarantee it's used, but read that
	if locale, err := ioutil.ReadFile("/etc/timezone"); err == nil {
		return lib.TimezoneLocationName{string(locale)}
	}

	return lib.TimezoneLocationName{""}
}

func defaultConfigFileDirectory() string {
	if runtime.GOOS == "windows" {
		if dir, err := os.UserConfigDir(); err == nil && dir != "" {
			return filepath.Join(dir, "monicli")
		}
		return fmt.Sprintf("%s\\ProgramData\\Monicli", os.Getenv("SYSTEMDRIVE"))
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "monicli")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "monicli")
	}
	return "/etc/monicli"
}

func defaultConfigFilePath() string {
	return filepath.Join(defaultConfigFileDirectory(), "config.json")
}

// configSearchPaths returns the ordered fallback paths checked when reading
// config without an explicit --config / MONITORIO_CONFIG / CRONITOR_CONFIG.
func configSearchPaths() []string {
	paths := []string{defaultConfigFilePath()}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths, filepath.Join(home, ".monicli.json"))
	}
	if runtime.GOOS == "windows" {
		if sd := os.Getenv("SYSTEMDRIVE"); sd != "" {
			paths = append(paths, filepath.Join(sd+`\`, "ProgramData", "Monicli", "config.json"))
		}
	} else {
		paths = append(paths, "/etc/monicli/config.json")
	}
	// Legacy Cronitor config locations (read-only fallback for migration).
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		paths = append(paths,
			filepath.Join(home, ".cronitor.json"),
			filepath.Join(home, ".config", "cronitor", "cronitor.json"),
		)
	}
	if runtime.GOOS == "windows" {
		if sd := os.Getenv("SYSTEMDRIVE"); sd != "" {
			paths = append(paths, filepath.Join(sd+`\`, "ProgramData", "Cronitor", "cronitor.json"))
		}
	} else {
		paths = append(paths, "/etc/cronitor/cronitor.json")
	}
	return paths
}

func resolveExistingConfigFilePath() string {
	for _, p := range configSearchPaths() {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func truncateString(s string, length int) string {
	if len(s) <= length {
		return s
	}

	return s[:length]
}

func printSuccessText(message string, indent bool) {
	if isAutoDiscover || isSilent {
		log(message)
	} else {
		color := color.New(color.FgHiGreen)

		if indent {
			color.Println(fmt.Sprintf(" |--► %s", message))
		} else {
			color.Println(fmt.Sprintf("----► %s", message))
		}
	}
}

func printDoneText(message string, indent bool) {
	if isAutoDiscover || isSilent {
		log(message)
	} else {
		printSuccessText(message+" ✔", indent)
	}
}

func printWarningText(message string, indent bool) {
	if isAutoDiscover || isSilent {
		log(message)
	} else {
		color := color.New(color.FgHiYellow)

		if indent {
			color.Println(fmt.Sprintf(" |--► %s", message))
		} else {
			color.Println(fmt.Sprintf("----► %s", message))
		}
	}
}

func printErrorText(message string, indent bool) {
	if isAutoDiscover || isSilent {
		log(message)
	} else {
		red := color.New(color.FgHiRed)
		if indent {
			red.Println(fmt.Sprintf(" |--► %s", message))
		} else {
			red.Println(fmt.Sprintf("----► %s", message))
		}
	}
}

func printLn() {
	if isAutoDiscover || isSilent {
		return
	}

	fmt.Println()
}

func isPathToDirectory(path string) bool {
	fileInfo, err := os.Stat(path)
	if err != nil {
		return false
	}

	return fileInfo.Mode().IsDir()
}

func log(msg string) {
	msg = redactSecrets(msg)
	debugLog := viper.GetString(varLog)
	if len(debugLog) > 0 {
		f, _ := os.OpenFile(debugLog, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0644)
		defer f.Close()
		f.WriteString(msg + "\n")
	}

	if verbose {
		// sync --auto on one crontab file owns stdout (`... | crontab -`).
		// Verbose text there would be installed as the crontab.
		if stdoutIsCrontab {
			fmt.Fprintln(os.Stderr, msg)
			return
		}
		fmt.Println(msg)
	}
}

func fatal(msg string, exitCode int) {
	reportError(msg)
	os.Exit(exitCode)
}

// reportError writes a redacted error to stderr and the debug log.
// It does not exit, so a caller can still print a crontab on stdout.
func reportError(msg string) {
	msg = redactSecrets(msg)
	debugLog := viper.GetString(varLog)
	if len(debugLog) > 0 {
		f, _ := os.OpenFile(debugLog, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0644)
		defer f.Close()
		f.WriteString(msg + "\n")
	}

	fmt.Fprintln(os.Stderr, msg)
}

// redactSecrets removes remembered secrets and the configured API / ping keys
// from log lines, verbose output, and errors.
func redactSecrets(msg string) string {
	msg = redactIntegrationLogMessage(msg)
	for _, secret := range []string{
		viper.GetString(varApiKey),
		viper.GetString(varPingApiKey),
	} {
		if secret != "" {
			msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
		}
	}
	return msg
}

func makeStamp() float64 {
	return float64(time.Now().UnixNano()) / float64(time.Second)
}

func formatStamp(timestamp float64) string {
	return strconv.FormatFloat(timestamp, 'f', 3, 64)
}

func shortDescription(version string) string {
	return fmt.Sprintf("Monicli version %s", version)
}

func getMonitorioAPI() *lib.MonitorioAPI {
	return &lib.MonitorioAPI{
		IsDev:          dev,
		IsAutoDiscover: isAutoDiscover,
		ApiKey:         viper.GetString(varApiKey),
		UserAgent:      userAgent,
		Logger:         log,
	}
}

func configFilePath() string {
	// First check if there's a config file path from viper (which includes env vars and flags)
	if configPath := viper.GetString(varConfig); len(configPath) > 0 {
		return configPath
	}

	// Fall back to default location if no custom path specified
	return defaultConfigFilePath()
}

// parseUsers parses the MONITORIO_USERS config value into a slice of usernames
func parseUsers() []string {
	usersConfig := viper.GetString(varUsers)
	if usersConfig == "" {
		return []string{} // Return empty slice for default behavior
	}

	// Split by comma and clean up each username
	users := strings.Split(usersConfig, ",")
	var cleanUsers []string
	for _, user := range users {
		user = strings.TrimSpace(user)
		if user != "" {
			cleanUsers = append(cleanUsers, user)
		}
	}

	return cleanUsers
}
