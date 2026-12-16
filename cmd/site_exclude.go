package cmd

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/monitor-io/monicli/lib"
	"github.com/spf13/cobra"
)

var (
	siteExcludeDimension string
	siteExcludeOperator  string
	siteExcludeValue     string
	siteExcludeReason    string
	siteExcludeNoHistory bool
	siteExcludeDisabled  bool
	siteExcludeDryRun    bool
	siteExcludeStart     string
	siteExcludeEnd       string
)

var siteExcludeCmd = &cobra.Command{
	Use:   "exclude",
	Short: "Manage site exclude rules",
	Long: `Manage exclude rules for a RUM site.

Exclude rules drop matching traffic at intake and hide matching historical
events from queries and alerts. Disabling or removing a rule restores hidden
history immediately. IP rules apply to intake only.

Examples:
  monicli site exclude list my-site
  monicli site exclude add my-site --dimension browser --value meta-webindexer --dry-run
  monicli site exclude add my-site --dimension path --operator startsWith --value /admin --reason "Internal traffic"
  monicli site exclude pause my-site rule_abc123
  monicli site exclude enable my-site rule_abc123
  monicli site exclude remove my-site rule_abc123`,
	Run: func(cmd *cobra.Command, args []string) {
		cmd.Help()
	},
}

type siteExcludeRule struct {
	Key            string `json:"key"`
	Site           string `json:"site"`
	Dimension      string `json:"dimension"`
	Operator       string `json:"operator"`
	Value          string `json:"value"`
	ApplyToHistory bool   `json:"apply_to_history"`
	Enabled        bool   `json:"enabled"`
	Reason         string `json:"reason"`
	CreatedBy      string `json:"created_by"`
	Created        string `json:"created"`
	Updated        string `json:"updated"`
}

type siteExcludeDryRunResponse struct {
	DryRun  bool            `json:"dry_run"`
	Rule    siteExcludeRule `json:"rule"`
	Matches struct {
		Start    string `json:"start"`
		End      string `json:"end"`
		Sessions *int64 `json:"sessions"`
		Events   *int64 `json:"events"`
	} `json:"matches"`
}

var siteExcludeListCmd = &cobra.Command{
	Use:   "list <site>",
	Short: "List exclude rules for a site",
	Long: `List all exclude rules configured for a RUM site.

Examples:
  monicli site exclude list my-site
  monicli site exclude list my-site --format json`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		siteKey := args[0]
		client := lib.NewAPIClient(dev, log)

		resp, err := client.GET(siteExcludeRulesPath(siteKey), nil)
		if err != nil {
			Error(fmt.Sprintf("Failed to list exclude rules: %s", err))
			os.Exit(1)
		}

		if resp.IsNotFound() {
			Error(fmt.Sprintf("Site '%s' not found", siteKey))
			os.Exit(1)
		}

		if !resp.IsSuccess() {
			Error(fmt.Sprintf("API Error (%d): %s", resp.StatusCode, resp.ParseError()))
			os.Exit(1)
		}

		if siteFormat == "json" {
			siteOutputToTarget(FormatJSON(resp.Body))
			return
		}

		var result struct {
			Data []siteExcludeRule `json:"data"`
		}
		if err := json.Unmarshal(resp.Body, &result); err != nil {
			Error(fmt.Sprintf("Failed to parse response: %s", err))
			os.Exit(1)
		}

		if len(result.Data) == 0 {
			siteOutputToTarget(mutedStyle.Render("No exclude rules found"))
			return
		}

		table := &UITable{
			Headers: []string{"KEY", "DIMENSION", "OPERATOR", "VALUE", "HISTORY", "ENABLED", "REASON", "CREATED BY"},
		}
		for _, r := range result.Data {
			reason := r.Reason
			if reason == "" {
				reason = "-"
			}
			createdBy := r.CreatedBy
			if createdBy == "" {
				createdBy = "-"
			}
			table.Rows = append(table.Rows, []string{
				r.Key,
				r.Dimension,
				r.Operator,
				r.Value,
				strconv.FormatBool(r.ApplyToHistory),
				strconv.FormatBool(r.Enabled),
				reason,
				createdBy,
			})
		}

		siteOutputToTarget(table.Render())
	},
}

var siteExcludeAddCmd = &cobra.Command{
	Use:   "add <site>",
	Short: "Add an exclude rule to a site",
	Long: `Add an exclude rule to a RUM site, or preview matches with --dry-run.

Dimensions: browser, traffic_type, network_group, country_code, path, ip.
Operators:  eq (default), startsWith (path only).

Examples:
  monicli site exclude add my-site --dimension browser --value meta-webindexer --dry-run
  monicli site exclude add my-site --dimension network_group --value f4a9c2e81b307d65 --dry-run --start 2026-08-01T00:00:00Z --end 2026-09-01T23:59:59Z
  monicli site exclude add my-site --dimension browser --value meta-webindexer --reason "Crawler spike"
  monicli site exclude add my-site --dimension path --operator startsWith --value /admin --no-history
  monicli site exclude add my-site --dimension ip --value 203.0.113.0/24 --disabled`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		siteKey := args[0]

		payload, err := buildSiteExcludeAddPayload(siteExcludeAddInput{
			Dimension: siteExcludeDimension,
			Operator:  siteExcludeOperator,
			Value:     siteExcludeValue,
			Reason:    siteExcludeReason,
			ReasonSet: cmd.Flags().Changed("reason"),
			NoHistory: siteExcludeNoHistory,
			Disabled:  siteExcludeDisabled,
			DryRun:    siteExcludeDryRun,
			Start:     siteExcludeStart,
			End:       siteExcludeEnd,
		})
		if err != nil {
			Error(err.Error())
			os.Exit(1)
		}

		body, err := json.Marshal(payload)
		if err != nil {
			Error(fmt.Sprintf("Failed to encode exclude rule: %s", err))
			os.Exit(1)
		}

		client := lib.NewAPIClient(dev, log)
		resp, err := client.POST(siteExcludeRulesPath(siteKey), body, nil)
		if err != nil {
			Error(fmt.Sprintf("Failed to add exclude rule: %s", err))
			os.Exit(1)
		}

		if resp.IsNotFound() {
			Error(fmt.Sprintf("Site '%s' not found", siteKey))
			os.Exit(1)
		}

		if !resp.IsSuccess() {
			Error(fmt.Sprintf("API Error (%d): %s", resp.StatusCode, resp.ParseError()))
			os.Exit(1)
		}

		if siteFormat == "json" {
			siteOutputToTarget(FormatJSON(resp.Body))
			return
		}

		if siteExcludeDryRun {
			renderExcludeDryRun(resp.Body)
			return
		}

		renderExcludeCreated(resp.Body)
	},
}

var siteExcludePauseCmd = &cobra.Command{
	Use:   "pause <site> <rule-key>",
	Short: "Pause an exclude rule on a site",
	Long: `Pause an exclude rule without deleting it, restoring any hidden historical data until re-enabled.

Examples:
  monicli site exclude pause my-site rule_abc123`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		runSiteExcludeToggle(args[0], args[1], false)
	},
}

var siteExcludeEnableCmd = &cobra.Command{
	Use:   "enable <site> <rule-key>",
	Short: "Enable a paused exclude rule on a site",
	Long: `Re-enable a paused exclude rule on a RUM site.

Examples:
  monicli site exclude enable my-site rule_abc123`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		runSiteExcludeToggle(args[0], args[1], true)
	},
}

func runSiteExcludeToggle(siteKey, ruleKey string, enabled bool) {
	action := "enable"
	pastTense := "enabled"
	if !enabled {
		action = "pause"
		pastTense = "paused"
	}

	body, err := json.Marshal(map[string]bool{"enabled": enabled})
	if err != nil {
		Error(fmt.Sprintf("Failed to encode exclude rule update: %s", err))
		os.Exit(1)
	}

	client := lib.NewAPIClient(dev, log)
	resp, err := client.PATCH(siteExcludeRulePath(siteKey, ruleKey), body, nil)
	if err != nil {
		Error(fmt.Sprintf("Failed to %s exclude rule: %s", action, err))
		os.Exit(1)
	}

	if resp.IsNotFound() {
		Error(fmt.Sprintf("Exclude rule '%s' not found on site '%s'", ruleKey, siteKey))
		os.Exit(1)
	}

	if !resp.IsSuccess() {
		Error(fmt.Sprintf("API Error (%d): %s", resp.StatusCode, resp.ParseError()))
		os.Exit(1)
	}

	if siteFormat == "json" {
		siteOutputToTarget(FormatJSON(resp.Body))
		return
	}

	Success(fmt.Sprintf("Exclude rule '%s' %s on site '%s'", ruleKey, pastTense, siteKey))
}

var siteExcludeRemoveCmd = &cobra.Command{
	Use:   "remove <site> <rule-key>",
	Short: "Remove an exclude rule from a site",
	Long: `Remove an exclude rule from a RUM site.

Examples:
  monicli site exclude remove my-site rule_abc123`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		siteKey := args[0]
		ruleKey := args[1]
		client := lib.NewAPIClient(dev, log)

		resp, err := client.DELETE(siteExcludeRulePath(siteKey, ruleKey), nil, nil)
		if err != nil {
			Error(fmt.Sprintf("Failed to remove exclude rule: %s", err))
			os.Exit(1)
		}

		if resp.IsNotFound() {
			Error(fmt.Sprintf("Exclude rule '%s' not found on site '%s'", ruleKey, siteKey))
			os.Exit(1)
		}

		if resp.IsSuccess() {
			Success(fmt.Sprintf("Exclude rule '%s' removed from site '%s'", ruleKey, siteKey))
		} else {
			Error(fmt.Sprintf("API Error (%d): %s", resp.StatusCode, resp.ParseError()))
			os.Exit(1)
		}
	},
}

func init() {
	siteExcludeCmd.AddCommand(siteExcludeListCmd)
	siteExcludeCmd.AddCommand(siteExcludeAddCmd)
	siteExcludeCmd.AddCommand(siteExcludePauseCmd)
	siteExcludeCmd.AddCommand(siteExcludeEnableCmd)
	siteExcludeCmd.AddCommand(siteExcludeRemoveCmd)

	siteExcludeAddCmd.Flags().StringVar(&siteExcludeDimension, "dimension", "", "Dimension: browser, traffic_type, network_group, country_code, path, ip (required)")
	siteExcludeAddCmd.Flags().StringVar(&siteExcludeValue, "value", "", "Value to match (required)")
	siteExcludeAddCmd.Flags().StringVar(&siteExcludeOperator, "operator", "", "Operator: eq, startsWith (startsWith only for path)")
	siteExcludeAddCmd.Flags().StringVar(&siteExcludeReason, "reason", "", "Reason for adding the rule")
	siteExcludeAddCmd.Flags().BoolVar(&siteExcludeNoHistory, "no-history", false, "Apply to future intake traffic only (apply_to_history=false)")
	siteExcludeAddCmd.Flags().BoolVar(&siteExcludeDisabled, "disabled", false, "Create rule disabled (enabled=false)")
	siteExcludeAddCmd.Flags().BoolVar(&siteExcludeDryRun, "dry-run", false, "Preview matching sessions and events without saving")
	siteExcludeAddCmd.Flags().StringVar(&siteExcludeStart, "start", "", "Dry-run preview window start (ISO 8601, with --dry-run and --end)")
	siteExcludeAddCmd.Flags().StringVar(&siteExcludeEnd, "end", "", "Dry-run preview window end (ISO 8601, with --dry-run and --start)")
}

func siteExcludeRulesPath(siteKey string) string {
	return "/sites/" + url.PathEscape(siteKey) + "/exclude_rules"
}

func siteExcludeRulePath(siteKey, ruleKey string) string {
	return siteExcludeRulesPath(siteKey) + "/" + url.PathEscape(ruleKey)
}

type siteExcludeAddInput struct {
	Dimension string
	Operator  string
	Value     string
	Reason    string
	ReasonSet bool
	NoHistory bool
	Disabled  bool
	DryRun    bool
	Start     string
	End       string
}

func buildSiteExcludeAddPayload(in siteExcludeAddInput) (map[string]interface{}, error) {
	dimension := strings.TrimSpace(in.Dimension)
	if dimension == "" {
		return nil, fmt.Errorf("--dimension is required")
	}
	value := strings.TrimSpace(in.Value)
	if value == "" {
		return nil, fmt.Errorf("--value is required")
	}
	start := strings.TrimSpace(in.Start)
	end := strings.TrimSpace(in.End)
	if (start != "" || end != "") && !in.DryRun {
		return nil, fmt.Errorf("--start and --end are only supported with --dry-run")
	}
	if (start != "") != (end != "") {
		return nil, fmt.Errorf("--start and --end must be provided together")
	}

	payload := map[string]interface{}{
		"dimension": dimension,
		"value":     value,
	}
	if op := strings.TrimSpace(in.Operator); op != "" {
		payload["operator"] = op
	}
	if in.ReasonSet || in.Reason != "" {
		payload["reason"] = in.Reason
	}
	if in.NoHistory {
		payload["apply_to_history"] = false
	}
	if in.Disabled {
		payload["enabled"] = false
	}
	if in.DryRun {
		payload["dry_run"] = true
		if start != "" {
			payload["start"] = start
			payload["end"] = end
		}
	}

	return payload, nil
}

func renderExcludeDryRun(body []byte) {
	var res siteExcludeDryRunResponse
	if err := json.Unmarshal(body, &res); err != nil {
		siteOutputToTarget(FormatJSON(body))
		return
	}

	sessions := "n/a"
	if res.Matches.Sessions != nil {
		sessions = strconv.FormatInt(*res.Matches.Sessions, 10)
	}
	events := "n/a"
	if res.Matches.Events != nil {
		events = strconv.FormatInt(*res.Matches.Events, 10)
	}

	var sb strings.Builder
	sb.WriteString(warningStyle.Render("Dry run: preview only, nothing was saved"))
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf(
		"Rule:    %s %s %s (apply_to_history: %t, enabled: %t)\n",
		res.Rule.Dimension, res.Rule.Operator, res.Rule.Value,
		res.Rule.ApplyToHistory, res.Rule.Enabled,
	))
	if res.Rule.Reason != "" {
		sb.WriteString(fmt.Sprintf("Reason:  %s\n", res.Rule.Reason))
	}
	if res.Matches.Start != "" || res.Matches.End != "" {
		sb.WriteString(fmt.Sprintf("Window:  %s .. %s\n", res.Matches.Start, res.Matches.End))
	}
	sb.WriteString(fmt.Sprintf("Matches: %s sessions, %s events", sessions, events))

	siteOutputToTarget(sb.String())
}

func renderExcludeCreated(body []byte) {
	var rule siteExcludeRule
	if err := json.Unmarshal(body, &rule); err != nil {
		Success("Exclude rule created")
		return
	}

	var sb strings.Builder
	sb.WriteString(successStyle.Render(fmt.Sprintf("%s Created exclude rule %s", iconCheck, rule.Key)))
	sb.WriteString("\n")
	sb.WriteString(fmt.Sprintf(
		"Rule:    %s %s %s (apply_to_history: %t, enabled: %t)",
		rule.Dimension, rule.Operator, rule.Value,
		rule.ApplyToHistory, rule.Enabled,
	))
	if rule.Reason != "" {
		sb.WriteString(fmt.Sprintf("\nReason:  %s", rule.Reason))
	}

	siteOutputToTarget(sb.String())
}
