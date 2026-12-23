package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRestoreAndForget(t *testing.T) {
	f := setup(t)
	path := f.home + "/sub/item"
	data := strings.Repeat("a", maxDiffSize+1)
	put(t, f.src+"/sub/item", data)
	check(t, os.Chmod(f.src+"/sub/item", 0755))
	f.sync(t, "", 0)
	check(t, os.RemoveAll(filepath.Dir(f.config)))
	put(t, f.home+"/base", "local")
	put(t, path, "edit")
	before := snapshot(t, f.home)
	f.invoke(t, "", 0, "restore", "-n", path)
	f.invoke(t, "", 0, "forget", "-n", f.home+"/sub/item")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("preview wrote files")
	}
	f.invoke(t, "", 0, "restore", path)
	info, err := os.Stat(path)
	check(t, err)
	if contents(t, path) != data || info.Mode().Perm() != 0755 || contents(t, f.home+"/base") != "local" {
		t.Fatal("bad restore")
	}
	check(t, os.RemoveAll(filepath.Dir(path)))
	f.invoke(t, "", 0, "restore", f.home+"/sub/item")
	if contents(t, path) != data {
		t.Fatal("missing parent")
	}
	check(t, os.Remove(path))
	f.invoke(t, "", 0, "forget", path)
	f.invoke(t, "", 0, "forget", f.home+"/base")
	if contents(t, f.home+"/base") != "local" || f.owned(t)["base"] != missing || f.owned(t)["sub/item"] != missing {
		t.Fatal("forget")
	}
	f.invoke(t, "", 1, "restore", f.home+"/base")
	f.invoke(t, "", 1, "forget", f.home+"/sub")
}

func TestRestoreSafety(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/sub/item", "original")
	f.sync(t, "", 0)
	outside := t.TempDir()
	put(t, outside+"/item", "external")
	check(t, os.RemoveAll(f.home+"/sub"))
	check(t, os.Symlink(outside, f.home+"/sub"))
	f.invoke(t, "", 1, "restore", f.home+"/sub/item")
	check(t, os.Remove(f.home+"/base"))
	check(t, os.Symlink(outside+"/item", f.home+"/base"))
	f.invoke(t, "", 0, "restore", f.home+"/base")
	if contents(t, outside+"/item") != "external" || contents(t, f.home+"/base") != "fixed" {
		t.Fatal("followed symlink")
	}
	db, err := sql.Open("sqlite", filepath.Join(f.home, stateDir, ledgerName))
	check(t, err)
	put(t, f.home+"/base", "local")
	for _, query := range []string{"UPDATE objects SET content=x'ff' WHERE kind='file'", "UPDATE objects SET content=NULL WHERE kind='file'"} {
		_, err = db.Exec(query)
		check(t, err)
		f.invoke(t, "", 1, "restore", "-n", f.home+"/base")
		f.invoke(t, "", 1, "restore", f.home+"/base")
		if contents(t, f.home+"/base") != "local" {
			t.Fatal("invalid snapshot used")
		}
	}
	check(t, db.Close())
}

func TestOverrideWorkflow(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/base", "local")
	put(t, f.src+"/other", "same")
	put(t, f.home+"/other", "different")
	before := snapshot(t, f.home)
	f.invoke(t, "", 0, "override", "-n", f.home+"/base")
	f.invoke(t, "", 0, "override", "--list")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("preview wrote files")
	}
	f.invoke(t, "", 0, "override", f.home+"/base")
	f.sync(t, "", 2)
	if contents(t, f.home+"/base") != "local" || len(f.owned(t)) != 0 {
		t.Fatal("aborted install modified home")
	}
	f.invoke(t, "", 0, "override", f.home+"/other")
	var entries []approval
	check(t, json.Unmarshal([]byte(f.invoke(t, "", 0, "override", "--list", "--json")), &entries))
	if len(entries) != 2 || entries[0].Action != "OVERRIDE" || entries[1].Action != "OVERRIDE" {
		t.Fatal(entries)
	}
	f.invoke(t, "", 0, "override", "--clear", f.home+"/base")
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "override", f.home+"/base")
	if got := f.sync(t, "", 0, "-n"); strings.Count(got, "OVERRIDE") != 2 {
		t.Fatal(got)
	}
	if got := f.sync(t, "", 2, "--diff", "--json"); strings.Count(got, `"override":true`) != 2 {
		t.Fatal(got)
	}
	f.sync(t, "", 0)
	if contents(t, f.home+"/base") != "fixed" || len(f.owned(t)) != 2 || f.invoke(t, "", 0, "override", "--list") != "" {
		t.Fatal("not consumed")
	}
	f.invoke(t, "", 1, "override", f.home+"/base")
	put(t, f.home+"/base", "local")
	f.sync(t, "", 2)
	check(t, os.Remove(f.src+"/base"))
	f.invoke(t, "", 0, "override", f.home+"/base")
	f.invoke(t, "", 2, "uninstall")
	f.sync(t, "", 0)
	if _, err := os.Lstat(f.home + "/base"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestOverrideInvalidation(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	put(t, f.home+"/base", "local")
	f.invoke(t, "", 0, "override", f.home+"/base")
	put(t, f.src+"/base", "new")
	f.sync(t, "", 0, "-n")
	f.invoke(t, "", 0, "override", f.home+"/base")
	put(t, f.home+"/base", "new local")
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "override", f.home+"/base")
	check(t, os.Chmod(f.home+"/base", 0700))
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "override", f.home+"/base")
	f.invoke(t, "", 0, "restore", f.home+"/base")
	if f.invoke(t, "", 0, "override", "--list") != "" {
		t.Fatal("restore retained override")
	}
	check(t, os.Remove(f.home+"/base"))
	check(t, os.Symlink("a", f.home+"/base"))
	f.invoke(t, "", 0, "override", f.home+"/base")
	check(t, os.Remove(f.home+"/base"))
	check(t, os.Symlink("b", f.home+"/base"))
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "forget", f.home+"/base")
	if f.invoke(t, "", 0, "override", "--list") != "" {
		t.Fatal("forget retained override")
	}
}

func TestAdjustValidation(t *testing.T) {
	f := setup(t)
	t.Chdir(f.home)
	put(t, f.src+"/dir/child", "data")
	check(t, os.Symlink(t.TempDir(), f.home+"/dir"))
	for _, args := range [][]string{
		{"forget"}, {"restore", "../outside"}, {"restore", "base", "extra"}, {"forget", "--force", "base"},
		{"override"}, {"override", "--list", "base"}, {"override", "--clear"}, {"override", "--list", "--clear"},
		{"override", "dir/child"}, {"override", "--tags", "mac", "base"}, {"override", "base", filepath.Dir(f.config)},
	} {
		f.invoke(t, "", 1, args...)
	}
}

func TestOverridePartialExecution(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/second", "new")
	f.sync(t, "", 0)
	for _, name := range []string{"base", "second"} {
		put(t, f.home+"/"+name, "edit")
		f.invoke(t, "", 0, "override", f.home+"/"+name)
	}
	db, err := sql.Open("sqlite", filepath.Join(f.home, stateDir, ledgerName))
	check(t, err)
	_, err = db.Exec("CREATE TRIGGER fail_second BEFORE INSERT ON objects WHEN NEW.path LIKE '%/second' BEGIN SELECT RAISE(ABORT,'second failed'); END")
	check(t, err)
	check(t, db.Close())
	f.sync(t, "", 1)
	got := f.invoke(t, "", 0, "override", "--list")
	if strings.Contains(got, "/base") || !strings.Contains(got, "/second") {
		t.Fatal(got)
	}
}

func TestVersionTwoOverride(t *testing.T) {
	f := setup(t)
	ledger(t, f.home, func(db *sql.DB) { _, err := db.Exec(schema); check(t, err) })
	put(t, f.home+"/base", "local")
	before := snapshot(t, f.home)
	f.invoke(t, "", 0, "override", "--list")
	f.invoke(t, "", 0, "override", "-n", f.home+"/base")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("read migrated schema")
	}
	f.invoke(t, "", 0, "override", f.home+"/base")
	f.sync(t, "", 0)
	if contents(t, f.home+"/base") != "fixed" {
		t.Fatal("migration lost override")
	}
}

func TestOverrideWithoutCheckout(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	put(t, f.home+"/base", "local")
	check(t, os.RemoveAll(filepath.Dir(f.config)))
	t.Chdir(t.TempDir())
	f.invoke(t, "", 0, "override", f.home+"/base")
	if contents(t, f.home+"/base") != "local" {
		t.Fatal("override changed destination")
	}
	put(t, f.config, `mappings=[{src="src",tags=["new"]}]`)
	put(t, f.src+"/base", "incoming")
	f.sync(t, "", 0, "--tags", "new", "-n")
	f.sync(t, "", 0, "--tags", "new")
	if contents(t, f.home+"/base") != "incoming" {
		t.Fatal("override depended on source or tags")
	}
	put(t, f.home+"/base", "edited")
	f.invoke(t, "", 0, "override", f.home+"/base")
	check(t, os.Remove(f.src+"/base"))
	if got := f.sync(t, "", 0, "--tags", "new", "-n"); !strings.Contains(got, "(DELETE)") {
		t.Fatal(got)
	}
	f.sync(t, "", 0, "--tags", "new")
	if _, err := os.Stat(f.home + "/base"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestOverrideOldDevelopmentLedger(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	db, err := sql.Open("sqlite", filepath.Join(f.home, stateDir, ledgerName))
	check(t, err)
	_, err = db.Exec("ALTER TABLE overrides ADD COLUMN source_root TEXT NOT NULL DEFAULT ''; ALTER TABLE overrides ADD COLUMN action TEXT NOT NULL DEFAULT 'REPLACE' CHECK(action IN ('REPLACE','DELETE'))")
	check(t, err)
	check(t, db.Close())
	put(t, f.home+"/base", "local")
	f.invoke(t, "", 0, "override", f.home+"/base")
	f.sync(t, "", 0)
	if contents(t, f.home+"/base") != "fixed" {
		t.Fatal("override failed")
	}
}

func TestFileCommandsUseWorkingDirectory(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/nested/base", "nested")
	f.sync(t, "", 0)
	put(t, f.home+"/base", "root edit")
	put(t, f.home+"/nested/base", "nested edit")
	t.Chdir(f.home + "/nested")
	f.invoke(t, "", 0, "override", "base")
	if got := f.invoke(t, "", 0, "override", "--list"); !strings.Contains(got, f.home+"/nested/base") {
		t.Fatal(got)
	}
	f.invoke(t, "", 0, "override", "--clear", "./base")
	f.invoke(t, "", 0, "restore", "./base")
	checkFile(t, f.home+"/nested/base", "nested", 0644)
	put(t, f.home+"/nested/base", "new contents")
	f.invoke(t, "", 0, "adopt", "base")
	checkFile(t, f.src+"/nested/base", "new contents", 0644)
	checkFile(t, f.src+"/base", "fixed", 0644)
	checkFile(t, f.home+"/base", "root edit", 0644)
	f.invoke(t, "", 0, "forget", "base")
	if got := f.owned(t); got["nested/base"] != missing || got["base"] != file {
		t.Fatal(got)
	}
	f.invoke(t, "", 0, "restore", "../base")
	checkFile(t, f.home+"/base", "fixed", 0644)
}

func TestFileCommandsOutsideHome(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	put(t, f.home+"/base", "local")
	outside := t.TempDir()
	put(t, outside+"/base", "outside")
	t.Chdir(outside)
	for _, cmd := range []string{"restore", "adopt", "forget", "override"} {
		f.invoke(t, "", 1, cmd, "base")
		f.invoke(t, "", 1, cmd, outside+"/base")
	}
	checkFile(t, f.home+"/base", "local", 0644)
	checkFile(t, outside+"/base", "outside", 0644)
	f.invoke(t, "", 0, "restore", f.home+"/base")
	checkFile(t, f.home+"/base", "fixed", 0644)
}
