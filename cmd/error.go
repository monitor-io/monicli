package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/monitor-io/monicli/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	errorFormat string
	errorOutput string
	errorData   string
	errorYes    bool
)

var errorCmd = &cobra.Command{
	Use:     "error",
	Aliases: []string{"errors"},
	Short:   "Manage error tracking: error groups, events, Error Apps, and source maps",
	Long: `Manage error tracking for the Error Apps your SDKs report to.

An Error App (app_<16 hex>) holds the ingest key an SDK sends errors with.
Matching errors are collected in an error group (err_<16 hex>), and each group
has events. Status (open, resolved, ignored) is tracked per environment.

JavaScript errors collected by a RUM site are separate: use 'monicli site error'.

Reading needs an API key with the errors:read scope, and changes need errors:write.

Examples:
  monicli error list --status open --env production
  monicli error get <error-key>
  monicli error update <error-key> --status resolved
  monicli error event list <error-key>
  monicli error event get <error-key> <event-id>
  monicli error app list
  monicli error app create --name "Billing API"
  monicli error app rotate-key <app-key>
  monicli error sourcemap upload <app-key> dist/app.js.map --release 1.4.2

For full API documentation:
  Humans: https://monitor.io/docs/errors-api
  Agents: https://monitor.io/docs/errors-api.md`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

// --- ERROR GROUPS ---
var errorListCmd = &cobra.Command{
	Use:   "list",
	Short: "List error groups",
	Long: `List error groups, most recently seen first.

With --env, only groups seen in that environment are listed, and status, counts,
and times are for that environment.

Examples:
  monicli error list
  monicli error list --status open --level error,fatal
  monicli error list --app app_0123456789abcdef --env production
  monicli error list --alerted
  monicli error list --alerted=false
  monicli error list --start 2026-12-01T00:00:00Z --end 2026-12-08T00:00:00Z
  monicli error list --search TimeoutError --order-by -event_count
  monicli error list --page 2 --page-size 100 --format json`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET("/errors", errorParams(cmd))
		if !errorResponseOK("list errors", resp, err) {
			return
		}
		if errorFormat == "json" {
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
			return
		}

		var result struct {
			errorPage
			Data []struct {
				Key          string   `json:"key"`
				App          errorRef `json:"app"`
				Title        string   `json:"title"`
				Level        string   `json:"level"`
				LastSeen     string   `json:"last_seen"`
				EventCount   int64    `json:"event_count"`
				Environments []struct {
					Key    string `json:"key"`
					Status string `json:"status"`
				} `json:"environments"`
			} `json:"data"`
		}
		if !decodeErrorResponse(resp, &result) {
			return
		}
		table := &UITable{Headers: []string{"KEY", "APP", "STATUS", "LEVEL", "EVENTS", "LAST SEEN", "TITLE"}}
		for _, g := range result.Data {
			statuses := make([]string, len(g.Environments))
			for i, env := range g.Environments {
				statuses[i] = env.Key + ":" + env.Status
			}
			table.Rows = append(table.Rows, []string{
				g.Key, errorCell(g.App.Name), errorCell(strings.Join(statuses, " ")), g.Level,
				fmt.Sprintf("%d", g.EventCount), errorTime(g.LastSeen), errorCell(g.Title),
			})
		}
		writeCLIOutput(errorOutput, table.Render()+result.footer("error groups"))
	},
}

var errorGetCmd = &cobra.Command{
	Use:   "get <error-key>",
	Short: "Get an error group and its latest event",
	Long: `Get an error group as JSON: status per environment, hourly counts for the
last 24 hours, and the latest event with its stack trace.

Examples:
  monicli error get err_0123456789abcdef
  monicli error get err_0123456789abcdef --env production`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET(errorPath(args[0]), errorParams(cmd))
		if errorResponseOK("get error", resp, err) {
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorUpdateCmd = &cobra.Command{
	Use:   "update <error-key>",
	Short: "Resolve, ignore, or reopen an error group",
	Long: `Change an error group's status, and print the updated group as JSON.

Without --env, the status changes in every environment. A resolved error that
happens again is a regression and alerts. An ignored error does not alert until
you set it back to open.

Examples:
  monicli error update err_0123456789abcdef --status resolved
  monicli error update err_0123456789abcdef --status ignored --env staging
  monicli error update err_0123456789abcdef --status open`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		fields := errorParams(cmd)
		if fields["status"] == "" {
			failAndExit("Status required. Use --status resolved, ignored, or open")
			return
		}
		body, _ := json.Marshal(fields)
		resp, err := lib.NewAPIClient(dev, log).PATCH(errorPath(args[0]), body, nil)
		if errorResponseOK("update error", resp, err) {
			successForFormat("json", fmt.Sprintf("Error '%s' updated", args[0]))
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

// --- EVENTS ---
var errorEventCmd = &cobra.Command{
	Use:     "event",
	Aliases: []string{"events"},
	Short:   "Read the events in an error group",
	Long: `Read the events in an error group.

Examples:
  monicli error event list <error-key>
  monicli error event get <error-key> <event-id>`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

var errorEventListCmd = &cobra.Command{
	Use:   "list <error-key>",
	Short: "List an error group's events",
	Long: `List an error group's events, newest first. When there are more, the output
ends with the --cursor value for the next page (next_cursor in JSON).

Examples:
  monicli error event list err_0123456789abcdef
  monicli error event list err_0123456789abcdef --env production --limit 20
  monicli error event list err_0123456789abcdef --app app_0123456789abcdef
  monicli error event list err_0123456789abcdef --cursor <next-cursor> --format json`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET(errorPath(args[0])+"/events", errorParams(cmd))
		if !errorResponseOK("list error events", resp, err) {
			return
		}
		if errorFormat == "json" {
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
			return
		}

		var result struct {
			NextCursor string `json:"next_cursor"`
			Data       []struct {
				EventID     string   `json:"event_id"`
				Environment errorRef `json:"environment"`
				Timestamp   string   `json:"timestamp"`
				Level       string   `json:"level"`
				Release     string   `json:"release"`
				Title       string   `json:"title"`
			} `json:"data"`
		}
		if !decodeErrorResponse(resp, &result) {
			return
		}
		table := &UITable{Headers: []string{"EVENT ID", "TIME", "ENVIRONMENT", "LEVEL", "RELEASE", "TITLE"}}
		for _, e := range result.Data {
			table.Rows = append(table.Rows, []string{
				e.EventID, errorTime(e.Timestamp), errorCell(e.Environment.Name), e.Level, errorCell(e.Release), errorCell(e.Title),
			})
		}
		output := table.Render()
		if result.NextCursor != "" {
			output += mutedStyle.Render("\nMore events: --cursor " + result.NextCursor)
		}
		writeCLIOutput(errorOutput, output)
	},
}

var errorEventGetCmd = &cobra.Command{
	Use:   "get <error-key> <event-id>",
	Short: "Get one error event",
	Long: `Get one error event as JSON, with its stack trace, breadcrumbs, and tags.

Examples:
  monicli error event get err_0123456789abcdef 7ed21b04c0dcde1c638e5c8480ad0026`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET(errorPath(args[0])+"/events/"+url.PathEscape(args[1]), nil)
		if errorResponseOK("get error event", resp, err) {
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

// --- ERROR APPS ---
var errorAppCmd = &cobra.Command{
	Use:     "app",
	Aliases: []string{"apps"},
	Short:   "Manage Error Apps and their ingest keys",
	Long: `Manage Error Apps. Configure an SDK with the app's ingest_key to send it errors.

The list table masks ingest keys. --format json and the other commands print
them as the API returns them: in full when your API key has the errors:write
scope, and shortened to the first and last 4 characters when it does not. Files
written with --output are owner-only.

Examples:
  monicli error app list
  monicli error app get <app-key>
  monicli error app create --name "Billing API"
  monicli error app update <app-key> --data '{"allow_pings":false}'
  monicli error app rotate-key <app-key>
  monicli error app delete <app-key>`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

var errorAppListCmd = &cobra.Command{
	Use:   "list",
	Short: "List Error Apps",
	Long: `List Error Apps, newest first. The table masks each ingest key; --format json
prints them in full when your API key has the errors:write scope.

Examples:
  monicli error app list
  monicli error app list --page 2 --page-size 100
  monicli error app list --format json`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET("/error-apps", errorParams(cmd))
		if !errorResponseOK("list Error Apps", resp, err) {
			return
		}
		if errorFormat == "json" {
			writeSecretOutput(errorOutput, FormatJSON(resp.Body))
			return
		}

		var result struct {
			errorPage
			Data []struct {
				Key         string `json:"key"`
				Name        string `json:"name"`
				IngestKey   string `json:"ingest_key"`
				AllowPings  bool   `json:"allow_pings"`
				LastEventAt string `json:"last_event_at"`
			} `json:"data"`
		}
		if !decodeErrorResponse(resp, &result) {
			return
		}
		table := &UITable{Headers: []string{"NAME", "KEY", "INGEST KEY", "PINGS", "LAST EVENT"}}
		for _, app := range result.Data {
			pings := "off"
			if app.AllowPings {
				pings = "on"
			}
			lastEvent := "never"
			if app.LastEventAt != "" {
				lastEvent = errorTime(app.LastEventAt)
			}
			ingestKey := app.IngestKey
			// Without errors:write the API has shortened the key itself.
			if !strings.Contains(ingestKey, "…") {
				ingestKey = maskAPIKey(ingestKey)
			}
			table.Rows = append(table.Rows, []string{errorCell(app.Name), app.Key, ingestKey, pings, lastEvent})
		}
		writeSecretOutput(errorOutput, table.Render()+result.footer("Error Apps"))
	},
}

var errorAppGetCmd = &cobra.Command{
	Use:   "get <app-key>",
	Short: "Get an Error App",
	Long: `Get an Error App as JSON. delete_impact lists the monitors that deleting the
app would delete or change.

Examples:
  monicli error app get app_0123456789abcdef`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET(errorAppPath(args[0]), nil)
		if errorResponseOK("get Error App", resp, err) {
			writeSecretOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorAppCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an Error App",
	Long: `Create an Error App, and print it as JSON with its ingest key.

Fields:
  name                       Unique name, up to 128 characters (required)
  allow_pings                Let the ingest key also send job and heartbeat pings.
                             Set it to false for a key that ships in browser code
                             (default true)
  filter_browser_extensions  Drop JavaScript errors thrown by browser extensions
                             (default true)
  create_monitor             Also create a monitor that alerts on new and regressed
                             errors (default true)

Examples:
  monicli error app create --name "Billing API"
  monicli error app create --data '{"name":"Web App","allow_pings":false}'
  monicli error app create --data '{"name":"Worker","create_monitor":false}' --output worker-app.json`,
	Args: cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		var body []byte
		hasName := cmd.Flags().Changed("name")
		hasData := cmd.Flags().Changed("data") || errorData != ""
		switch {
		case hasName && hasData:
			failAndExit("Use --name or --data, not both")
			return
		case hasName:
			name, _ := cmd.Flags().GetString("name")
			if strings.TrimSpace(name) == "" {
				failAndExit("Name cannot be empty")
				return
			}
			body, _ = json.Marshal(map[string]string{"name": name})
		case !hasData:
			failAndExit(`Name or data required. Use --name "Billing API" or --data '{...}'`)
			return
		default:
			var ok bool
			body, ok = errorRequestBody()
			if !ok {
				return
			}
		}
		resp, err := lib.NewAPIClient(dev, log).POST("/error-apps", body, nil)
		if errorResponseOK("create Error App", resp, err) {
			successForFormat("json", "Error App created")
			writeSecretOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorAppUpdateCmd = &cobra.Command{
	Use:   "update <app-key>",
	Short: "Update an Error App",
	Long: `Update an Error App, and print it as JSON. Fields you leave out keep their values.

Fields: name, allow_pings, filter_browser_extensions

Examples:
  monicli error app update app_0123456789abcdef --data '{"name":"Payments API"}'
  monicli error app update app_0123456789abcdef --data '{"allow_pings":false,"filter_browser_extensions":true}'`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		body, ok := errorRequestBody()
		if !ok {
			return
		}
		resp, err := lib.NewAPIClient(dev, log).PATCH(errorAppPath(args[0]), body, nil)
		if errorResponseOK("update Error App", resp, err) {
			successForFormat("json", fmt.Sprintf("Error App '%s' updated", args[0]))
			writeSecretOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorAppRotateKeyCmd = &cobra.Command{
	Use:   "rotate-key <app-key>",
	Short: "Replace an Error App's ingest key",
	Long: `Replace an Error App's ingest key, and print the app as JSON with the new key.
The old key stops working immediately, so anything still using it stops sending
errors and pings until you update it.

Asks for confirmation unless --yes is set.

Examples:
  monicli error app rotate-key app_0123456789abcdef
  monicli error app rotate-key app_0123456789abcdef --yes --output billing-app.json`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		prompt := fmt.Sprintf("The old ingest key stops working immediately. Rotate the ingest key for %s?", args[0])
		if err := confirmAccountChange(prompt, errorYes); err != nil {
			failAndExit(fmt.Sprintf("Ingest key for '%s' not rotated: %s", args[0], err))
			return
		}
		resp, err := lib.NewAPIClient(dev, log).POST(errorAppPath(args[0])+"/rotate-key", nil, nil)
		if errorResponseOK("rotate ingest key", resp, err) {
			successForFormat("json", fmt.Sprintf("Ingest key for '%s' rotated", args[0]))
			writeSecretOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorAppDeleteCmd = &cobra.Command{
	Use:   "delete <app-key>",
	Short: "Delete an Error App with its error groups and events",
	Long: `Delete an Error App, its error groups, its events, and its source maps. Monitors
that watch only this app are deleted too: 'monicli error app get' lists them under
delete_impact. This cannot be undone.

Asks for confirmation unless --yes is set.

Examples:
  monicli error app delete app_0123456789abcdef
  monicli error app delete app_0123456789abcdef --yes`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		prompt := fmt.Sprintf("This also deletes the app's error groups, events, source maps, and any monitors that watch only this app. It cannot be undone. Delete Error App %s?", args[0])
		if err := confirmAccountChange(prompt, errorYes); err != nil {
			failAndExit(fmt.Sprintf("Error App '%s' not deleted: %s", args[0], err))
			return
		}
		resp, err := lib.NewAPIClient(dev, log).DELETE(errorAppPath(args[0]), nil, nil)
		if errorResponseOK("delete Error App", resp, err) {
			successForFormat(errorFormat, fmt.Sprintf("Error App '%s' deleted", args[0]))
		}
	},
}

// --- SOURCE MAPS ---
var errorSourcemapCmd = &cobra.Command{
	Use:     "sourcemap",
	Aliases: []string{"sourcemaps"},
	Short:   "Manage an Error App's source maps",
	Long: `Manage the source maps that turn minified JavaScript stack traces back into
your original code.

Examples:
  monicli error sourcemap list <app-key>
  monicli error sourcemap upload <app-key> dist/app.js.map --release 1.4.2
  monicli error sourcemap delete <app-key> <sourcemap-id>`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

var errorSourcemapListCmd = &cobra.Command{
	Use:   "list <app-key>",
	Short: "List an Error App's source maps",
	Long: `List an Error App's source maps, newest first.

Examples:
  monicli error sourcemap list app_0123456789abcdef
  monicli error sourcemap list app_0123456789abcdef --release 1.4.2 --format json`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).GET(errorAppPath(args[0])+"/sourcemaps", errorParams(cmd))
		if !errorResponseOK("list source maps", resp, err) {
			return
		}
		if errorFormat == "json" {
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
			return
		}

		var result struct {
			errorPage
			Data []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Release string `json:"release"`
				DebugID string `json:"debug_id"`
				Size    int64  `json:"size"`
				Created string `json:"created"`
			} `json:"data"`
		}
		if !decodeErrorResponse(resp, &result) {
			return
		}
		table := &UITable{Headers: []string{"ID", "NAME", "RELEASE", "DEBUG ID", "BYTES", "CREATED"}}
		for _, m := range result.Data {
			table.Rows = append(table.Rows, []string{
				m.ID, errorCell(m.Name), errorCell(m.Release), m.DebugID, fmt.Sprintf("%d", m.Size), errorTime(m.Created),
			})
		}
		writeCLIOutput(errorOutput, table.Render()+result.footer("source maps"))
	},
}

var errorSourcemapUploadCmd = &cobra.Command{
	Use:   "upload <app-key> <file>...",
	Short: "Upload source maps",
	Long: `Upload one or more version 3 source maps (up to 50 per command), and print them
as JSON. Uploading the same debug ID, or the same release and name, replaces the
earlier map.

A map is matched to a stack frame by its debug ID, or by release and name. Pass
--release, the release your SDK reports, unless the maps contain debug IDs.

The name is the JavaScript file's URL or path and defaults to the file name
without .map. Pass one --name per file, in the same order, when files in different
folders share a name.

Examples:
  monicli error sourcemap upload app_0123456789abcdef dist/app.js.map --release 1.4.2
  monicli error sourcemap upload app_0123456789abcdef a/index.js.map b/index.js.map --release 1.4.2 --name a/index.js --name b/index.js
  monicli error sourcemap upload app_0123456789abcdef dist/app.js.map --debug-id 6f1c8a52-3b7e-4d19-9a40-2c5e8d7f1b03`,
	Args: cobra.MinimumNArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		names, _ := cmd.Flags().GetStringArray("name")
		release, _ := cmd.Flags().GetString("release")
		debugID, _ := cmd.Flags().GetString("debug-id")

		contentType, body, err := sourcemapForm(args[1:], names, release, debugID)
		if err != nil {
			failAndExit(fmt.Sprintf("Failed to upload source maps: %s", err))
			return
		}
		resp, err := lib.NewAPIClient(dev, log).POSTForm(errorAppPath(args[0])+"/sourcemaps", contentType, body)
		if errorResponseOK("upload source maps", resp, err) {
			successForFormat("json", "Source maps uploaded")
			writeCLIOutput(errorOutput, FormatJSON(resp.Body))
		}
	},
}

var errorSourcemapDeleteCmd = &cobra.Command{
	Use:   "delete <app-key> <sourcemap-id>",
	Short: "Delete a source map",
	Long: `Delete a source map. 'monicli error sourcemap list' shows the IDs.

Examples:
  monicli error sourcemap delete app_0123456789abcdef <sourcemap-id>`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		resp, err := lib.NewAPIClient(dev, log).DELETE(errorAppPath(args[0])+"/sourcemaps/"+url.PathEscape(args[1]), nil, nil)
		if errorResponseOK("delete source map", resp, err) {
			successForFormat(errorFormat, fmt.Sprintf("Source map '%s' deleted", args[1]))
		}
	},
}

func init() {
	RootCmd.AddCommand(errorCmd)
	errorCmd.AddCommand(errorListCmd, errorGetCmd, errorUpdateCmd, errorEventCmd, errorAppCmd, errorSourcemapCmd)
	errorEventCmd.AddCommand(errorEventListCmd, errorEventGetCmd)
	errorAppCmd.AddCommand(errorAppListCmd, errorAppGetCmd, errorAppCreateCmd, errorAppUpdateCmd, errorAppRotateKeyCmd, errorAppDeleteCmd)
	errorSourcemapCmd.AddCommand(errorSourcemapListCmd, errorSourcemapUploadCmd, errorSourcemapDeleteCmd)

	errorCmd.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		if err := validateOutputFormat(errorFormat); err != nil {
			failAndExit(err.Error())
		}
	}
	errorCmd.PersistentFlags().StringVar(&errorFormat, "format", "", "Output format: json, table (table applies to lists)")
	errorCmd.PersistentFlags().StringVarP(&errorOutput, "output", "o", "", "Write output to file")

	errorListCmd.Flags().String("app", "", "Filter by Error App key (comma-separated for several)")
	errorListCmd.Flags().String("env", "", "Filter by environment key or name")
	errorListCmd.Flags().String("status", "", "Filter by status: open, resolved, ignored")
	errorListCmd.Flags().String("level", "", "Filter by level: fatal, error, warning, info, debug (comma-separated for several)")
	errorListCmd.Flags().Bool("alerted", false, "Only groups with an alerted issue; --alerted=false for groups without one")
	errorListCmd.Flags().String("start", "", "Last seen at or after (ISO 8601 or unix seconds)")
	errorListCmd.Flags().String("end", "", "Last seen at or before (ISO 8601 or unix seconds)")
	errorListCmd.Flags().String("search", "", "Search title, location, type, or key")
	errorListCmd.Flags().String("order-by", "", "Sort: last_seen, first_seen, event_count (prefix - for desc; default -last_seen)")

	errorGetCmd.Flags().String("env", "", "Show status, counts, and latest event for one environment key or name")

	errorUpdateCmd.Flags().String("status", "", "New status: resolved, ignored, open (required)")
	errorUpdateCmd.Flags().String("env", "", "Environment key or name (default: every environment)")

	errorEventListCmd.Flags().String("env", "", "Filter by environment key or name")
	errorEventListCmd.Flags().String("app", "", "Filter by Error App key")
	errorEventListCmd.Flags().String("cursor", "", "Cursor for the next page, from next_cursor")
	errorEventListCmd.Flags().Int("limit", 50, "Events to return (max 200)")

	errorSourcemapListCmd.Flags().String("release", "", "Filter by release")

	for _, cmd := range []*cobra.Command{errorListCmd, errorAppListCmd, errorSourcemapListCmd} {
		cmd.Flags().Int("page", 1, "Page number")
		cmd.Flags().Int("page-size", 50, "Results per page (max 200)")
	}
	for _, cmd := range []*cobra.Command{errorAppCreateCmd, errorAppUpdateCmd} {
		cmd.Flags().StringVarP(&errorData, "data", "d", "", "JSON payload")
	}
	errorAppCreateCmd.Flags().String("name", "", "Error App name (shorthand for --data '{\"name\":\"...\"}')")
	errorAppRotateKeyCmd.Flags().BoolVar(&errorYes, "yes", false, "Rotate without prompting")
	errorAppDeleteCmd.Flags().BoolVar(&errorYes, "yes", false, "Delete without prompting")

	errorSourcemapUploadCmd.Flags().String("release", "", "Release the source maps belong to")
	errorSourcemapUploadCmd.Flags().StringArray("name", nil, "JavaScript file URL or path (repeatable, one per file)")
	errorSourcemapUploadCmd.Flags().String("debug-id", "", "Debug ID (UUID), for a single file that does not contain one")
}

func errorPath(key string) string {
	return "/errors/" + url.PathEscape(key)
}

func errorAppPath(key string) string {
	return "/error-apps/" + url.PathEscape(key)
}

// errorParamNames maps flags to the names the API uses for them.
var errorParamNames = map[string]string{
	"app": "app", "env": "env", "status": "status", "level": "level", "alerted": "alerted",
	"start": "start", "end": "end", "search": "q", "order-by": "orderBy",
	"page": "page", "page-size": "pageSize", "cursor": "cursor", "limit": "limit", "release": "release",
}

// errorParams returns the API parameters for the flags the user set.
func errorParams(cmd *cobra.Command) map[string]string {
	params := make(map[string]string)
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if name, ok := errorParamNames[f.Name]; ok && f.Changed {
			params[name] = f.Value.String()
		}
	})
	return params
}

func errorRequestBody() ([]byte, bool) {
	if errorData == "" {
		failAndExit("Data required. Use --data '{...}'")
		return nil, false
	}
	var js json.RawMessage
	if err := json.Unmarshal([]byte(errorData), &js); err != nil {
		failAndExit(fmt.Sprintf("Invalid JSON: %s", err))
		return nil, false
	}
	return []byte(errorData), true
}

// errorResponseOK reports whether a request succeeded. If not, it prints why and exits.
func errorResponseOK(action string, resp *lib.APIResponse, err error) bool {
	switch {
	case err != nil:
		failAndExit(fmt.Sprintf("Failed to %s: %s", action, err))
	case resp.IsSuccess():
		return true
	case resp.IsNotFound() && !json.Valid(resp.Body):
		// A malformed key matches no API route, so the body is an HTML page.
		failAndExit(fmt.Sprintf("Failed to %s: not found. Check the key or ID", action))
	default:
		failAndExit(fmt.Sprintf("API Error (%d): %s", resp.StatusCode, resp.ParseError()))
	}
	return false
}

func decodeErrorResponse(resp *lib.APIResponse, v interface{}) bool {
	if err := json.Unmarshal(resp.Body, v); err != nil {
		failAndExit(fmt.Sprintf("Failed to parse response: %s", err))
		return false
	}
	return true
}

type errorRef struct {
	Name string `json:"name"`
}

type errorPage struct {
	Page       int `json:"page"`
	PageCount  int `json:"page_count"`
	TotalCount int `json:"total_count"`
}

func (p errorPage) footer(noun string) string {
	if p.TotalCount == 0 {
		return ""
	}
	return mutedStyle.Render(fmt.Sprintf("\nShowing page %d of %d • %d %s total", p.Page, p.PageCount, p.TotalCount, noun))
}

// errorCell fits reported text into one table cell. Control characters are
// replaced because error text can come from anyone who can trigger an error,
// and terminals act on escape sequences.
func errorCell(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if runes := []rune(s); len(runes) > 40 {
		return string(runes[:39]) + "…"
	}
	return s
}

// errorTime drops fractional seconds from an API timestamp.
func errorTime(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format(time.RFC3339)
	}
	return s
}

// sourcemapForm builds the multipart body for a source map upload.
func sourcemapForm(paths, names []string, release, debugID string) (contentType string, body []byte, err error) {
	if len(paths) > 50 {
		return "", nil, fmt.Errorf("at most 50 source maps can be uploaded per command (got %d)", len(paths))
	}
	if len(names) > 0 && len(names) != len(paths) {
		return "", nil, fmt.Errorf("pass one --name per file (%d names for %d files), or omit --name", len(names), len(paths))
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", nil, err
		}
		part, err := form.CreateFormFile("file", filepath.Base(path))
		if err != nil {
			return "", nil, err
		}
		if _, err := part.Write(data); err != nil {
			return "", nil, err
		}
	}
	for _, name := range names {
		if err := form.WriteField("name", name); err != nil {
			return "", nil, err
		}
	}
	if release != "" {
		if err := form.WriteField("release", release); err != nil {
			return "", nil, err
		}
	}
	if debugID != "" {
		if err := form.WriteField("debug_id", debugID); err != nil {
			return "", nil, err
		}
	}
	if err := form.Close(); err != nil {
		return "", nil, err
	}
	return form.FormDataContentType(), buf.Bytes(), nil
}
