#!/usr/bin/env bats

setup() {
  SCRIPT_DIR="$(dirname $BATS_TEST_FILENAME)"
  cd $SCRIPT_DIR
  rm -f $CLI_LOGFILE
}

#################
# MONITOR COMMAND TESTS
#################

@test "monitor command shows help" {
  ../monicli monitor --help | grep -qi "manage.*monitors"
}

@test "monitor command lists subcommands" {
  ../monicli monitor --help | grep -q "list"
  ../monicli monitor --help | grep -q "get"
  ../monicli monitor --help | grep -q "create"
  ../monicli monitor --help | grep -q "update"
  ../monicli monitor --help | grep -q "delete"
  ../monicli monitor --help | grep -q "pause"
  ../monicli monitor --help | grep -q "unpause"
  ../monicli monitor --help | grep -q "export"
}

@test "monitor list shows help" {
  ../monicli monitor list --help | grep -q "List all monitors"
}

@test "monitor list has pagination flag" {
  ../monicli monitor list --help | grep -q "\-\-page"
}

@test "monitor list has env flag" {
  ../monicli monitor list --help | grep -q "\-\-env"
}

@test "monitor get requires key" {
  run ../monicli monitor get 2>&1
  [ "$status" -eq 1 ]
}

@test "monitor get has --with-events flag" {
  ../monicli monitor get --help | grep -q "\-\-with-events"
}

@test "monitor create has --data flag" {
  ../monicli monitor create --help | grep -q "\-\-data"
}

@test "monitor create has --file flag" {
  ../monicli monitor create --help | grep -q "\-\-file"
}

@test "monitor update requires key" {
  run ../monicli monitor update 2>&1
  [ "$status" -eq 1 ]
}

@test "monitor delete requires key" {
  run ../monicli monitor delete 2>&1
  [ "$status" -eq 1 ]
}

@test "monitor pause requires key" {
  run ../monicli monitor pause 2>&1
  [ "$status" -eq 1 ]
}

@test "monitor pause has --hours flag" {
  ../monicli monitor pause --help | grep -q "\-\-hours"
}

@test "monitor unpause requires key" {
  run ../monicli monitor unpause 2>&1
  [ "$status" -eq 1 ]
}

@test "monitor export shows help" {
  ../monicli monitor export --help | grep -qi "export all monitors"
}

@test "monitor export has --type flag" {
  ../monicli monitor export --help | grep -q "\-\-type"
}

@test "monitor export has --group flag" {
  ../monicli monitor export --help | grep -q "\-\-group"
}

#################
# STATUSPAGE COMMAND TESTS
#################

@test "statuspage command shows help" {
  ../monicli statuspage --help | grep -qi "manage.*status"
}

@test "statuspage command lists subcommands" {
  ../monicli statuspage --help | grep -q "list"
  ../monicli statuspage --help | grep -q "get"
  ../monicli statuspage --help | grep -q "create"
  ../monicli statuspage --help | grep -q "update"
  ../monicli statuspage --help | grep -q "delete"
}

@test "statuspage list shows help" {
  ../monicli statuspage list --help | grep -qi "list"
}

@test "statuspage get requires key" {
  run ../monicli statuspage get 2>&1
  [ "$status" -eq 1 ]
}

@test "statuspage update requires key" {
  run ../monicli statuspage update 2>&1
  [ "$status" -eq 1 ]
}

@test "statuspage delete requires key" {
  run ../monicli statuspage delete 2>&1
  [ "$status" -eq 1 ]
}

#################
# ISSUE COMMAND TESTS
#################

@test "issue command shows help" {
  ../monicli issue --help | grep -qi "manage.*issues"
}

@test "issue command lists subcommands" {
  ../monicli issue --help | grep -q "list"
  ../monicli issue --help | grep -q "get"
  ../monicli issue --help | grep -q "create"
  ../monicli issue --help | grep -q "update"
  ../monicli issue --help | grep -q "resolve"
  ../monicli issue --help | grep -q "delete"
}

@test "issue list has --state flag" {
  ../monicli issue list --help | grep -q "\-\-state"
}

@test "issue list has --severity flag" {
  ../monicli issue list --help | grep -q "\-\-severity"
}

@test "issue list has --monitor flag" {
  ../monicli issue list --help | grep -q "\-\-monitor"
}

@test "issue get requires key" {
  run ../monicli issue get 2>&1
  [ "$status" -eq 1 ]
}

@test "issue resolve requires key" {
  run ../monicli issue resolve 2>&1
  [ "$status" -eq 1 ]
}

@test "issue delete requires key" {
  run ../monicli issue delete 2>&1
  [ "$status" -eq 1 ]
}

#################
# NOTIFICATION COMMAND TESTS
#################

@test "notification command shows help" {
  ../monicli notification --help | grep -qi "notification"
}

@test "notification command lists subcommands" {
  ../monicli notification --help | grep -q "list"
  ../monicli notification --help | grep -q "get"
  ../monicli notification --help | grep -q "create"
  ../monicli notification --help | grep -q "update"
  ../monicli notification --help | grep -q "delete"
}

@test "notification has alias 'notifications'" {
  ../monicli notifications --help | grep -qi "notification"
}

@test "notification get requires key" {
  run ../monicli notification get 2>&1
  [ "$status" -eq 1 ]
}

@test "notification update requires key" {
  run ../monicli notification update 2>&1
  [ "$status" -eq 1 ]
}

@test "notification delete requires key" {
  run ../monicli notification delete 2>&1
  [ "$status" -eq 1 ]
}

#################
# ENVIRONMENT COMMAND TESTS
#################

@test "environment command shows help" {
  ../monicli environment --help | grep -qi "environment"
}

@test "environment command lists subcommands" {
  ../monicli environment --help | grep -q "list"
  ../monicli environment --help | grep -q "get"
  ../monicli environment --help | grep -q "create"
  ../monicli environment --help | grep -q "update"
  ../monicli environment --help | grep -q "delete"
}

@test "environment has alias 'env'" {
  ../monicli env --help | grep -qi "environment"
}

@test "environment get requires key" {
  run ../monicli environment get 2>&1
  [ "$status" -eq 1 ]
}

@test "environment update requires key" {
  run ../monicli environment update 2>&1
  [ "$status" -eq 1 ]
}

@test "environment delete requires key" {
  run ../monicli environment delete 2>&1
  [ "$status" -eq 1 ]
}

#################
# GLOBAL FLAGS TESTS
#################

@test "monitor has --format flag" {
  ../monicli monitor --help | grep -q "\-\-format"
}

@test "monitor has --output flag" {
  ../monicli monitor --help | grep -q "\-o, \-\-output"
}

@test "statuspage has --format flag" {
  ../monicli statuspage --help | grep -q "\-\-format"
}

@test "issue has --format flag" {
  ../monicli issue --help | grep -q "\-\-format"
}

#################
# INTEGRATION TESTS (require live API - skipped in CI)
#################

@test "monitor list integration test" {
  skip "Integration test - run manually against live API"
}

@test "issue list integration test" {
  skip "Integration test - run manually against live API"
}

@test "statuspage list integration test" {
  skip "Integration test - run manually against live API"
}
