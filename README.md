<p>
  <a href="https://monitor.io">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://cdn.cronitor.io/static/img/monitorio-logo-dark.svg">
      <source media="(prefers-color-scheme: light)" srcset="https://cdn.cronitor.io/static/img/monitorio-logo-light.svg">
      <img alt="Monitor.io" src="https://cdn.cronitor.io/static/img/monitorio-logo-light.svg" width="222" height="28">
    </picture>
  </a>
</p>

# Monicli
[![Tests](https://github.com/monitor-io/monicli/actions/workflows/tests.yml/badge.svg)](https://github.com/monitor-io/monicli/actions/workflows/tests.yml)

> Successor to [`cronitorio/cronitor-cli`](https://github.com/cronitorio/cronitor-cli).

**Command line tools for Monitor.io**

[Monitor.io](https://monitor.io/) is production monitoring for developers and their agents — error tracking, cron and background job monitoring, uptime checks, heartbeats, web analytics, and status pages in one tool. Monicli is the official command-line client — use it on your workstation or deploy it to servers to:

* Wrap and monitor any command, script, or cron job with log capture (`monicli exec`, `monicli sync`)
* Send telemetry pings (`monicli ping`)
* Manage monitors, status pages, issues, error tracking, notifications, integrations, sites, groups, environments, teams, and API keys directly from your terminal

## Table of Contents

- [Installation](#installation)
- [Usage](#usage)
  - [Sign in or create an account](#sign-in-or-create-an-account)
  - [Monitor Any Command (`monicli exec`)](#monitor-any-command-monicli-exec)
  - [Cron Management](#cron-management)
  - [API Resources](#api-resources)    
  - [Common Flags](#common-flags)
- [Configuration and Secrets](#configuration-and-secrets)
  - [Config File Resolution](#config-file-resolution)
  - [Telemetry Host](#telemetry-host)

## Installation

Monicli is packaged as a single standalone binary for Linux, macOS, FreeBSD, and Windows.

Download the archive for your platform from [GitHub Releases](https://github.com/monitor-io/monicli/releases) and extract `monicli` into a directory on your `PATH` (for example `/usr/local/bin`).

For the latest installation details, see https://monitor.io/docs/cli

## Usage

```
monicli [command]
```

### Sign in or create an account

```bash
monicli auth login
monicli auth status
monicli monitors list
```

Login opens a browser using authorization code + PKCE. Sign in to your existing Monitor.io account, or create one in the same browser step with Google, GitHub, or email and password. After approval, `monicli` saves a named machine credential for this installation. `monicli signup` is an alias for `monicli auth login`.

For remote terminals or agents, run `monicli auth login --no-browser`. Keep the process running while you open the displayed authorization URL and complete sign-in. The browser redirects to `http://127.0.0.1:8319/callback` and may show a connection error when the CLI is on another host. Copy the full URL from the browser address bar and paste it into the waiting CLI prompt (input is hidden). No SSH tunnel is needed.

Local login listens only on `127.0.0.1:8319` and receives the callback automatically. The CLI waits 30 minutes by default (`--timeout 2h` to wait longer).

```bash
monicli auth login --admin
```

`--admin` also gives the credential account access for `monicli team` and `monicli apikey` using your current role. Do not use `--admin` on shared servers.

```bash
monicli auth logout
```

Logout revokes this installation's machine credential and removes it locally.

### Monitor Any Command (`monicli exec`)

Wrap any script, background job, CI step, or process with `monicli exec` to monitor execution and record logs in Monitor.io:

```bash
monicli exec <monitor-key> /path/to/backup.sh --full
```

- Sends a `run` ping when the command starts and `complete` or `fail` when it finishes, with duration and exit code.
- Captures combined `stdout` and `stderr` and uploads the run logs to Monitor.io while still streaming output locally and preserving the command's exit code.
- Everything after `<monitor-key>` is passed straight to the wrapped command. Pass `monicli exec` flags before `<monitor-key>` — for example, `--no-stdout` to skip sending command output and logs:

```bash
monicli exec --no-stdout <monitor-key> /path/to/backup.sh --full
```

### Cron Management

| Command | Description |
|---------|-------------|
| `monicli sync` | Sync cron jobs to Monitor.io |
| `monicli sync --format=short` | Convert `monicli exec` / `cronitor exec` lines to `MONITORIO=<key>` lines |
| `monicli sync --format=exec` | Write all lines as `monicli exec` and restore your `SHELL` |
| `monicli sync --with-monitored` | Also prompt about jobs that are already monitored |
| `monicli sync --dry-run` | Show what Linux/macOS crontab sync would change without sending or writing |
| `monicli exec <key> <cmd>` | Run a command with monitoring |
| `monicli ping <key> --run\|--complete\|--fail` | Send a telemetry ping |
| `monicli list` | List all cron jobs |
| `monicli status` | View monitor status |

#### How `monicli sync` changes a crontab

On Linux and macOS, `monicli sync` adds a lightweight shell wrapper to the crontab and prefixes monitored jobs with `MONITORIO=<key>`:

```
SHELL=/etc/monicli/shell
0 1 * * * MONITORIO=abc123 /usr/local/bin/backup.sh
```

- Both `MONITORIO=<key>` and legacy `CRONITOR=<key>` markers are supported.
- If the crontab already had a `SHELL=` line, sync preserves it as `MONITORIO_SHELL=` (and reads legacy `CRONITOR_SHELL=`).
- Sync installs the wrapper in `/etc/monicli/shell` as root, or `~/.monicli/shell` otherwise.
- If the `monicli` binary is missing, marked jobs still run without monitoring.
- To revert to explicit exec lines, run `monicli sync --format=exec`.
- Windows scheduled tasks always use `monicli exec`.

### API Resources

Manage Monitor.io resources directly from the command line. Both singular and plural resource names are supported (e.g. `monicli monitor list` and `monicli monitors list`).

#### Monitors

```bash
monicli monitor list                                    # List all monitors (alias: monitors)
monicli monitor list --type job --state failing         # Filter by type and state
monicli monitor list --tag critical --env production    # Filter by tag and environment
monicli monitor export -o monitors.yaml                 # Export full YAML config
monicli monitor export --type job                       # Export only jobs
monicli monitor search "backup"                         # Search monitors
monicli monitor get <key>                               # Get monitor details
monicli monitor get <key> --with-events                 # Include latest events
monicli monitor create -d '{"key":"my-job","type":"job"}'
monicli monitor create --file monitors.yaml             # Create from YAML
monicli monitor update <key> -d '{"name":"New Name"}'
monicli monitor delete <key>                            # Delete one
monicli monitor delete key1 key2 key3                   # Delete many
monicli monitor clone <key> --name "Copy"               # Clone a monitor
monicli monitor pause <key>                             # Pause indefinitely
monicli monitor pause <key> --hours 24                  # Pause for 24 hours
monicli monitor unpause <key>
```

#### Status Pages

```bash
monicli statuspage list
monicli statuspage list --with-status                   # Include current status
monicli statuspage get <key> --with-components          # Include components
monicli statuspage create -d '{"name":"My Status Page","hosted_subdomain":"my-status"}'
monicli statuspage update <key> -d '{"name":"Updated","hosted_subdomain":"my-status"}'
monicli statuspage delete <key>

# Components (nested under statuspage)
monicli statuspage component list --statuspage my-page
monicli statuspage component create -d '{"statuspage":"my-page","monitor":"api-health"}'
monicli statuspage component update <key> -d '{"name":"New Name"}'
monicli statuspage component delete <key>
```

#### Issues

```bash
monicli issue list                                      # List all issues
monicli issue list --state unresolved --severity outage # Filter
monicli issue list --monitor my-job --time 24h          # By monitor, time range
monicli issue list --search "database"                  # Search issues
monicli issue get <key>
monicli issue create -d '{"name":"DB issues","severity":"outage"}'
monicli issue update <key> -d '{"name":"DB issues","state":"investigating"}'
monicli issue resolve <key>                             # Resolve and reset failing monitors
monicli issue resolve <key> --no-reset                  # Resolve without resetting monitors
monicli issue delete <key>
monicli issue bulk --action delete --issues KEY1,KEY2   # Bulk actions
monicli issue bulk --action change_state --issues KEY1,KEY2 --state resolved --no-reset
```

#### Notifications

```bash
monicli notification list
monicli notification get <key>
monicli notification create -d '{"name":"DevOps","notifications":{"emails":["team@co.com"]}}'
monicli notification update <key> -d '{"name":"Updated"}'
monicli notification delete <key>
```

#### Integrations

```bash
monicli connect                                      # List available services
monicli connect slack                                # OAuth: print URL, open browser, wait
monicli connect slack --no-browser                   # Print authorize URL only
monicli connect pagerduty --timeout 10m --add-to default
monicli connect opsgenie --name "On-call" --field key=SECRET
monicli connect telegram                             # Print bot instructions; wait for a new label
monicli connect telegram --name "On-call bot"        # Wait for a new label that matches

monicli integration list
monicli integration list --service slack
monicli integration get Workspace
monicli integration get Alerts --service slack
monicli integration services
monicli integration create --service discord --name "Alerts" --field key=https://example.com/webhook
monicli integration create -d '{"service":"webhook","name":"Hook","fields":{"key":"https://example.com"}}'
monicli integration delete Alerts
monicli integration delete Alerts --force
```

#### Groups

```bash
monicli group list
monicli group list --with-status                       # Include group status
monicli group get <key>
monicli group create -d '{"name":"Production Jobs"}'
monicli group update <key> -d '{"monitors":["job1","job2"]}'
monicli group delete <key>
monicli group pause <key> 24                           # Pause all monitors for 24 hours
monicli group resume <key>                             # Resume all monitors
```

#### Sites

```bash
monicli site list
monicli site get my-site --with-snippet
monicli site query --site my-site --type aggregation --metric session_count
monicli site query --site my-site --type breakdown --metric session_count,value_sum,value_avg --group-by event_name --order-by -value_sum
monicli site query --site my-site --type aggregation --metric value_sum,value_p90 --filter "event_name:eq:checkout_completed,value:gte:100"
monicli site query --site my-site --type funnel --step 'pageview:/app/' --step 'event:dashboard_opted_in'
monicli site explain my-site --metric session_count --time 24h
monicli site explain my-site --metric session_count --time 24h --format table
monicli site exclude list my-site
monicli site exclude add my-site --dimension browser --value meta-webindexer --dry-run
monicli site exclude add my-site --dimension path --operator startsWith --value /admin --reason "Internal"
monicli site exclude pause my-site rule_abc123
monicli site exclude enable my-site rule_abc123
monicli site exclude remove my-site rule_abc123
```

#### Error Tracking

`monicli error` covers errors that your SDKs send to an Error App. JavaScript errors collected by a RUM site are separate: use `monicli site error`.

```bash
monicli error list --status open --env production             # Error groups
monicli error list --app <app-key> --level error,fatal --order-by -event_count
monicli error get <error-key>                                 # Group and its latest event
monicli error update <error-key> --status resolved            # In every environment
monicli error update <error-key> --status ignored --env staging
monicli error update <error-key> --status open                # Reopen
monicli error event list <error-key> --limit 20
monicli error event get <error-key> <event-id>

# Error Apps
monicli error app list                                        # Table masks each ingest key
monicli error app list --format json                          # Prints full ingest keys
monicli error app get <app-key>
monicli error app create --name "Billing API"
monicli error app create -d '{"name":"Web App","allow_pings":false}' -o web-app.json
monicli error app update <app-key> -d '{"filter_browser_extensions":false}'
monicli error app rotate-key <app-key>                        # Old key stops working; asks first, --yes skips
monicli error app delete <app-key>                            # Also deletes its errors and events; asks first

# Source maps
monicli error sourcemap list <app-key> --release 1.4.2
monicli error sourcemap upload <app-key> dist/app.js.map --release 1.4.2
monicli error sourcemap delete <app-key> <sourcemap-id>
```

#### Environments

```bash
monicli environment list
monicli environment get <key>
monicli environment create -d '{"key":"staging","name":"Staging"}'
monicli environment update <key> -d '{"name":"Updated"}'
monicli environment delete <key>
```

#### Team

```bash
monicli team list
monicli team list --format json
monicli team invite jane@example.com --name "Jane Doe"        # Role defaults to user
monicli team invite ops@example.com --name "Ops" --role readonly
monicli team role jane@example.com admin                      # admin, user, or readonly
monicli team remove jane@example.com                          # Asks first; --yes skips
```

#### API Keys

```bash
monicli apikey list                                           # Table masks each key
monicli apikey list --search deploy --page 2
monicli apikey list --format json                             # Prints full keys
monicli apikey get <key>
monicli apikey create --name "Deploy bot" --scope monitor:read --scope monitor:write
monicli apikey create --name "Telemetry" --kind telemetry
monicli apikey update <key> --name "Renamed"
monicli apikey update <key> --scope monitor:read              # Replaces the scopes
monicli apikey delete <key>                                   # Asks first; --yes skips
```

**Aliases:** `monitors` → `monitor`, `statuspages` → `statuspage`, `issues` → `issue`, `errors` → `error`, `groups` → `group`, `sites` → `site`, `env` / `envs` / `environments` → `environment`, `notifications` → `notification`, `integrations` → `integration`, `teams` → `team`, `apikeys` / `keys` → `apikey`, `maint` → `maintenance`, `metrics` → `metric`

### Common Flags

| Flag | Description |
|------|-------------|
| `--format json\|table` | Output format (default: `table` for list and funnel queries, `json` for get, other `site query` kinds, and `site explain`). `monitor` also accepts `yaml` |
| `-o, --output <file>` | Write output to a file |
| `--page <n>` | Page number for paginated results |
| `-d, --data <json>` | JSON data for create/update |
| `-f, --file <path>` | Read JSON from a file (`monitor create`/`update` and `integration create`; `monitor create` also reads YAML) |
| `-k, --api-key <key>` | Monitor.io API key (appears in shell history and process lists; prefer `MONITORIO_API_KEY`) |

## Configuration and Secrets

Browser login (`monicli auth login`) is the default for interactive use. Explicit API keys via environment variables remain supported for CI, containers, and secret-managed deployments:

```bash
export MONITORIO_API_KEY=...
export MONITORIO_PING_API_KEY=...
monicli configure
```

All `MONITORIO_*` environment variables also accept their legacy `CRONITOR_*` equivalents as a fallback (`MONITORIO_*` always takes precedence when both are set):

- `MONITORIO_INGEST_KEY` (fallback: `CRONITOR_INGEST_KEY`): the ingest key the Monitor.io SDKs use. `monicli exec` and `monicli ping` send pings with it, and `exec` uploads job output with it when no API key is set. It is not used for management API commands such as `sync` or `monitor create`; those need `MONITORIO_API_KEY`.
- `MONITORIO_API_KEY` (fallback: `CRONITOR_API_KEY`): full API key for management commands (`sync`, `monitor create`, etc.). When set, `exec` uploads job output with it.
- `MONITORIO_PING_API_KEY` (fallback: `CRONITOR_PING_API_KEY`): legacy alias for `MONITORIO_INGEST_KEY` (takes precedence if both are set).
- `MONITORIO_PING_API_HOST` / `MONITORIO_INGEST_URL` (fallback: `CRONITOR_PING_API_HOST` / `CRONITOR_INGEST_URL`)
- `MONITORIO_CONFIG` (fallback: `CRONITOR_CONFIG`)
- `MONITORIO_ENV` (fallback: `CRONITOR_ENV`)
- `MONITORIO_HOSTNAME` (fallback: `CRONITOR_HOSTNAME`)
- `MONITORIO_LOG` (fallback: `CRONITOR_LOG`)
- `MONITORIO_USERS` (fallback: `CRONITOR_USERS`)
- `MONITORIO_API_VERSION` (fallback: `CRONITOR_API_VERSION`)
- `MONITORIO_EXCLUDE_TEXT` (fallback: `CRONITOR_EXCLUDE_TEXT`)

### Config File Resolution

By default, `monicli configure` and `monicli auth login` save configuration per user with owner-only permissions (`0600` on Unix; owner-restricted ACL on Windows):

- **Linux / macOS:** `~/.config/monicli/config.json` (respects `$XDG_CONFIG_HOME`)
- **Windows:** `%APPDATA%\monicli\config.json`

When reading configuration without `--config` or `MONITORIO_CONFIG`, `monicli` searches in order:
1. `~/.config/monicli/config.json` (or `%APPDATA%\monicli\config.json`)
2. `~/.monicli.json`
3. `/etc/monicli/config.json` (or `%SystemDrive%\ProgramData\Monicli\config.json`)
4. Legacy Cronitor configs (read-only fallback): `~/.cronitor.json`, `~/.config/cronitor/cronitor.json`, `/etc/cronitor/cronitor.json`

### Telemetry Host

Pings go to `https://ingest.monitor.io` by default (with automatic retry fallback to `https://cronitor.link` and `https://monitor.io`). For EU workloads, set:

```bash
export MONITORIO_PING_API_HOST=eu.ingest.monitor.io
```

Retries on EU hosts stay within the EU region (`eu.ingest.monitor.io` ↔ `eu.cronitor.link`). Custom proxy hosts are used on every attempt without fallback.
