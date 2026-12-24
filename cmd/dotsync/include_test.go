package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestMappingInclude(t *testing.T) {
	f := setup(t)
	for _, name := range []string{"nested/demo.sops.env", "keys/data.json", "other/data.json", "keys/skip.json", "cache/demo.sops.env", "draft.txt", "match.json/plain"} {
		put(t, f.src+"/"+name, "test")
	}
	check(t, os.Symlink(f.src+"/draft.txt", f.src+"/link.sops.env"))
	put(t, f.config, `exclude=["cache","skip.json"]
mappings=[
 {src="src",dest="vault",include=["*.sops.env","keys/*.json","match.json"]},
 {src="src",dest="other",include=["base"]},
]`)
	f.sync(t, "", 0)
	want := map[string]kind{"vault": dir, "vault/nested": dir, "vault/nested/demo.sops.env": file, "vault/keys": dir, "vault/keys/data.json": file, "other": dir, "other/base": file}
	if got := f.owned(t); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

func TestIncludePerPackage(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/one/conf/a", "a")
	put(t, f.src+"/two/conf/b", "b")
	put(t, f.src+"/two/nested/conf/c", "c")
	put(t, f.config, `mappings=[{src="src/*",include=["conf/*"]}]`)
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"conf": dir, "conf/a": file, "conf/b": file}) {
		t.Fatal(got)
	}
}

func TestInvalidInclude(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	before := snapshot(t, f.home)
	for _, patterns := range []string{`[]`, `[""]`, `["["]`, `["base","/absolute"]`} {
		put(t, f.config, `mappings=[{src="src",include=`+patterns+`}]`)
		f.sync(t, "", 1, "--force")
		if _, diag := f.sourceDiff(t, 1); !strings.Contains(diag, "include") {
			t.Fatal(patterns, diag)
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("invalid include changed home")
	}
}

func TestNarrowInclude(t *testing.T) {
	f := setup(t)
	put(t, f.config, `mappings=[{src="src",dest="out"}]`)
	f.sync(t, "", 0)
	put(t, f.config, `mappings=[{src="src",dest="out",include=["*.json"]}]`)
	before := snapshot(t, f.home)
	if _, diag := f.sourceDiff(t, 2); !strings.Contains(diag, "REMOVED") {
		t.Fatal(diag)
	}
	f.sync(t, "", 0, "--dry-run")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("preview changed home")
	}
	put(t, f.home+"/out/base", "local")
	f.sync(t, "", 2)
	if contents(t, f.home+"/out/base") != "local" {
		t.Fatal("lost local edit")
	}
	put(t, f.home+"/out/base", "fixed")
	f.sync(t, "", 0)
	if got := f.owned(t); !reflect.DeepEqual(got, map[string]kind{"out": dir}) {
		t.Fatal(got)
	}
	if _, err := os.Stat(f.home + "/out/base"); !os.IsNotExist(err) {
		t.Fatal("obsolete copy remains", err)
	}
}
