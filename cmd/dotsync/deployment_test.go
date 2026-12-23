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
	put(t, tags, " # host\n\nmac # Mac\r\nmac\ntools\n")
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
	f.sync(t, "", 1, "--tags", "mac,tools")
	f.sync(t, "", 1, "--dry-run", "-t", "mac")
	f.sync(t, "", 1, "--diff", "--tags=tools")
	put(t, tags, "")
	f.sync(t, "", 1, "--force", "-t", "mac")
	check(t, os.Remove(tags))
	f.sync(t, "", 1, "--force")
	for _, invalid := range []string{"unknown", "mac,tools", "mac tools"} {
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
	other.sync(t, "", 1, "--diff")
	f.invoke(t, "", 1, "uninstall")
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
