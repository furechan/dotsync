package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fixture struct{ home, src, config string }

func setup(t *testing.T) fixture {
	root := t.TempDir()
	f := fixture{t.TempDir(), root + "/src", root + "/dotsync.toml"}
	put(t, f.config, `mappings = [{src = "src"}]`)
	put(t, f.src+"/base", "fixed")
	return f
}
func (f fixture) sync(t *testing.T, input string, status int, opts ...string) string {
	t.Helper()
	return f.invoke(t, input, status, append(append([]string{"install"}, opts...), filepath.Dir(f.config))...)
}

func (f fixture) invoke(t *testing.T, input string, status int, opts ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	args := append([]string{opts[0], "--home", f.home}, opts[1:]...)
	got := cli(args, strings.NewReader(input), &out, &diag)
	if got != status {
		t.Fatalf("status %d, expected %d: %s %s", got, status, diag.String(), out.String())
	}
	return out.String()
}
func (f fixture) owned(t *testing.T) map[string]kind {
	t.Helper()
	tree := tree{home: f.home, nodes: map[string]*node{}}
	check(t, tree.load(true, &planRequest{command: "status"}))
	result := map[string]kind{}
	for _, n := range tree.nodes {
		if n.Owned.Kind != missing {
			result[strings.TrimPrefix(n.Path, f.home+"/")] = n.Owned.Kind
		}
	}
	return result
}
func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	check(t, err)
	return string(data)
}

func TestDeployment(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/existing/nested/item", "first")
	check(t, os.Mkdir(f.home+"/existing", 0755))
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"base": file, "existing/nested": dir, "existing/nested/item": file}) {
		t.Fatal(got)
	}
	before := snapshot(t, f.home)
	if s := f.sync(t, "", 0); s != "" || !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("unchanged run wrote files", s)
	}
	put(t, f.src+"/existing/nested/item", "second")
	put(t, f.config, `mappings = [{src = "src", readonly = true}]`)
	f.sync(t, "", 0)
	path := f.home + "/existing/nested/item"
	info, err := os.Stat(path)
	check(t, err)
	if info.Mode().Perm() != 0444 || contents(t, path) != "second" {
		t.Fatal("incorrect replacement")
	}
	check(t, os.Remove(f.src+"/existing/nested/item"))
	f.sync(t, "", 0)
	if _, err = os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("directory survived", err)
	}
	if _, err = os.Stat(f.home + "/existing"); err != nil {
		t.Fatal("unmanaged parent lost")
	}
}

func TestConflictChoices(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/edited", "repo")
	put(t, f.src+"/gone", "repo")
	f.sync(t, "", 0)
	put(t, f.home+"/edited", "local")
	put(t, f.home+"/gone", "local")
	check(t, os.Remove(f.src+"/gone"))
	put(t, f.src+"/a", "same")
	put(t, f.home+"/a", "same")
	put(t, f.src+"/safe", "new")
	before := snapshot(t, f.home)
	f.sync(t, "y\n", 1, "--interactive")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("writes before all prompts resolved")
	}
	f.sync(t, "yes\ny\nn\n", 2, "--interactive")
	if got := f.owned(t); got["gone"] != missing || got["a"] != file || got["safe"] != file || contents(t, f.home+"/edited") != "repo" || contents(t, f.home+"/gone") != "local" {
		t.Fatal(got)
	}
	put(t, f.home+"/edited", "changed")
	f.sync(t, "", 2, "--lazy")
	if f.owned(t)["edited"] != file || contents(t, f.home+"/edited") != "changed" {
		t.Fatal("skip lost ownership or local contents")
	}
	f.sync(t, "", 0, "--force")
	if f.owned(t)["edited"] != file || contents(t, f.home+"/edited") != "repo" {
		t.Fatal("force failed")
	}
	check(t, os.Remove(f.src+"/edited"))
	put(t, f.home+"/edited", "local")
	f.sync(t, "", 0, "--force")
	if _, err := os.Stat(f.home + "/edited"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestInterruptedSync(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/a/b/new", "new")
	put(t, f.src+"/z", "original")
	request := planRequest{command: "install", directory: filepath.Dir(f.config)}
	plan, err := buildPlan(f.home, &request, false, false)
	check(t, err)
	home, err := lockHome(f.home, false)
	check(t, err)
	defer home.Close()
	f.sync(t, "", 1, "--force")
	put(t, f.src+"/z", "changed")
	if err = execute(home, plan, request); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatal(err)
	}
	if got := f.owned(t); got["a"] != dir || got["a/b"] != dir || got["a/b/new"] != file || got["z"] != missing {
		t.Fatal(got)
	}
	check(t, home.Close())
	if output := f.sync(t, "", 0); strings.Count(output, "COPY") != 1 {
		t.Fatal(output)
	}
}

func TestLinkSafety(t *testing.T) {
	f := setup(t)
	check(t, os.Symlink(f.src+"/base", f.home+"/base"))
	f.sync(t, "", 0, "--force")
	info, err := os.Lstat(f.home + "/base")
	check(t, err)
	if !info.Mode().IsRegular() {
		t.Fatal(info)
	}
	put(t, f.home+"/base", "independent")
	if contents(t, f.src+"/base") != "fixed" {
		t.Fatal("wrote through link")
	}
	put(t, f.src+"/dir/file", "abc")
	check(t, os.Mkdir(f.home+"/dir", 0700))
	request := planRequest{command: "install", directory: filepath.Dir(f.config)}
	plan, err := buildPlan(f.home, &request, false, false)
	check(t, err)
	check(t, os.Remove(f.home+"/dir"))
	outside := t.TempDir()
	check(t, os.Symlink(outside, f.home+"/dir"))
	home, err := lockHome(f.home, false)
	check(t, err)
	defer home.Close()
	if err = execute(home, plan, request); err == nil {
		t.Fatal("parent swap accepted")
	}
	if _, err = os.Stat(outside + "/file"); !os.IsNotExist(err) {
		t.Fatal("wrote outside home")
	}
}

func TestConversions(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/x", "file")
	f.sync(t, "", 0)
	check(t, os.Remove(f.src+"/x"))
	put(t, f.src+"/x/sub", "nested")
	f.sync(t, "", 0)
	if got := f.owned(t); got["x"] != dir || got["x/sub"] != file {
		t.Fatal(got)
	}
	check(t, os.Remove(f.src+"/x/sub"))
	check(t, os.Remove(f.src+"/x"))
	put(t, f.src+"/x", "file again")
	f.sync(t, "", 0)
	if got := f.owned(t); got["x"] != file || got["x/sub"] != missing {
		t.Fatal(got)
	}
}

func TestLedgerFailure(t *testing.T) {
	f := setup(t)
	ledger(t, f.home, func(db *sql.DB) {
		_, err := db.Exec("CREATE TRIGGER reject BEFORE INSERT ON objects BEGIN SELECT RAISE(ABORT,'test failure'); END")
		check(t, err)
	})
	put(t, f.src+"/later", "later")
	var plan []*node
	check(t, json.Unmarshal([]byte(f.sync(t, "", 1, "--json")), &plan))
	if len(plan) != 2 || plan[0].Result != "failed" || !strings.Contains(plan[0].Error, "test failure") || plan[1].Result != "" {
		t.Fatal(plan)
	}
	if contents(t, f.home+"/base") != "fixed" || len(f.owned(t)) != 0 {
		t.Fatal("expected unrecorded file")
	}
	if _, err := os.Stat(f.home + "/later"); !os.IsNotExist(err) {
		t.Fatal("continued after failure")
	}
	preview(t, f.home, f.config, 2)
}

func TestCleanupAfterConflict(t *testing.T) {
	for _, mode := range []string{"--lazy", "--force"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			put(t, f.src+"/foo/item", "owned")
			f.sync(t, "", 0)
			check(t, os.Remove(f.src+"/foo/item"))
			put(t, f.home+"/foo/item", "edited")
			if mode == "--force" {
				f.sync(t, "", 0, mode)
				if _, err := os.Stat(f.home + "/foo"); !os.IsNotExist(err) {
					t.Fatal("empty directory survived")
				}
			} else {
				f.sync(t, "", 2, mode)
				if contents(t, f.home+"/foo/item") != "edited" {
					t.Fatal("lost local edit")
				}
			}
			if got := f.owned(t); len(got) != 1 || got["base"] != file {
				t.Fatal(got)
			}
		})
	}
}

func TestReservedPaths(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/.local/bin/tool", "test")
	f.sync(t, "", 0)
	if got := f.owned(t); got[".local"] != missing || got[".local/bin"] != dir {
		t.Fatal(got)
	}
	f.sync(t, "", 0)
	put(t, f.src+"/"+stateDir+"/ledger.db", "bad")
	f.sync(t, "", 1, "--force")
	if f.owned(t)["base"] != file {
		t.Fatal("overwrote database")
	}
}

func TestDirectoryPermissions(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged permission checks")
	}
	f := setup(t)
	folder := f.home + "/z"
	put(t, f.src+"/z/item", "original")
	f.sync(t, "", 0)
	defer os.Chmod(folder, 0700)
	check(t, os.Chmod(folder, 0555))
	f.sync(t, "", 0) // KEEP needs no parent write permission.
	put(t, f.src+"/base", "unrelated")
	put(t, f.src+"/z/item", "changed")
	plan := preview(t, f.home, f.config, 2)
	n := plan[len(plan)-1]
	if n.Action != "BLOCK" || !strings.Contains(n.Conflict, folder) {
		t.Fatal(n)
	}
	for _, mode := range []string{"--interactive", "--lazy", "--force"} {
		f.sync(t, "", 1, mode)
		if contents(t, f.home+"/base") != "fixed" || contents(t, folder+"/item") != "original" {
			t.Fatal("partial installation")
		}
	}
	check(t, os.Chmod(folder, 0600))
	blocked, err := buildPlan(f.home, &planRequest{command: "install", directory: filepath.Dir(f.config)}, false, true)
	check(t, err)
	for _, n := range blocked {
		if strings.HasPrefix(n.Path, folder) && n.Action != "BLOCK" {
			t.Fatal(n)
		}
	}
	// A parent that allows search and write need not allow directory listing.
	check(t, os.Chmod(folder, 0300))
	f.sync(t, "", 0)
	if contents(t, folder+"/item") != "changed" {
		t.Fatal("replacement failed")
	}
	info, err := os.Stat(folder)
	check(t, err)
	if info.Mode().Perm() != 0300 {
		t.Fatal("changed existing directory permissions")
	}
}

func TestDirectoryPermissionBeforeCreationAndDeletion(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged permission checks")
	}
	f := setup(t)
	folder := f.home + "/existing"
	check(t, os.Mkdir(folder, 0555))
	defer os.Chmod(folder, 0700)
	put(t, f.src+"/existing/sub/file", "new")
	f.sync(t, "", 1, "--force")
	if _, err := os.Stat(f.home + "/base"); !os.IsNotExist(err) {
		t.Fatal("partial installation")
	}
	check(t, os.Chmod(folder, 0755))
	f.sync(t, "", 0)
	check(t, os.Remove(f.src+"/existing/sub/file"))
	check(t, os.Chmod(folder, 0555))
	f.sync(t, "", 1, "--force")
	if contents(t, folder+"/sub/file") != "new" {
		t.Fatal("deleted child before detecting blocked directory removal")
	}
}

func TestEmptyMapping(t *testing.T) {
	f := setup(t)
	check(t, os.Remove(f.src+"/base"))
	if plan := preview(t, f.home, f.config, 0); len(plan) != 0 {
		t.Fatal(plan)
	}
	f.sync(t, "", 0)
	entries, err := os.ReadDir(f.home)
	check(t, err)
	if len(entries) != 1 || entries[0].Name() != ".local" {
		t.Fatal(entries)
	}
	put(t, f.config, `mappings = [{src = "src", dest = "existing/empty"}, {src = "src", dest = "existing/empty"}]`)
	check(t, os.Mkdir(f.home+"/existing", 0755))
	put(t, f.home+"/existing/other", "keep")
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"existing/empty": dir}) {
		t.Fatal(got)
	}
	if s := f.sync(t, "", 0); s != "" {
		t.Fatal(s)
	}
	if contents(t, f.home+"/existing/other") != "keep" {
		t.Fatal("unrelated file changed")
	}
}

func TestRepeatedTags(t *testing.T) {
	f := setup(t)
	root := filepath.Dir(f.config)
	put(t, root+"/mac/tool", "mac")
	put(t, root+"/sops/key", "sops")
	put(t, f.config, `mappings = [{src = "src"}, {src = "mac", tags = ["mac"]}, {src = "sops", tags = ["sops"]}]`)
	f.sync(t, "", 0, "--tags", "mac,sops")
	before := snapshot(t, f.home)
	for _, args := range [][]string{
		{"--tags", "mac", "--tags", "sops"},
		{"-t", "mac", "-t", "sops"},
		{"--tags=mac,sops", "-t", "mac"},
	} {
		for _, n := range preview(t, f.home, f.config, 0, args...) {
			if n.Action != "KEEP" {
				t.Fatalf("%v planned %s for %s", args, n.Action, n.Path)
			}
		}
		f.sync(t, "", 0, args...)
	}
	for _, bad := range []string{"", "unknown", "mac,"} {
		f.sync(t, "", 1, "-t", bad, "--tags", "mac,sops")
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("repeated tags changed installation")
	}
}

func TestReleaseBelowReadOnlyParent(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged permission checks")
	}
	f := setup(t)
	put(t, f.src+"/p/x/config", "managed")
	f.sync(t, "", 0)
	check(t, os.Remove(f.src+"/p/x/config"))
	put(t, f.home+"/p/x/notes", "unrelated")
	check(t, os.Chmod(f.home+"/p", 0555))
	defer os.Chmod(f.home+"/p", 0755)
	preview(t, f.home, f.config, 0)
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"base": file}) {
		t.Fatal(got)
	}
	if contents(t, f.home+"/p/x/notes") != "unrelated" {
		t.Fatal("lost unrelated file")
	}
	if _, err := os.Stat(f.home + "/p/x/config"); !os.IsNotExist(err) {
		t.Fatal("obsolete file remains")
	}
}

func TestApprovedCleanupPreflight(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires unprivileged permission checks")
	}
	f := setup(t)
	put(t, f.src+"/p/x/y/config", "managed")
	f.sync(t, "", 0)
	check(t, os.Remove(f.src+"/p/x/y/config"))
	put(t, f.home+"/p/x/y/config", "edited")
	check(t, os.Chmod(f.home+"/p", 0555))
	defer os.Chmod(f.home+"/p", 0755)
	before := snapshot(t, f.home)
	f.sync(t, "y\n", 1, "--interactive")
	if !reflect.DeepEqual(snapshot(t, f.home), before) {
		t.Fatal("partial writes after approving cleanup")
	}
	f.sync(t, "", 2, "--lazy")
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"base": file}) {
		t.Fatal(got)
	}
	if contents(t, f.home+"/p/x/y/config") != "edited" {
		t.Fatal("lost skipped edit")
	}
}

func TestNewChildDuringCleanup(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/old/config", "managed")
	f.sync(t, "", 0)
	check(t, os.Remove(f.src+"/old/config"))
	home, err := lockHome(f.home, false)
	check(t, err)
	defer home.Close()
	request := planRequest{command: "install", directory: filepath.Dir(f.config)}
	plan, err := buildPlan(f.home, &request, false, false)
	check(t, err)
	put(t, f.home+"/old/notes", "late arrival")
	check(t, execute(home, plan, request))
	if contents(t, f.home+"/old/notes") != "late arrival" {
		t.Fatal("lost late arrival")
	}
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"base": file}) {
		t.Fatal(got)
	}
}

func TestStrictDiagnostics(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/base", "fixed")
	put(t, f.src+"/second", "desired")
	put(t, f.home+"/second", "local")
	put(t, f.src+"/safe", "new")
	before := snapshot(t, f.home)
	var out, diag bytes.Buffer
	args := []string{"install", "--home", f.home, filepath.Dir(f.config)}
	input := strings.NewReader("yes\nyes\n")
	if code := cli(args, input, &out, &diag); code != 2 || input.Len() != 8 || out.Len() != 0 {
		t.Fatal(code, out.String(), diag.String())
	}
	for _, part := range []string{"/base", "/second", "unmanaged file", "ADOPT", "REPLACE", "No changes applied"} {
		if !strings.Contains(diag.String(), part) {
			t.Fatal(diag.String())
		}
	}
	var plan []*node
	check(t, json.Unmarshal([]byte(f.sync(t, "", 2, "--strict", "--json")), &plan))
	if len(plan) != 3 || plan[0].Conflict == "" || plan[1].Action != "COPY" || plan[2].Conflict == "" {
		t.Fatal(plan)
	}
	for _, n := range plan {
		if n.Result != "aborted" {
			t.Fatal(n)
		}
	}
	for _, mode := range []string{"--lazy", "--force", "--interactive", "--diff"} {
		f.sync(t, "", 1, "--strict", mode)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("strict changed home")
	}
}

func TestBlockedPlanDiagnostics(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/base", "local")
	put(t, f.src+"/dir/child", "new")
	check(t, os.Symlink(t.TempDir(), f.home+"/dir"))
	var plan []*node
	check(t, json.Unmarshal([]byte(f.sync(t, "", 1, "--force", "--json")), &plan))
	if len(plan) != 3 || plan[0].Conflict == "" || plan[1].Action != "BLOCK" || plan[2].Action != "BLOCK" || contents(t, f.home+"/base") != "local" {
		t.Fatal(plan)
	}
}
