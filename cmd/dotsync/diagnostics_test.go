package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func checkDiagnostic(t *testing.T, output, path string, source, destination any, codes ...string) {
	t.Helper()
	var rows []map[string]json.RawMessage
	check(t, json.Unmarshal([]byte(output), &rows))
	if codes == nil {
		codes = []string{}
	}
	for _, row := range rows {
		var got string
		check(t, json.Unmarshal(row["path"], &got))
		if got != path {
			continue
		}
		for key, want := range map[string]any{"conflicts": codes, "source_changed": source, "destination_changed": destination} {
			expected, err := json.Marshal(want)
			check(t, err)
			if string(row[key]) != string(expected) {
				t.Fatalf("%s %s = %s, want %s", path, key, row[key], expected)
			}
		}
		if (row["conflict"] != nil) != (len(codes) > 0) {
			t.Fatalf("conflict and codes disagree for %s", path)
		}
		return
	}
	t.Fatalf("missing %s in %s", path, output)
}

func TestDiagnosticReports(t *testing.T) {
	f := setup(t)
	path := f.home + "/base"
	f.sync(t, "", 0)
	checkDiagnostic(t, f.sync(t, "", 0, "-n", "--json"), path, false, false)
	put(t, f.src+"/base", "incoming")
	checkDiagnostic(t, f.sync(t, "", 0, "-n", "--json"), path, true, false)
	put(t, path, "local")
	check(t, os.Chmod(path, 0600))
	before := snapshot(t, f.home)
	source, _ := f.sourceDiff(t, 2, "--json")
	checkDiagnostic(t, source, path, true, nil)
	for _, args := range [][]string{{"-n", "--json"}, {"--json"}} {
		checkDiagnostic(t, f.sync(t, "", 2, args...), path, true, true, "content", "mode")
	}
	for _, command := range []string{"status", "diff"} {
		checkDiagnostic(t, f.invoke(t, "", 2, command, "--json"), path, nil, true)
	}
	checkDiagnostic(t, f.invoke(t, "", 2, "uninstall", "--json"), path, nil, true, "content", "mode")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("diagnostics changed home")
	}
	put(t, f.src+"/base", "fixed")
	check(t, os.Chmod(path, 0644))
	checkDiagnostic(t, f.sync(t, "", 2, "--json"), path, false, true, "content")
	f.invoke(t, "", 0, "override", path)
	checkDiagnostic(t, f.sync(t, "", 0, "-n", "--json"), path, false, true, "content")
	checkDiagnostic(t, f.sync(t, "", 0, "--json"), path, false, true, "content")
	checkDiagnostic(t, f.invoke(t, "", 0, "status", "--json"), path, nil, false)
}

func TestDiagnosticEdgeCases(t *testing.T) {
	f := setup(t)
	path := f.home + "/base"
	put(t, path, "other")
	checkDiagnostic(t, f.sync(t, "", 2, "-n", "--json"), path, nil, nil, "unmanaged")
	put(t, path, "fixed")
	checkDiagnostic(t, f.sync(t, "", 0, "--json"), path, nil, nil)
	check(t, os.Chmod(path, 0600))
	checkDiagnostic(t, f.sync(t, "", 2, "--json"), path, false, true, "mode")
	check(t, os.Chmod(f.src+"/base", 0600))
	checkDiagnostic(t, f.sync(t, "", 0, "--json"), path, true, true)
	check(t, os.Remove(path))
	checkDiagnostic(t, f.sync(t, "", 0, "-n", "--json"), path, false, true)
	check(t, os.Symlink("missing", path))
	checkDiagnostic(t, f.sync(t, "", 2, "--json"), path, false, true, "type")
	check(t, os.Remove(f.src+"/base"))
	checkDiagnostic(t, f.sync(t, "", 2, "--json"), path, true, true, "type")
}

func TestDiagnosticBlockers(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/dir/x", "owned")
	f.sync(t, "", 0)
	check(t, os.RemoveAll(f.home+"/dir"))
	check(t, os.Symlink(t.TempDir(), f.home+"/dir"))
	got := f.sync(t, "", 1, "--json")
	checkDiagnostic(t, got, f.home+"/dir", false, true, "symlink_parent")
	checkDiagnostic(t, got, f.home+"/dir/x", false, nil, "parent")
}
