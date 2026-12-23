package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLegacyLedger(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/folder/file", "owned")
	f.sync(t, "", 0)
	owned := f.owned(t)
	current := filepath.Join(f.home, stateDir, "ledger.db")
	legacy := filepath.Join(f.home, stateDir, "state.db")
	check(t, os.Rename(current, legacy))
	old, err := os.Stat(legacy)
	check(t, err)
	for _, n := range preview(t, f.home, f.config, 0) {
		if n.Action != "KEEP" {
			t.Fatalf("lost ownership of %s", n.Path)
		}
	}
	put(t, f.home+"/base", "local edit")
	f.sync(t, "", 1, "--interactive") // EOF cancels before migration.
	if _, err = os.Stat(legacy); err != nil {
		t.Fatal(err)
	}
	put(t, f.home+"/base", "fixed")
	f.sync(t, "", 0)
	migrated, err := os.Stat(current)
	check(t, err)
	if !os.SameFile(old, migrated) || !reflect.DeepEqual(owned, f.owned(t)) {
		t.Fatal("expected original ledger and records")
	}
	if _, err = os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatal("legacy path still present")
	}
}

func TestAmbiguousLedger(t *testing.T) {
	for _, name := range []string{"state.db", "state.db-journal", "state.db-wal", "state.db-shm"} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.sync(t, "", 0)
			put(t, filepath.Join(f.home, stateDir, name), "unrelated")
			put(t, f.src+"/base", "update")
			before := snapshot(t, f.home)
			preview(t, f.home, f.config, 1)
			f.sync(t, "", 1, "--force")
			if !reflect.DeepEqual(before, snapshot(t, f.home)) {
				t.Fatal("changed home despite ambiguous ledger")
			}
		})
	}
}
