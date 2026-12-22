package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPrivateStaging(t *testing.T) {
	f := setup(t)
	f.sync(t, "", 0)
	tmp := filepath.Join(f.home, stateDir, "tmp")
	info, err := os.Lstat(tmp)
	check(t, err)
	if !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatal(info)
	}
	// Simulate an interruption after publication but before removing the extra name.
	path := filepath.Join(tmp, pending)
	check(t, os.Link(f.home+"/base", path))
	put(t, tmp+"/unrelated", "keep")
	put(t, f.home+"/.dotsync-local", "keep")
	preview(t, f.home, f.config, 0)
	if contents(t, path) != "fixed" {
		t.Fatal("preview disturbed pending file")
	}
	f.sync(t, "", 0)
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("pending link survived recovery")
	}
	if contents(t, f.home+"/base") != "fixed" || contents(t, tmp+"/unrelated") != "keep" || contents(t, f.home+"/.dotsync-local") != "keep" {
		t.Fatal("overbroad cleanup")
	}
	put(t, path, "partial")
	put(t, f.src+"/base", "updated")
	f.sync(t, "", 0)
	if contents(t, f.home+"/base") != "updated" {
		t.Fatal("replacement failed")
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("staged replacement remains")
	}
}

func TestUnsafeStaging(t *testing.T) {
	for _, kind := range []string{"linked directory", "linked file", "public"} {
		t.Run(kind, func(t *testing.T) {
			f := setup(t)
			tmp := filepath.Join(f.home, stateDir, "tmp")
			outside := t.TempDir()
			put(t, filepath.Join(outside, pending), "preserve")
			check(t, os.MkdirAll(filepath.Dir(tmp), 0700))
			switch kind {
			case "linked directory":
				check(t, os.Symlink(outside, tmp))
			case "linked file":
				check(t, os.Mkdir(tmp, 0700))
				check(t, os.Symlink(filepath.Join(outside, pending), filepath.Join(tmp, pending)))
			case "public":
				check(t, os.Mkdir(tmp, 0700))
				check(t, os.Chmod(tmp, 0755))
			}
			f.sync(t, "", 1, "--force")
			if contents(t, filepath.Join(outside, pending)) != "preserve" {
				t.Fatal("outside file changed")
			}
			if _, err := os.Stat(f.home + "/base"); !os.IsNotExist(err) {
				t.Fatal("unexpected deployment")
			}
		})
	}
}

func TestCrossDeviceConversion(t *testing.T) {
	f := setup(t)
	home, err := lockHome(f.home, false)
	check(t, err)
	defer home.Close()
	other, err := os.Open("/dev/shm")
	if err != nil {
		t.Skip("no shared memory filesystem")
	}
	defer other.Close()
	if sameDevice(int(other.Fd()), int(home.Fd())) == nil {
		t.Skip("need separate filesystems")
	}
	path := filepath.Join(f.home, "base")
	check(t, os.Mkdir(path, 0700))
	n := &node{Path: path, Actual: object{Kind: dir}, Desired: object{Kind: file, Source: f.src + "/base"}, decision: decision{Action: "CONVERT"}}
	if err = apply(home, nil, int(other.Fd()), n); !errors.Is(err, unix.EXDEV) {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	check(t, err)
	if !info.IsDir() {
		t.Fatal("conversion removed destination")
	}
}
