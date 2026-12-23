package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// Open the leaf without following a link or blocking on a FIFO.
func regularAt(fd int, path string) (*os.File, error) {
	raw, err := unix.Openat(fd, filepath.Base(path), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	f := os.NewFile(uintptr(raw), path)
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("expected a regular file: %s", path)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func restoreMode(home *os.File, n *node, dry bool) error {
	fd, err := parentFD(home, n.Path)
	if err != nil {
		return fmt.Errorf("%s: %w", n.Path, err)
	}
	defer unix.Close(fd)
	f, err := regularAt(fd, n.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	var st unix.Stat_t
	if err = unix.Fstat(int(f.Fd()), &st); err != nil {
		return err
	}
	if uint32(st.Mode)&0777 == n.Owned.Mode {
		return nil
	}
	// chmod affects every name of a hard-linked inode.
	if st.Nlink != 1 {
		return fmt.Errorf("cannot safely chmod a hard-linked file: %s", n.Path)
	}
	if dry {
		return nil
	}
	return f.Chmod(os.FileMode(n.Owned.Mode))
}

func readRegular(fd int, path string) (object, []byte, error) {
	f, err := regularAt(fd, path)
	if err != nil {
		return object{}, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return object{}, nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return object{}, nil, err
	}
	return object{Kind: file, Mode: uint32(info.Mode().Perm()), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}, data, nil
}

// Adoption uses only the recorded source. Force relaxes the source digest
// check, never the path, type or concurrent-change checks.
func adopt(home *os.File, n *node, force, dry bool) (err error) {
	src := n.Owned.Source
	if filepath.Clean(src) != src {
		return fmt.Errorf("invalid source path %q", src)
	}
	root, err := os.Open("/")
	if err != nil {
		return err
	}
	defer root.Close()
	from, err := parentFD(home, n.Path)
	if err != nil {
		return fmt.Errorf("%s: %w", n.Path, err)
	}
	defer unix.Close(from)
	to, err := parentFD(root, src)
	if err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	defer unix.Close(to)
	actual, data, err := readRegular(from, n.Path)
	if err != nil {
		return err
	}
	source, _, err := readRegular(to, src)
	if err != nil {
		return err
	}
	if !force && source.Digest != n.Owned.Digest {
		return fmt.Errorf("%s: source content differs from the ledger; review before using adopt --force", src)
	}
	if dry || actual.Digest == source.Digest {
		return nil
	}

	// Stage beside the source so an atomic swap also works across mounts.
	tmp := ".dotsync-" + rand.Text()
	if err = stage(to, tmp, source, data); err != nil {
		return fmt.Errorf("stage %s: %w", src, err)
	}
	defer func() {
		if e := unix.Unlinkat(to, tmp, 0); e != nil {
			err = errors.Join(err, fmt.Errorf("remove %s: %w", filepath.Join(filepath.Dir(src), tmp), e))
		}
	}()
	if err = verify(from, filepath.Base(n.Path), actual); err != nil {
		return fmt.Errorf("%s: %w", n.Path, err)
	}
	if err = verify(to, filepath.Base(src), source); err != nil {
		return fmt.Errorf("source %s changed during adoption: %w", src, err)
	}
	if err = exchangeFiles(to, tmp, filepath.Base(src)); err != nil {
		return fmt.Errorf("replace existing source %s: %w", src, err)
	}
	return nil
}
