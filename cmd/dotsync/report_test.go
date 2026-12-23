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

func (f fixture) sourceDiff(t *testing.T, code int, opts ...string) (string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	argv := append([]string{"diff", "--home", f.home, "--source"}, opts...)
	if got := cli(append(argv, filepath.Dir(f.config)), strings.NewReader(""), &out, &diag); got != code {
		t.Fatalf("exit %d: %s", got, diag.String())
	}
	return out.String(), diag.String()
}

func TestDiff(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", "deployed\n")
	put(t, f.src+"/gone", "removed\n")
	put(t, f.src+"/mode", "unchanged")
	put(t, f.src+"/binary", "old\x00")
	f.sync(t, "", 0)
	if got, _ := f.sourceDiff(t, 0); got != "" {
		t.Fatal(got)
	}
	put(t, f.home+"/base", "installed\n")
	put(t, f.src+"/base", "desired\n")
	put(t, f.src+"/new", "added\n")
	check(t, os.Remove(f.src+"/gone"))
	check(t, os.Chmod(f.src+"/mode", 0755))
	put(t, f.src+"/binary", "secret\x00")
	before := snapshot(t, f.home)
	got, diag := f.sourceDiff(t, 2)
	for _, want := range []string{"--- a/base\n+++ b/base", "-deployed\n+desired", "--- a/gone\n+++ /dev/null", "-removed", "--- /dev/null\n+++ b/new", "+added"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	for _, want := range []string{"MODIFIED", "mode changed from 0644 to 0755", "binary files differ", "content changed"} {
		if !strings.Contains(diag, want) || strings.Contains(got, want) {
			t.Fatalf("misplaced %q: stdout %q stderr %q", want, got, diag)
		}
	}
	if strings.Contains(got, "installed") || strings.Contains(diag, "CONFLICT") {
		t.Fatal(got, diag)
	}
	if quiet, _ := f.sourceDiff(t, 2, "-q"); strings.Contains(got, "secret") || quiet != "" {
		t.Fatal(got)
	}
	var entries []reportEntry
	raw, _ := f.sourceDiff(t, 2, "--json")
	check(t, json.Unmarshal([]byte(raw), &entries))
	if len(entries) != 5 || !strings.Contains(entries[0].Diff, "-deployed") || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("incorrect JSON or changed home")
	}
}

func TestReportSelection(t *testing.T) {
	f := setup(t)
	put(t, f.config, `mappings = [{src = "src", tags = ["mac"]}]`)
	before := snapshot(t, f.home)
	f.sourceDiff(t, 2, "--tags", "mac")
	for _, args := range [][]string{
		{"diff", f.config}, {"status", f.config}, {"status", "-t", "mac"},
		{"install", "--diff"}, {"diff", "--source-diff"}, {"status", "--source"}, {"uninstall", "--status"}, {"uninstall", "--source"},
		{"status", "--force"}, {"diff", "--lazy"}, {"install", "--source-diff"}, {"install", "--source"}, {"diff", "--source", "--interactive"}, {"diff", "--tags", "mac"}, {"diff", "--source", "a", "b"},
	} {
		f.invoke(t, "", 1, args...)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("report changed home")
	}
}

func TestSourceDiffIgnoresInstalledLinks(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/sub/item", "old")
	f.sync(t, "", 0)
	check(t, os.RemoveAll(f.home+"/sub"))
	check(t, os.Symlink("missing", f.home+"/sub"))
	if got, diag := f.sourceDiff(t, 0); got != "" || diag != "" {
		t.Fatal(got, diag)
	}
	put(t, f.src+"/sub/item", "new")
	if got, diag := f.sourceDiff(t, 2); !strings.Contains(got, "+new") || strings.Contains(diag, "symlink") {
		t.Fatal(got, diag)
	}
}

func TestDiffLargeInput(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", strings.Repeat("x", maxDiffSize+1))
	got, diag := f.sourceDiff(t, 2)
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
	if got, _ := f.sourceDiff(t, 2); !strings.Contains(got, "+source update") {
		t.Fatal(got)
	}
	f.sync(t, "", 0)
	f.sourceDiff(t, 0)
	f.invoke(t, "", 0, "status")
}

func TestInstallPatchRoundTrip(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/nested/file name", "one\ntwo\n")
	put(t, f.src+"/gone", "obsolete\n")
	put(t, f.src+"/mode", "no changes\n")
	f.sync(t, "", 0)
	check(t, os.Chmod(f.src+"/mode", 0755))
	if got, diag := f.sourceDiff(t, 2, "--verbose"); got != "" || !strings.Contains(diag, "mode changed from 0644 to 0755") || !strings.Contains(diag, "KEEP") {
		t.Fatal(got, diag)
	}
	put(t, f.src+"/nested/file name", "updated\n")
	put(t, f.src+"/base", "no final newline")
	put(t, f.src+"/new", "new\n")
	check(t, os.Remove(f.src+"/gone"))
	patch, diag := f.sourceDiff(t, 2)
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
	if out, diag := f.sourceDiff(t, 2, "--quiet"); out != "" || diag != "" {
		t.Fatal(out, diag)
	}
	if _, diag := f.sourceDiff(t, 2, "--json"); diag != "" {
		t.Fatal(diag)
	}
}

func TestDiffCommonBaseline(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", "deployed\n")
	f.sync(t, "", 0)
	put(t, f.src+"/base", "incoming\n")
	put(t, f.home+"/base", "local\n")
	check(t, os.Chmod(f.home+"/base", 0600))
	before := snapshot(t, f.home)
	var local, diag bytes.Buffer
	if cli([]string{"diff", "--home", f.home}, strings.NewReader(""), &local, &diag) != 2 {
		t.Fatal(diag.String())
	}
	source, sourceDiag := f.sourceDiff(t, 2)
	prefix := "--- a/base\n+++ b/base\n@@ -1,1 +1,1 @@\n-deployed\n+"
	if local.String() != prefix+"local\n" || source != prefix+"incoming\n" {
		t.Fatal(local.String(), source)
	}
	if !strings.Contains(diag.String(), "mode changed from 0644 to 0600") || strings.Contains(sourceDiag, "mode changed") {
		t.Fatal(diag.String(), sourceDiag)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("reports modified the installation")
	}
}

func TestSourceDiffSelection(t *testing.T) {
	f := setup(t)
	root := filepath.Dir(f.config)
	put(t, root+"/extra/optional", "optional\n")
	put(t, f.src+"/nested/item", "old\n")
	mappings := `mappings=[{src="src"},{src="extra",tags=["mac"]}]`
	put(t, f.config, mappings)
	first, diag := f.sourceDiff(t, 2, "-t", "mac")
	if !strings.Contains(first, "+++ b/optional") || !strings.Contains(diag, "ADDED") {
		t.Fatal(first, diag)
	}
	f.sync(t, "", 0, "-t", "mac")
	if got, _ := f.sourceDiff(t, 0, "-t", "mac"); got != "" {
		t.Fatal(got)
	}
	put(t, f.config, "tags_file='dotsync.tags'\nexclude=['nested']\n"+mappings)
	put(t, root+"/dotsync.tags", "")
	got, diag := f.sourceDiff(t, 2)
	if !strings.Contains(got, "--- a/optional") || !strings.Contains(got, "--- a/nested/item") || !strings.Contains(diag, "REMOVED") {
		t.Fatal(got, diag)
	}
	put(t, root+"/dotsync.tags", "mac")
	got, _ = f.sourceDiff(t, 2)
	if strings.Contains(got, "optional") {
		t.Fatal(got)
	}
	f.invoke(t, "", 0, "diff")
}

func TestSourceDiffSkipsUnownedParents(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/sub/item", "old")
	check(t, os.Mkdir(f.home+"/sub", 0755))
	f.sync(t, "", 0)
	f.sourceDiff(t, 0)
	put(t, filepath.Dir(f.config)+"/other/sub/item", "old")
	put(t, f.config, `mappings=[{src="other"}]`)
	got, diag := f.sourceDiff(t, 2)
	if !strings.Contains(diag, "source path changed") || !strings.Contains(got, "--- a/base") {
		t.Fatal(got, diag)
	}
}

func TestSourceDiffDefaultDirectory(t *testing.T) {
	f := setup(t)
	root := filepath.Dir(f.config)
	t.Chdir(root)
	f.invoke(t, "", 0, "install")
	put(t, f.src+"/base", "incoming\n")
	before := snapshot(t, f.home)
	implicit := f.invoke(t, "", 2, "diff", "--source")
	if !strings.Contains(implicit, "+incoming") {
		t.Fatal(implicit)
	}
	t.Chdir(t.TempDir())
	f.invoke(t, "", 1, "diff", "--source")
	if explicit := f.invoke(t, "", 2, "diff", "--source", root); explicit != implicit {
		t.Fatal(explicit)
	}
	f.invoke(t, "", 0, "diff")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("diff wrote to home")
	}
}
