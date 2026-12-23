package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, data string) {
	t.Helper()
	check(t, os.MkdirAll(filepath.Dir(path), 0755))
	check(t, os.WriteFile(path, []byte(data), 0644))
	check(t, os.Chmod(path, 0644))
}

func snapshot(t *testing.T, root string) map[string]string {
	result := map[string]string{}
	check(t, filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		var data []byte
		if info.Mode().IsRegular() {
			data, err = os.ReadFile(path)
		}
		result[path] = fmt.Sprintf("%v %v %x", info.Mode(), info.ModTime(), sha256.Sum256(data))
		return err
	}))
	return result
}

func preview(t *testing.T, home, config string, status int, args ...string) []*node {
	t.Helper()
	before := snapshot(t, home)
	var out, diag bytes.Buffer
	argv := append([]string{"install", "-n", "--json", "--home", home}, args...)
	code := run(append(argv, filepath.Dir(config)), &out, &diag)
	if code != status {
		t.Fatalf("got %d want %d: %s %s", code, status, diag.String(), out.String())
	}
	if !reflect.DeepEqual(before, snapshot(t, home)) {
		t.Fatal("dry run changed home")
	}
	if code == 1 {
		if out.Len() > 0 || diag.Len() == 0 {
			t.Fatal("expected diagnostics only")
		}
		return nil
	}
	var nodes []*node
	check(t, json.Unmarshal(out.Bytes(), &nodes))
	return nodes
}

func TestPreview(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	config := filepath.Join(root, "dotsync.toml")
	put(t, config, `mappings = [{src = "base", readonly = true}, {src = "extra", tags = ["mac", "dev"], dest = "a/b"}, {src = "absent", tags = ["linux"]}]`)
	put(t, root+"/base/.gitconfig", "one")
	put(t, root+"/extra/script", "two")
	check(t, os.Chmod(root+"/extra/script", 0755))
	for name, target := range map[string]string{"broken": "gone", "cycle": ".", "alias": ".gitconfig", "external": "../extra"} {
		check(t, os.Symlink(target, root+"/base/"+name))
	}
	base := preview(t, home, config, 0)
	if len(base) != 1 || base[0].Desired.Mode != 0444 || base[0].Action != "COPY" || base[0].Path != home+"/.gitconfig" {
		t.Fatal(base)
	}
	nodes := preview(t, home, config, 0, "--tags", "mac,dev")
	if len(nodes) != 4 || nodes[1].Action != "CREATE" || nodes[2].Path != home+"/a/b" || nodes[3].Desired.Mode != 0755 {
		t.Fatal(nodes)
	}
	preview(t, home, config, 1, "-t", "linux")
	preview(t, home, config, 1, "-t", "unknown")
	put(t, home+"/.gitconfig", "one")
	check(t, os.Chmod(home+"/.gitconfig", 0444))
	if n := preview(t, home, config, 0)[0]; n.Action != "FAST-FORWARD" || n.Conflict != "" {
		t.Fatal(n)
	}
	check(t, os.Symlink(root, home+"/a"))
	preview(t, home, config, 2, "-t", "mac")
}

func TestDestinationLinks(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	config := root + "/dotsync.toml"
	put(t, config, `mappings = [{src = "base"}]`)
	put(t, root+"/base/file", "one")
	for _, target := range []string{root + "/base/file", root, root + "/missing"} {
		check(t, os.Symlink(target, home+"/file"))
		n := preview(t, home, config, 2)[0]
		if n.Actual.Kind != link || n.Action != "REPLACE" || n.Conflict == "" {
			t.Fatal(n)
		}
		check(t, os.Remove(home+"/file"))
	}
}

func ledger(t *testing.T, home string, fill func(*sql.DB)) {
	path := filepath.Join(home, stateDir, "ledger.db")
	check(t, os.MkdirAll(filepath.Dir(path), 0755))
	db, err := sql.Open("sqlite", path)
	check(t, err)
	defer db.Close()
	schema, err := os.ReadFile("ledger_v1.sql")
	check(t, err)
	_, err = db.Exec(string(schema))
	check(t, err)
	fill(db)
}

func TestCleanup(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	put(t, root+"/dotsync.toml", `mappings = [{src = "base"}]`)
	put(t, root+"/base/stay", "data")
	put(t, home+"/old/sub/file", "old")
	ledger(t, home, func(db *sql.DB) {
		for _, path := range []string{"/old", "/old/sub"} {
			_, err := db.Exec("INSERT INTO objects(path,kind) VALUES(?,'directory')", home+path)
			check(t, err)
		}
		_, err := db.Exec("INSERT INTO objects VALUES(?,'file',?,?,?)", home+"/old/sub/file", root+"/gone", fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("old"))), 0644)
		check(t, err)
	})
	plan := preview(t, home, root+"/dotsync.toml", 0)
	if len(plan) != 4 || plan[0].Action != "DELETE" || plan[2].Path != home+"/old/sub" || plan[3].Action != "DELETE" {
		t.Fatal(plan)
	}
	put(t, home+"/old/foreign", "keep")
	if n := preview(t, home, root+"/dotsync.toml", 0)[3]; n.Action != "RELEASE" {
		t.Fatal(n)
	}
	check(t, os.Chmod(home+"/old/sub/file", 0600))
	plan = preview(t, home, root+"/dotsync.toml", 2)
	if !strings.Contains(plan[0].Conflict, "0644 to 0600") || plan[2].Action != "RELEASE" {
		t.Fatal(plan)
	}
	check(t, os.Rename(home+"/old", home+"/moved"))
	check(t, os.Symlink("moved", home+"/old"))
	preview(t, home, root+"/dotsync.toml", 2)
}

func TestValidation(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	config := root + "/dotsync.toml"
	put(t, root+"/one/File", "a")
	put(t, root+"/two/file", "b")
	put(t, config, `mappings = [{src = "one"}, {src = "two"}]`)
	preview(t, home, config, 1, "--ignore-case=true")
	preview(t, home, config, 0, "--ignore-case=false")
	for _, bad := range []string{`mappings = []`, `mappings = [{src = "one", target = "."}]`, `mappings = [{src = "one", dest = ".."}]`, `mappings = [{src = "one"}, {src = "one"}]`} {
		put(t, config, bad)
		preview(t, home, config, 1)
	}
	put(t, config, `mappings = [{src = "one"}]`)
	put(t, filepath.Join(home, stateDir, "ledger.db"), "corrupt")
	preview(t, home, config, 1)
}

func TestInstalledFile(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	config := root + "/dotsync.toml"
	put(t, config, `mappings = [{src = "base"}]`)
	put(t, root+"/base/item", "hello")
	put(t, home+"/item", "hello")
	ledger(t, home, func(db *sql.DB) {
		_, err := db.Exec("INSERT INTO objects VALUES(?,'file',?,?,?)", home+"/item", root+"/base/item", fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("hello"))), 0644)
		check(t, err)
	})
	if n := preview(t, home, config, 0)[0]; n.Action != "KEEP" {
		t.Fatal(n)
	}
	put(t, config, `mappings = [{src = "base", readonly = true}]`)
	if n := preview(t, home, config, 0)[0]; n.Action != "REPLACE" {
		t.Fatal(n)
	}
	check(t, os.Chmod(home+"/item", 0444))
	if n := preview(t, home, config, 0)[0]; n.Action != "FAST-FORWARD" || n.Conflict != "" {
		t.Fatal(n)
	}
	check(t, os.Remove(home+"/item"))
	if n := preview(t, home, config, 0)[0]; n.Action != "COPY" {
		t.Fatal(n)
	}
}

func TestHomeCaseDetection(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/Probe", "test")
	probe, err := os.Stat(f.home + "/probe")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	put(t, f.src+"/Upper", "one")
	put(t, filepath.Dir(f.src)+"/second/upper", "two")
	put(t, f.config, `mappings = [{src = "src"}, {src = "second"}]`)
	if probe != nil {
		preview(t, f.home, f.config, 1)
	} else {
		preview(t, f.home, f.config, 0)
	}
}

func TestUnicodeRename(t *testing.T) {
	for _, mode := range []string{"--interactive", "--lazy", "--force"} {
		t.Run(mode, func(t *testing.T) {
			f := setup(t)
			old, newName := "caf\u00e9", "cafe\u0301"
			put(t, filepath.Join(f.src, old), "coffee")
			f.sync(t, "", 0)
			_, err := os.Stat(filepath.Join(f.home, newName))
			equivalent := err == nil
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			check(t, os.Rename(filepath.Join(f.src, old), filepath.Join(f.src, newName)))
			plan := preview(t, f.home, f.config, 0)
			if equivalent {
				if len(plan) != 2 {
					t.Fatal("alias created duplicate actions")
				}
				for _, n := range plan {
					if n.Action != "KEEP" {
						t.Fatal(n)
					}
				}
			} else if len(plan) != 3 {
				t.Fatal("distinct names were merged")
			}
			f.sync(t, "", 0, mode)
			if contents(t, filepath.Join(f.home, newName)) != "coffee" {
				t.Fatal("lost desired file")
			}
			if len(f.owned(t)) != 2 {
				t.Fatal("wrong ledger size")
			}
			if s := f.sync(t, "", 0); s != "" {
				t.Fatal(s)
			}
		})
	}
}
