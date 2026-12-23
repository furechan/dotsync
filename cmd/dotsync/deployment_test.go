package main

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func (f fixture) metadata(t *testing.T) (string, string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(f.home, stateDir, ledgerName))
	check(t, err)
	defer db.Close()
	var root, tags string
	err = db.QueryRow("SELECT source_root,tags FROM installation").Scan(&root, &tags)
	if err != sql.ErrNoRows {
		check(t, err)
	}
	return root, tags
}

func TestTagsFile(t *testing.T) {
	f := setup(t)
	root := filepath.Dir(f.config)
	put(t, root+"/extra/a", "a")
	put(t, root+"/more/b", "b")
	tags := root + "/local.tags"
	const mappings = `mappings = [
    {src="src"}, # shared
    {src="extra", tags=["mac"]},
    {src="more", tags=["tools"]},
]`
	put(t, f.config, "tags_file = 'local.tags'\n"+mappings)
	f.sync(t, "", 1, "--force")
	put(t, tags, "  mac tools\r\n\nmac\ttools\u00a0mac\n")
	f.sync(t, "", 0)
	canonical, err := filepath.EvalSymlinks(root)
	check(t, err)
	if r, v := f.metadata(t); r != canonical || v != "mac,tools" {
		t.Fatal(r, v)
	}
	if contents(t, f.home+"/a") != "a" || contents(t, f.home+"/b") != "b" {
		t.Fatal("missing mapped file")
	}
	before := snapshot(t, f.home)
	for _, selection := range []string{"mac tools", "mac\ntools\n", "mac\ttools", " \t\n"} {
		put(t, tags, selection)
		f.sync(t, "", 0, "--dry-run")
	}
	put(t, tags, "mac tools")
	f.sourceDiff(t, 0)
	put(t, tags, "mac # tools")
	if _, diag := f.sourceDiff(t, 1); !strings.Contains(diag, "comments") {
		t.Fatal(diag)
	}
	put(t, tags, "mac tools")
	f.sync(t, "", 1, "--tags", "mac,tools")
	f.sync(t, "", 1, "--dry-run", "-t", "mac")
	f.sourceDiff(t, 1, "--tags=tools")
	put(t, tags, "")
	f.sync(t, "", 1, "--force", "-t", "mac")
	check(t, os.Remove(tags))
	f.sync(t, "", 1, "--force")
	for _, invalid := range []string{"unknown", "mac,tools", "# host\nmac", "mac # tools", "mac#tools", `"mac"`} {
		put(t, tags, invalid)
		f.sync(t, "", 1)
	}
	for _, invalid := range []string{"tags_file=''", "tagsFile='local.tags'", "unknown=1"} {
		put(t, f.config, invalid+"\n"+mappings)
		f.sync(t, "", 1)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("invalid tag configuration wrote to home")
	}
	put(t, f.config, fmt.Sprintf("tags_file = %q\n%s", tags, mappings))
	put(t, tags, "")
	f.sync(t, "", 0)
	if _, v := f.metadata(t); v != "" || len(f.owned(t)) != 1 {
		t.Fatal("reused previous tags", v)
	}
	put(t, root+"/dotsync.tags", "mac")
	put(t, f.config, mappings)
	f.sync(t, "", 0)
	if len(f.owned(t)) != 1 {
		t.Fatal("loaded undeclared tags file")
	}
}

func TestSourceBinding(t *testing.T) {
	f := setup(t)
	other := setup(t)
	other.home = f.home
	alias := t.TempDir() + "/alias"
	check(t, os.Symlink(filepath.Dir(f.config), alias))
	f.invoke(t, "", 0, "install", alias)
	f.sync(t, "", 0)
	put(t, f.home+"/base", "personal")
	before := snapshot(t, f.home)
	other.sync(t, "", 1, "--force")
	other.sync(t, "", 1, "--dry-run")
	other.sourceDiff(t, 1)
	f.invoke(t, "", 2, "uninstall")
	other.sync(t, "", 1, "--force")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("changed home during refused switch")
	}
	f.invoke(t, "", 2, "uninstall", "--lazy")
	if root, _ := f.metadata(t); root != "" {
		t.Fatal("uninstall left an active binding")
	}
	other.sync(t, "", 0, "--force")
	f.sync(t, "", 1)
	other.invoke(t, "", 0, "uninstall")
	f.sync(t, "", 0)
}

func TestSnapshotMigration(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/base", "fixed")
	ledger(t, f.home, func(db *sql.DB) {
		_, err := db.Exec("INSERT INTO objects VALUES(?,'file',?,?,?)", f.home+"/base", f.src+"/base", fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("fixed"))), 0644)
		check(t, err)
	})
	dbPath := filepath.Join(f.home, stateDir, ledgerName)
	check(t, os.Chmod(dbPath, 0644))
	before := snapshot(t, f.home)
	f.sync(t, "", 0, "-n")
	f.invoke(t, "", 0, "diff")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("preview migrated old database")
	}
	put(t, f.src+"/empty", "")
	put(t, f.src+"/adopt", "sensitive")
	put(t, f.home+"/adopt", "sensitive")
	f.sync(t, "", 0, "--force")
	for path, want := range map[string]os.FileMode{dbPath: 0600, filepath.Dir(dbPath): 0700} {
		i, err := os.Stat(path)
		check(t, err)
		if i.Mode().Perm() != want {
			t.Fatal(path, i.Mode())
		}
	}
	for file, want := range map[string]string{"base": "fixed", "adopt": "sensitive", "empty": ""} {
		b, err := storedContent(f.home, f.home+"/"+file)
		check(t, err)
		if string(b) != want {
			t.Fatal(file, string(b))
		}
	}
	put(t, f.src+"/base", "next\n")
	f.sync(t, "", 0)
	check(t, os.RemoveAll(f.src))
	put(t, f.home+"/base", "local\n")
	if output := f.invoke(t, "", 2, "diff"); !strings.Contains(output, "-next\n+local") {
		t.Fatal(output)
	}
	if output := f.invoke(t, "", 2, "status", "--json"); strings.Contains(output, "sensitive") {
		t.Fatal("snapshot leaked into status")
	}
}

func TestProtectCheckout(t *testing.T) {
	home := t.TempDir()
	root := home + "/dotfiles"
	f := fixture{home, root + "/src", root + "/dotsync.toml"}
	put(t, f.src+"/base", "original")
	alias := t.TempDir() + "/alias"
	check(t, os.Symlink(root, alias))
	for _, dest := range []string{"dotfiles/src", "dotfiles/new", "dotfiles"} {
		put(t, f.config, fmt.Sprintf("mappings=[{src='src',dest='%s'}]", dest))
		before := snapshot(t, home)
		f.sync(t, "", 1, "--force")
		f.invoke(t, "", 1, "diff", "--source", alias)
		if !reflect.DeepEqual(before, snapshot(t, home)) {
			t.Fatal("modified checkout", dest)
		}
	}
	put(t, f.config, "mappings=[{src='src',dest='dotfiles-backup'}]")
	f.sync(t, "", 0)
	// Simulate an older version owning a checkout path.
	db, err := sql.Open("sqlite", filepath.Join(home, stateDir, ledgerName))
	check(t, err)
	_, err = db.Exec("UPDATE objects SET path=? WHERE path=?", f.src+"/base", home+"/dotfiles-backup/base")
	check(t, err)
	check(t, db.Close())
	f.invoke(t, "", 1, "uninstall", "--force")
	f.sync(t, "", 1, "--force")
	if contents(t, f.src+"/base") != "original" {
		t.Fatal("removed source")
	}
}

func TestSkipKeepsDeployedSnapshot(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", "prior\n")
	f.sync(t, "", 0)
	put(t, f.home+"/base", "local\n")
	put(t, f.src+"/base", "desired\n")
	put(t, f.home+"/other", "unmanaged")
	put(t, f.src+"/other", "new")
	f.sync(t, "", 2, "--lazy")
	f.sync(t, "n\nn\n", 2, "--interactive")
	if got := f.owned(t); got["base"] != file || got["other"] != missing {
		t.Fatal(got)
	}
	f.invoke(t, "", 2, "status")
	if got := f.invoke(t, "", 2, "diff"); !strings.Contains(got, "-prior\n+local") || strings.Contains(got, "desired") {
		t.Fatal(got)
	}
	f.sync(t, "", 0, "--force")
	f.invoke(t, "", 0, "diff")
}

func TestExclude(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	for _, name := range []string{"nested/.DS_Store", "nested/x.zwc", "nested/cache/secret", "tmp/one", "nested/tmp/one"} {
		put(t, f.src+"/"+name, "data")
	}
	for _, pattern := range []string{"[", "", "/absolute"} {
		put(t, f.config, fmt.Sprintf("exclude=[%q]\nmappings=[{src='src'}]", pattern))
		f.sync(t, "", 1, "--force")
	}
	put(t, f.config, `exclude=[".DS_Store","*.zwc","cache","tmp/*","base"]
mappings=[{src="src"}]`)
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"nested": dir, "nested/tmp": dir, "nested/tmp/one": file}) {
		t.Fatal(got)
	}
	if _, err := os.Stat(f.home + "/base"); !os.IsNotExist(err) {
		t.Fatal("obsolete file remains", err)
	}
}

func TestCheckoutCaseAlias(t *testing.T) {
	home := t.TempDir()
	root := home + "/dotfiles"
	put(t, root+"/src/base", "original")
	put(t, root+"/dotsync.toml", `mappings=[{src="src", dest="DOTFILES/src"}]`)
	request := planRequest{command: "install", directory: root, filesystemFold: true}
	if _, err := buildPlan(home, &request, false, true); err == nil || !strings.Contains(err.Error(), "overlaps source") {
		t.Fatal(err)
	}
}
