#!/usr/bin/env bats

setup() {
  SCRIPT_DIR="$(dirname $BATS_TEST_FILENAME)"
  cd $SCRIPT_DIR

  # load setup.bash
  CLI_LOGFILE=$BATS_TMPDIR/test-build.log
}

teardown() {
  rm -f $CLI_LOGFILE
}

#################
# PING TESTS
#################

@test "Ping without args" {
  ../monicli $MONICLI_ARGS ping d3x0c1 --run --log $CLI_LOGFILE -k $MONITORIO_API_KEY
  grep -q 'state=run' $CLI_LOGFILE
}

@test "Ping with custom hostname" {
  ../monicli $MONICLI_ARGS ping d3x0c1 --run --hostname customHostnameForTest --log $CLI_LOGFILE -k $MONITORIO_API_KEY
  grep -q 'state=run' $CLI_LOGFILE && grep -q "host=customHostnameForTest" $CLI_LOGFILE
}

@test "Ping with message" {
  MSG="messagewithoutspaces"
  ../monicli $MONICLI_ARGS ping d3x0c1 --run --msg "$MSG" --log $CLI_LOGFILE -k $MONITORIO_API_KEY
  grep -q 'state=run' $CLI_LOGFILE && grep -q "$MSG" $CLI_LOGFILE
}

@test "Ping with ping api key" {
  KEY="XXXXXXXXXX"
  ../monicli $MONICLI_ARGS ping d3x0c1 --run --ping-api-key $KEY --log $CLI_LOGFILE
  grep -q "Sending ping" $CLI_LOGFILE && grep -q "\\[REDACTED\\]" $CLI_LOGFILE && ! grep -q "${KEY}" $CLI_LOGFILE
}

@test "Ping integration test" {
  skip "Integration test requires monitor d3x0c1 to exist on Monitor.io servers"
}
