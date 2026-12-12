package main

import (
	"testing"

	"github.com/monitor-io/monicli/cmd"
)

func TestRootCommandName(t *testing.T) {
	if cmd.RootCmd.Use != "monicli" {
		t.Fatalf("RootCmd.Use = %q, want monicli", cmd.RootCmd.Use)
	}
	for _, want := range []string{"exec", "monitor", "monitors", "ping", "sync", "auth"} {
		found, _, err := cmd.RootCmd.Find([]string{want})
		if err != nil {
			t.Fatalf("Find(%q) error = %v", want, err)
		}
		if found == nil || found == cmd.RootCmd {
			t.Fatalf("Find(%q) did not resolve a subcommand", want)
		}
	}
}
