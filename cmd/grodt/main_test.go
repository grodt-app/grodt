package main

import "testing"

// The usage line is what people rely on: every command, with its arguments, in the order it has always listed them.
func TestTheUsageLineNamesEveryCommandInOrder(t *testing.T) {
	want := "usage: grodt serve | grodt demo | grodt migrate | grodt routes | grodt health | grodt install | grodt setup-code | " +
		"grodt create-user <username> | grodt reset-password <username> | " +
		"grodt create-instrument <kind> <symbol> <exchange> <currency> <name> | " +
		"grodt restore [--replace] [--yes] [--unencrypted] <file> | grodt rollback <version> <since> | grodt updater"
	if got := usageLine(); got != want {
		t.Errorf("usage line =\n%s\nwant\n%s", got, want)
	}
}
