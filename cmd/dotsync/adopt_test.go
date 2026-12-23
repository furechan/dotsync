package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func checkFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	check(t, err)
	if contents(t, path) != content || info.Mode().Perm() != mode {
		t.Fatalf("unexpected %s: %q %o", path, contents(t, path), info.Mode().Perm())
	}
}

func TestAdoptReadOnly(t *testing.T) {
	f := setup(t)
	src, dst := f.src+"/base", f.home+"/base"
	put(t, f.config, `mappings=[{src="src",readonly=true}]`)
	f.sync(t, "", 0)
	check(t, os.Chmod(dst, 0644))
	put(t, dst, "local")
	check(t, os.Chmod(src, 0755))
	check(t, os.Remove(f.config))
	ledger := filepath.Join(f.home, stateDir, ledgerName)
	before := snapshot(t, ledger)
	f.invoke(t, "", 0, "adopt", "-n", f.home+"/base")
	checkFile(t, src, "fixed", 0755)
	got := f.invoke(t, "", 0, "adopt", "--json", dst)
	if !strings.Contains(got, `"action":"ADOPT"`) || !strings.Contains(got, "/src/base") {
		t.Fatal(got)
	}
	checkFile(t, src, "local", 0755)
	checkFile(t, dst, "local", 0644)
	check(t, os.Chmod(src, 0644))
	put(t, f.config, `mappings=[{src="src",readonly=true}]`)
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "restore", "--mode", "-n", dst)
	checkFile(t, dst, "local", 0644)
	f.invoke(t, "", 0, "restore", "--mode", dst)
	checkFile(t, dst, "local", 0444)
	if !reflect.DeepEqual(before, snapshot(t, ledger)) {
		t.Fatal("adopt or mode restore changed ledger")
	}
	f.invoke(t, "", 2, "diff")
	old, err := os.Stat(dst)
	check(t, err)
	if got := f.sync(t, "", 0); !strings.Contains(got, "FAST-FORWARD") {
		t.Fatal(got)
	}
	now, err := os.Stat(dst)
	check(t, err)
	if !os.SameFile(old, now) {
		t.Fatal("rewrote matching destination")
	}
	f.invoke(t, "", 0, "diff")
	check(t, os.Remove(dst))
	f.invoke(t, "", 0, "restore", f.home+"/base")
	checkFile(t, dst, "local", 0444)
}

func TestAdoptDivergence(t *testing.T) {
	f := setup(t)
	src, dst := f.src+"/base", f.home+"/base"
	f.sync(t, "", 0)
	put(t, src, "upstream")
	put(t, dst, "local")
	f.invoke(t, "", 1, "adopt", dst)
	checkFile(t, src, "upstream", 0644)
	f.invoke(t, "", 0, "adopt", "-f", dst)
	checkFile(t, src, "local", 0644)
	f.invoke(t, "", 2, "status")
	f.sync(t, "", 0)
	f.invoke(t, "", 0, "status")
}

func TestAdoptRequiresRealFiles(t *testing.T) {
	for _, side := range []string{"source", "destination"} {
		t.Run(side, func(t *testing.T) {
			f := setup(t)
			put(t, f.src+"/sub/x", "original")
			f.sync(t, "", 0)
			put(t, f.home+"/sub/x", "edit")
			path := f.src + "/sub/x"
			if side == "destination" {
				path = f.home + "/sub/x"
			}
			fail := func() { f.invoke(t, "", 1, "adopt", "--force", f.home+"/sub/x") }
			check(t, os.Remove(path))
			fail()
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("created missing file")
			}
			outside := t.TempDir()
			put(t, outside+"/x", "outside")
			check(t, os.Symlink(outside+"/x", path))
			fail()
			check(t, os.Remove(path))
			check(t, os.Mkdir(path, 0755))
			fail()
			check(t, os.RemoveAll(filepath.Dir(path)))
			check(t, os.Symlink(outside, filepath.Dir(path)))
			fail()
			checkFile(t, outside+"/x", "outside", 0644)
		})
	}
}

func TestRestoreContentOnly(t *testing.T) {
	f := setup(t)
	dst := f.home + "/base"
	f.sync(t, "", 0)
	put(t, dst, "local")
	check(t, os.Chmod(dst, 0755))
	ledger := filepath.Join(f.home, stateDir, ledgerName)
	before := snapshot(t, ledger)
	f.invoke(t, "", 0, "restore", "--content", "-n", dst)
	checkFile(t, dst, "local", 0755)
	f.invoke(t, "", 0, "restore", "--content", dst)
	checkFile(t, dst, "fixed", 0755)
	if !reflect.DeepEqual(before, snapshot(t, ledger)) {
		t.Fatal("partial restore wrote ledger")
	}
	f.sync(t, "", 2)
	f.invoke(t, "", 0, "restore", "--mode", dst)
	f.invoke(t, "", 0, "status")
	f.invoke(t, "", 1, "restore", "--mode", "--content", dst)
	check(t, os.Remove(dst))
	for _, flag := range []string{"--mode", "--content"} {
		f.invoke(t, "", 1, "restore", flag, dst)
	}
	check(t, os.Symlink(f.src+"/base", dst))
	for _, flag := range []string{"--mode", "--content"} {
		f.invoke(t, "", 1, "restore", flag, dst)
	}
}

func TestFastForwardUnmanaged(t *testing.T) {
	f := setup(t)
	put(t, f.home+"/base", "fixed")
	f.invoke(t, "", 1, "adopt", "--force", f.home+"/base")
	check(t, os.Chmod(f.home+"/base", 0600))
	f.sync(t, "", 2)
	check(t, os.Chmod(f.home+"/base", 0644))
	f.invoke(t, "", 0, "override", f.home+"/base") // no ownership yet, independent of source
	f.sync(t, "", 0)
	if f.owned(t)["base"] != file {
		t.Fatal("no ownership")
	}
	f.invoke(t, "", 0, "uninstall")
	if _, err := os.Stat(f.home + "/base"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
