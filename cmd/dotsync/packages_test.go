package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPackageWildcard(t *testing.T) {
	f := setup(t)
	put(t, f.config, `exclude=["*.tmp"]
mappings=[{src="src/*",dest="out",tags=["tools"],readonly=true}]`)
	put(t, f.src+"/git/.config/git/config", "git")
	put(t, f.src+"/shell/.zshrc", "shell")
	put(t, f.src+"/shell/drop.tmp", "skip")
	put(t, f.src+"/.hidden/secret", "skip")
	check(t, os.Symlink(f.src+"/git", f.src+"/linked"))
	f.sync(t, "", 0, "--tags", "tools")
	for name, want := range map[string]string{".config/git/config": "git", ".zshrc": "shell"} {
		path := f.home + "/out/" + name
		if contents(t, path) != want {
			t.Fatal(name)
		}
		info, err := os.Stat(path)
		check(t, err)
		if info.Mode().Perm()&0222 != 0 {
			t.Fatal("writable", name)
		}
	}
	entries, err := os.ReadDir(f.home + "/out")
	check(t, err)
	if len(entries) != 2 {
		t.Fatal(entries)
	}
	put(t, f.src+"/new/tool", "added")
	out, _ := f.sourceDiff(t, 2, "--tags", "tools")
	if !strings.Contains(out, "+added") {
		t.Fatal(out)
	}
	f.sync(t, "", 0, "--tags", "tools")
	if contents(t, f.home+"/out/tool") != "added" {
		t.Fatal("new package missing")
	}
	before := snapshot(t, f.home)
	put(t, f.src+"/new/.zshrc", "duplicate")
	f.sync(t, "", 1, "--tags", "tools", "--force")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("duplicate changed home")
	}
}

func TestPackageWildcardRequiresRealDirectories(t *testing.T) {
	f := setup(t)
	root := filepath.Dir(f.config)
	put(t, f.config, `mappings=[{src="src"},{src="empty/*",tags=["optional"]}]`)
	f.sync(t, "", 0)
	before := snapshot(t, f.home)
	put(t, root+"/empty/file", "ignored")
	check(t, os.Symlink(f.src, root+"/empty/link"))
	put(t, root+"/empty/.hidden/file", "ignored")
	put(t, f.config, `mappings=[{src="empty/*"}]`)
	if _, diag := f.sourceDiff(t, 1); !strings.Contains(diag, "no package directories") {
		t.Fatal(diag)
	}
	f.sync(t, "", 1, "--force")
	check(t, os.Symlink(root, root+"/alias"))
	put(t, f.config, `mappings=[{src="alias/*"}]`)
	f.sync(t, "", 1)
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("invalid wildcard changed home")
	}
}
