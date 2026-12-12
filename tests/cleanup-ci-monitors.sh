#!/usr/bin/env bash
#
# Delete the monitors that the CI test suite creates in the Monitor.io account.
#
# `monicli discover` names each monitor after the machine it runs on:
#   Linux:   "[<hostname>] <command>"
#   Windows: "<hostname>/<scheduled task name>"
# Hosted runner images reuse hostnames across runs, so the workflow renames
# the Linux runner per run before the tests. This script finds monitors whose
# name starts with the given hostname and deletes them by code: codes are
# unique per monitor, while keys can be duplicated if two runs upsert the same
# key concurrently, and the bulk delete rejects an ambiguous key.
#
# Usage: cleanup-ci-monitors.sh [hostname]
#   hostname       Defaults to the current machine hostname.
#   MONICLI_BIN       Path to the monicli binary (default: ../monicli).
#   MONITORIO_API_KEY Passed to the CLI with -k when set (also reads CRONITOR_API_KEY).
#
# Requires jq.
set -euo pipefail

MONICLI_BIN="${MONICLI_BIN:-${CRONITOR_BIN:-$(dirname "$0")/../monicli}}"
TARGET_HOST="${1:-$(hostname)}"
MAX_ROUNDS=20

api_key="${MONITORIO_API_KEY:-${CRONITOR_API_KEY:-}}"
api_key_args=()
if [ -n "$api_key" ]; then
  api_key_args=(-k "$api_key")
fi

# discover shortens hostnames longer than 21 chars to "first9...last9".
name_prefix="$TARGET_HOST"
if [ "${#TARGET_HOST}" -gt 21 ]; then
  name_prefix="${TARGET_HOST:0:9}...${TARGET_HOST: -9}"
fi

total_deleted=0
for _ in $(seq 1 $MAX_ROUNDS); do
  keys=$("$MONICLI_BIN" monitor list --search "$TARGET_HOST" --format json --page-size 100 ${api_key_args[@]+"${api_key_args[@]}"} \
    | jq -r --arg p "$name_prefix" \
        '.monitors[] | select(.name | (startswith("[" + $p + "] ") or startswith($p + "/"))) | (.code // .key)' \
    | tr -d '\r')

  if [ -z "$keys" ]; then
    break
  fi

  # shellcheck disable=SC2086
  if ! "$MONICLI_BIN" monitor delete ${api_key_args[@]+"${api_key_args[@]}"} $keys; then
    echo "::warning::Could not delete CI monitors for host $TARGET_HOST; leaving them in place"
    exit 0
  fi
  total_deleted=$((total_deleted + $(echo "$keys" | wc -l)))
done

echo "Deleted $total_deleted monitor(s) for host $TARGET_HOST"
