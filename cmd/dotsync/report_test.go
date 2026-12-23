package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestStatusWithoutCheckout(t *testing.T) {
	f := setup(t)
	empty := snapshot(t, f.home)
	if got := f.invoke(t, "", 0, "status", "--json"); got != "[]\n" || !reflect.DeepEqual(empty, snapshot(t, f.home)) {
		t.Fatal(got)
	}
	for _, name := range []string{"sub/gone", "mode", "link"} {
		put(t, f.src+"/"+name, "old")
	}
	f.sync(t, "", 0)
	put(t, f.src+"/base", "source changed")
	put(t, f.home+"/unmanaged", "leave alone")
	if got := f.invoke(t, "", 0, "status"); got != "" {
		t.Fatal(got)
	}
	check(t, os.Remove(f.config))
	check(t, os.RemoveAll(f.src))
	put(t, f.home+"/base", "edited")
	check(t, os.Chmod(f.home+"/mode", 0600))
	check(t, os.RemoveAll(f.home+"/sub"))
	check(t, os.Remove(f.home+"/link"))
	check(t, os.Symlink("base", f.home+"/link"))
	before := snapshot(t, f.home)
	got := f.invoke(t, "", 2, "status")
	for _, want := range []string{"MODIFIED", "content changed", "mode changed from 0644 to 0600", "TYPE", "file → symlink", "MISSING", "/sub/gone"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "unmanaged") || f.invoke(t, "", 2, "status", "-q") != "" {
		t.Fatal(got)
	}
	var entries []reportEntry
	check(t, json.Unmarshal([]byte(f.invoke(t, "", 2, "status", "--json")), &entries))
	if len(entries) != 5 || entries[0].Detail != "content changed" || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal(got)
	}
}

func TestDiff(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/gone", "removed\n")
	put(t, f.src+"/mode", "unchanged")
	put(t, f.src+"/binary", "old\x00")
	f.sync(t, "", 0)
	if got := f.sync(t, "", 0, "--diff"); got != "" {
		t.Fatal(got)
	}
	put(t, f.home+"/base", "installed\n")
	put(t, f.src+"/base", "desired\n")
	put(t, f.src+"/new", "added\n")
	check(t, os.Remove(f.src+"/gone"))
	check(t, os.Chmod(f.src+"/mode", 0755))
	put(t, f.src+"/binary", "secret\x00")
	before := snapshot(t, f.home)
	canonical, err := filepath.EvalSymlinks(f.src)
	check(t, err)
	got := f.sync(t, "", 2, "--diff")
	for _, want := range []string{"--- " + f.home + "/base", "+++ " + canonical + "/base", "-installed\n+desired", "-removed", "+added", "mode 0644 → 0755", "binary files differ", "content changed"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, "secret") || f.sync(t, "", 2, "--diff", "-q") != "" {
		t.Fatal(got)
	}
	var entries []reportEntry
	check(t, json.Unmarshal([]byte(f.sync(t, "", 2, "--diff", "--json")), &entries))
	if len(entries) != 5 || !strings.Contains(entries[0].Diff, "-installed") || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("incorrect JSON or changed home")
	}
}

func TestReportSelection(t *testing.T) {
	f := setup(t)
	put(t, f.config, `mappings = [{src = "src", tags = ["mac"]}]`)
	before := snapshot(t, f.home)
	f.sync(t, "", 2, "--diff", "--tags", "mac")
	for _, args := range [][]string{
		{"diff", f.config}, {"status", f.config}, {"status", "-t", "mac"},
		{"status", "--diff"}, {"uninstall", "--status"}, {"uninstall", "--diff"},
		{"status", "--force"}, {"diff", "--lazy"}, {"install", "--diff", "--interactive"},
	} {
		f.invoke(t, "", 1, args...)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("report changed home")
	}
}

func TestDiffLink(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/private", "hidden")
	check(t, os.Symlink("private", f.home+"/base"))
	got := f.sync(t, "", 2, "--diff")
	if strings.Contains(got, "hidden") || !strings.Contains(got, "symlink") {
		t.Fatal(got)
	}
}

func TestDiffLargeInput(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", strings.Repeat("x", maxDiffSize+1))
	got := f.sync(t, "", 2, "--diff")
	if len(got) > 1024 || !strings.Contains(got, "over 2 MiB") {
		t.Fatal("expected summary for large input")
	}
}

func TestSourceOnlyChange(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	put(t, f.src+"/base", "source update\n")
	if got := f.invoke(t, "", 0, "status", "--verbose"); !strings.Contains(got, "KEEP") {
		t.Fatal(got)
	}
	if got := f.sync(t, "", 2, "--diff"); !strings.Contains(got, "+source update") {
		t.Fatal(got)
	}
	f.sync(t, "", 0)
	f.sync(t, "", 0, "--diff")
	f.invoke(t, "", 0, "status")
}
