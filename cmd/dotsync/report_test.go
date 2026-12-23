package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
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

func (f fixture) installDiff(t *testing.T, code int, opts ...string) (string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	argv := append([]string{"install", "--home", f.home, "--diff"}, opts...)
	if got := cli(append(argv, filepath.Dir(f.config)), strings.NewReader(""), &out, &diag); got != code {
		t.Fatalf("exit %d: %s", got, diag.String())
	}
	return out.String(), diag.String()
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
	got, diag := f.installDiff(t, 2)
	for _, want := range []string{"--- a/base\n+++ b/base", "-installed\n+desired", "--- a/gone\n+++ /dev/null", "-removed", "--- /dev/null\n+++ b/new", "+added"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	for _, want := range []string{"CONFLICT", "REPLACE", "mode 0644 → 0755", "binary files differ", "content changed"} {
		if !strings.Contains(diag, want) || strings.Contains(got, want) {
			t.Fatalf("misplaced %q: stdout %q stderr %q", want, got, diag)
		}
	}
	cmd := exec.Command("git", "apply", "--check")
	cmd.Dir = f.home
	cmd.Stdin = strings.NewReader(got)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("invalid patch: %v %s", err, msg)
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
	got, diag := f.installDiff(t, 2)
	if got != "" || strings.Contains(diag, "hidden") || !strings.Contains(diag, "symlink") {
		t.Fatal(got)
	}
}

func TestDiffLargeInput(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", strings.Repeat("x", maxDiffSize+1))
	got, diag := f.installDiff(t, 2)
	if got != "" || !strings.Contains(diag, "over 2 MiB") {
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

func TestInstallPatchRoundTrip(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/nested/file name", "one\ntwo\n")
	put(t, f.src+"/gone", "obsolete\n")
	put(t, f.src+"/mode", "no changes\n")
	f.sync(t, "", 0)
	check(t, os.Chmod(f.src+"/mode", 0755))
	if got, diag := f.installDiff(t, 2, "--verbose"); got != "" || !strings.Contains(diag, "mode 0644 → 0755") || !strings.Contains(diag, "KEEP") {
		t.Fatal(got, diag)
	}
	put(t, f.src+"/nested/file name", "updated\n")
	put(t, f.src+"/base", "no final newline")
	put(t, f.src+"/new", "new\n")
	check(t, os.Remove(f.src+"/gone"))
	patch, diag := f.installDiff(t, 2)
	if !strings.HasPrefix(patch, "--- a/base\n+++ b/base\n@@ ") || strings.Contains(patch, f.home) || !strings.Contains(patch, "\\ No newline at end of file") {
		t.Fatal(patch, diag)
	}
	cmd := exec.Command("git", "apply")
	cmd.Dir = f.home
	cmd.Stdin = strings.NewReader(patch)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", output, err, patch)
	}
	for _, path := range []string{"/base", "/nested/file name", "/new"} {
		if contents(t, f.home+path) != contents(t, f.src+path) {
			t.Fatal(path)
		}
	}
	if _, err := os.Stat(f.home + "/gone"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	checkFile(t, f.home+"/mode", "no changes\n", 0644)
	if out, diag := f.installDiff(t, 2, "--quiet"); out != "" || diag != "" {
		t.Fatal(out, diag)
	}
	if _, diag := f.installDiff(t, 2, "--json"); diag != "" {
		t.Fatal(diag)
	}
}
