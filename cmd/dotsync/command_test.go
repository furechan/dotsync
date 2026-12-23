package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExplicitInstall(t *testing.T) {
	f := setup(t)
	t.Setenv("HOME", f.home)
	t.Chdir(filepath.Dir(f.config))
	before := snapshot(t, f.home)
	var out, diag bytes.Buffer
	if run(nil, &out, &diag) != 0 || !strings.Contains(out.String(), "dotsync install") {
		t.Fatal(out.String(), diag.String())
	}
	for _, args := range [][]string{
		{"dotsync.json"}, {"--uninstall"}, {"--status"}, {"--diff"},
		{"install", "dotsync.json"}, {"install", "missing"}, {"install", ".", "."},
		{"install", "--tags", "bad"}, {"uninstall", "."}, {"diff", "."},
	} {
		if run(args, &out, &diag) != 1 {
			t.Fatalf("accepted %v", args)
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("unexpected write")
	}
	f.invoke(t, "", 0, "install")
	if contents(t, f.home+"/base") != "fixed" {
		t.Fatal("did not install from current directory")
	}
	t.Chdir(f.src)
	before = snapshot(t, f.home)
	f.invoke(t, "", 1, "install")
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("used parent configuration")
	}
	f.invoke(t, "", 0, "install", "..")
	f.invoke(t, "", 0, "status")
	f.invoke(t, "", 0, "diff")
	f.invoke(t, "", 0, "uninstall")
}

func TestLocalDiff(t *testing.T) {
	f := setup(t)
	put(t, f.src+"/base", "original\n")
	put(t, f.src+"/mode", "same")
	put(t, f.src+"/gone", "removed\n")
	put(t, f.src+"/incoming", "before\n")
	f.sync(t, "", 0)
	put(t, f.src+"/incoming", "after\n")
	put(t, f.src+"/new", "added\n")
	if got := f.invoke(t, "", 0, "diff"); got != "" {
		t.Fatal(got)
	}
	put(t, f.home+"/base", "local\n")
	check(t, os.Remove(f.home+"/gone"))
	check(t, os.Chmod(f.home+"/mode", 0600))
	check(t, os.Remove(f.config))
	before := snapshot(t, f.home)
	got := f.invoke(t, "", 2, "diff")
	for _, part := range []string{"-original\n+local", "-removed", "+++ /dev/null", "mode changed from 0644 to 0600"} {
		if !strings.Contains(got, part) {
			t.Fatalf("missing %q in %s", part, got)
		}
	}
	if strings.Contains(got, "incoming") || strings.Contains(got, "added") {
		t.Fatal(got)
	}
	put(t, f.src+"/base", "upstream\n")
	got = f.invoke(t, "", 2, "diff")
	if !strings.Contains(got, "source also changed") || strings.Contains(got, "upstream") {
		t.Fatal(got)
	}
	put(t, f.src+"/base", "local\n")
	if got = f.invoke(t, "", 2, "diff"); !strings.Contains(got, "source and local contents now match") {
		t.Fatal(got)
	}
	check(t, os.RemoveAll(f.src))
	if got = f.invoke(t, "", 2, "diff"); !strings.Contains(got, "source unavailable") {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(before, snapshot(t, f.home)) {
		t.Fatal("diff changed home")
	}
}
