package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestUninstall(t *testing.T) {
	f := setup(t)
	before := snapshot(t, f.home)
	if got := f.invoke(t, "", 0, "uninstall", "--json"); strings.TrimSpace(got) != "[]" || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("uninstall without a ledger should be a no-op", got)
	}
	put(t, f.src+"/nested/item", "installed")
	put(t, f.src+"/other/item", "installed")
	f.sync(t, "", 0)
	put(t, f.home+"/other/local", "mine")
	check(t, os.Remove(f.config))
	check(t, os.RemoveAll(f.src))

	before = snapshot(t, f.home)
	var plan []*node
	check(t, json.Unmarshal([]byte(f.invoke(t, "", 0, "uninstall", "-n", "--json")), &plan))
	if len(plan) != 5 || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("unexpected preview or dry-run writes", plan)
	}
	if got := f.invoke(t, "", 0, "uninstall", "-q"); got != "" {
		t.Fatal(got)
	}
	for _, name := range []string{"base", "nested", "other/item"} {
		if _, err := os.Lstat(f.home + "/" + name); !os.IsNotExist(err) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if contents(t, f.home+"/other/local") != "mine" || len(f.owned(t)) != 0 {
		t.Fatal("unmanaged file lost or ledger still owns paths")
	}
	if got := f.invoke(t, "", 0, "uninstall"); got != "" {
		t.Fatal(got)
	}
}

func TestUninstallConflicts(t *testing.T) {
	for _, tc := range []struct {
		mode, answer string
		status       int
	}{
		{"--interactive", "n\n", 2},
		{"--interactive", "y\n", 0},
		{"--lazy", "", 2},
		{"--force", "", 0},
	} {
		t.Run(tc.mode+strings.TrimSpace(tc.answer), func(t *testing.T) {
			f := setup(t)
			f.sync(t, "", 0)
			put(t, f.home+"/base", "edited")
			before := snapshot(t, f.home)
			f.invoke(t, "", 2, "uninstall", "--dry-run")
			f.invoke(t, "", 2, "uninstall")
			if !reflect.DeepEqual(before, snapshot(t, f.home)) {
				t.Fatal("preview or canceled prompt changed home")
			}
			f.invoke(t, tc.answer, tc.status, "uninstall", tc.mode)
			if tc.status == 2 {
				if contents(t, f.home+"/base") != "edited" {
					t.Fatal("lost edit")
				}
			} else if _, err := os.Lstat(f.home + "/base"); !os.IsNotExist(err) {
				t.Fatal("approved deletion failed", err)
			}
			if len(f.owned(t)) != 0 {
				t.Fatal("ownership retained")
			}
		})
	}
}

func TestUninstallArguments(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	before := snapshot(t, f.home)
	for _, args := range [][]string{
		{"uninstall", f.config},
		{"uninstall", "--tags", "mac"},
		{"uninstall", "-t", "orb"},
		{"uninstall", "--lazy", "--force"},
		{"install", "--bad-flag"},
		{"install", "--force", ""},
	} {
		f.invoke(t, "", 1, args...)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("invalid arguments changed home")
	}
}
