package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

var errStrict = errors.New("planning conflicts detected in strict mode")

// Resolve every choice before starting a write. A blocked parent or an
// unsupported type change cannot be fixed by approving a file replacement.
func resolve(plan []*node, strict, lazy, force bool, input io.Reader, diag io.Writer) error {
	conflicts := false
	for _, n := range plan {
		if n.Action == "BLOCK" || n.Action == "CONFLICT" {
			return errors.New("resolve blocking conflicts before syncing")
		}
		conflicts = conflicts || n.unresolved()
	}
	if strict && conflicts {
		return errStrict
	}
	reader := bufio.NewReader(input)
	for _, n := range plan {
		if !n.unresolved() || force {
			continue
		}
		if !lazy {
			fmt.Fprintf(diag, "%s %q (%s)? [y/N] ", n.Action, n.Path, n.Conflict)
			line, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("cannot read confirmation for %s: %w", n.Path, err)
			}
			switch strings.ToLower(strings.TrimSpace(line)) {
			case "y", "yes":
				continue
			case "n", "no", "":
			default:
				return fmt.Errorf("expected yes or no, cancelling sync")
			}
		}
		n.Result = "skipped"
	}
	// Directory cleanup is ordered deepest first, so child actions are final
	// before their parents. Check newly required removals before any writes.
	for _, n := range plan {
		if n.Action != "RELEASE" || len(n.pendingDeletes) == 0 {
			continue
		}
		remove := true
		for _, child := range n.pendingDeletes {
			if child.Action != "DELETE" || child.Result == "skipped" {
				remove = false
				break
			}
		}
		if remove {
			if err := checkAccess(filepath.Dir(n.Path), unix.W_OK|unix.X_OK, "write and search"); err != nil {
				return err
			}
			n.Action = "DELETE"
		}
	}
	return nil
}

// Reopen each parent without following links. Pin it for the entire
// operation so a path swap cannot redirect the write.
func parentFD(home *os.File, path string) (int, error) {
	rel, err := filepath.Rel(home.Name(), path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return -1, fmt.Errorf("outside home: %s", path)
	}
	fd, err := unix.Dup(int(home.Fd()))
	if err != nil {
		return -1, err
	}
	for _, part := range strings.Split(filepath.Dir(rel), "/") {
		next, err := unix.Openat(fd, part, unix.O_DIRECTORY|searchOnly|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(fd)
		if err != nil {
			return -1, err
		}
		fd = next
	}
	return fd, nil
}

func verify(fd int, name string, expected object) error {
	var stat unix.Stat_t
	err := unix.Fstatat(fd, name, &stat, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) && expected.Kind == missing {
		return nil
	}
	if err != nil {
		return err
	}
	changed := errors.New("destination changed after planning")
	switch stat.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		if expected.Kind == dir {
			return nil
		}
	case unix.S_IFLNK:
		if expected.Kind == link {
			buf := make([]byte, 4096)
			size, err := unix.Readlinkat(fd, name, buf)
			if err != nil {
				return err
			}
			if size < len(buf) && linkDigest(string(buf[:size])) == expected.Digest {
				return nil
			}
		}
	case unix.S_IFREG:
		if expected.Kind != file || uint32(stat.Mode)&0777 != expected.Mode {
			return changed
		}
		raw, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			return err
		}
		f := os.NewFile(uintptr(raw), name)
		defer f.Close()
		h := sha256.New()
		if _, err = io.Copy(h, f); err != nil {
			return err
		}
		if fmt.Sprintf("sha256:%x", h.Sum(nil)) == expected.Digest {
			return nil
		}
	}
	return changed
}

// The exclusive home lock and sequential execution let us reuse one
// staging name. Never sweep unrelated files or follow a stale link.
const pending = "pending"

func openStaging(home *os.File) (int, error) {
	parent, err := parentFD(home, filepath.Join(home.Name(), stateDir, "tmp"))
	if err != nil {
		return -1, err
	}
	defer unix.Close(parent)
	if err = unix.Mkdirat(parent, "tmp", 0700); err != nil && !errors.Is(err, unix.EEXIST) {
		return -1, err
	}
	fd, err := unix.Openat(parent, "tmp", unix.O_DIRECTORY|unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err == nil && (int(st.Uid) != os.Geteuid() || st.Mode&0777 != 0700) {
		err = errors.New("staging directory must belong to the current user and have mode 0700")
	}
	if err == nil {
		err = unix.Fstatat(fd, pending, &st, unix.AT_SYMLINK_NOFOLLOW)
		switch {
		case errors.Is(err, unix.ENOENT):
			err = nil
		case err == nil && st.Mode&unix.S_IFMT != unix.S_IFREG:
			err = errors.New("unexpected object at staging path")
		case err == nil:
			err = unix.Unlinkat(fd, pending, 0)
		}
	}
	if err != nil {
		unix.Close(fd)
		return -1, err
	}
	return fd, nil
}

// Check before removing an owned directory to make way for a file.
func sameDevice(staging, destination int) error {
	var a, b unix.Stat_t
	if err := unix.Fstat(staging, &a); err != nil {
		return err
	}
	if err := unix.Fstat(destination, &b); err != nil {
		return err
	}
	if a.Dev != b.Dev {
		return fmt.Errorf("staging and destination must share a filesystem: %w", unix.EXDEV)
	}
	return nil
}

// Use the same verified bytes for publication and the ledger snapshot.
func sourceBytes(want object) ([]byte, error) {
	src, err := os.OpenFile(want.Source, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("source is no longer a regular file")
	}
	data, err := io.ReadAll(src)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != want.Digest {
		return nil, errors.New("source changed after planning")
	}
	return data, nil
}

func stage(fd int, name string, want object, data []byte) error {
	raw, err := unix.Openat(fd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(raw), name)
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(os.FileMode(want.Mode))
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		unix.Unlinkat(fd, name, 0)
		return err
	}
	return nil
}

func apply(home *os.File, db *sql.DB, staging int, n *node) (err error) {
	// Only a skipped deletion relinquishes ownership. A skipped update
	// keeps the last deployed bytes and metadata as the comparison baseline.
	if n.Result == "skipped" && n.Desired.Kind != missing {
		return nil
	}
	if n.Result == "skipped" || n.Action == "FORGET" || n.Action == "RELEASE" {
		if n.Owned.Kind == missing {
			return nil
		}
		return record(db, n, object{}, nil)
	}
	if n.Action == "KEEP" && n.Desired.Source == n.Owned.Source && (n.Desired.Kind != file || n.hasSnapshot) {
		return nil
	}
	fd, err := parentFD(home, n.Path)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	name := filepath.Base(n.Path)
	needsStage := n.Desired.Kind == file && (n.Action == "COPY" || n.Action == "REPLACE" || n.Action == "CONVERT")
	if needsStage {
		if err = sameDevice(staging, fd); err != nil {
			return err
		}
	}
	var content []byte
	if n.Desired.Kind == file {
		if n.snapshot != nil {
			content = *n.snapshot
		} else {
			content, err = sourceBytes(n.Desired)
		}
		if err != nil {
			return err
		}
	}
	if needsStage {
		if err = stage(staging, pending, n.Desired, content); err != nil {
			return err
		}
		defer func() {
			// A successful rename has already consumed the staging name.
			if e := unix.Unlinkat(staging, pending, 0); e != nil && !errors.Is(e, unix.ENOENT) {
				err = errors.Join(err, fmt.Errorf("clean up staging file: %w", e))
			}
		}()
	}
	if err = verify(fd, name, n.Actual); err != nil {
		return err
	}
	if n.Action == "DELETE" || n.Action == "CONVERT" {
		flags := 0
		if n.Actual.Kind == dir {
			flags = unix.AT_REMOVEDIR
		}
		if err = unix.Unlinkat(fd, name, flags); err != nil {
			// An unrelated child may have appeared since the emptiness check.
			if n.Actual.Kind == dir && n.Action == "DELETE" && (errors.Is(err, unix.ENOTEMPTY) || errors.Is(err, unix.EEXIST)) {
				n.Action = "RELEASE"
				return record(db, n, object{}, nil)
			}
			return err
		}
		if err = record(db, n, object{}, nil); err != nil || n.Action == "DELETE" {
			return err
		}
	}
	switch n.Action {
	case "KEEP", "FAST-FORWARD":
	case "COPY", "REPLACE", "CONVERT", "CREATE":
		if n.Desired.Kind == dir {
			err = unix.Mkdirat(fd, name, 0777)
		} else if n.Action == "REPLACE" {
			err = unix.Renameat(staging, pending, fd, name)
		} else {
			// Link an already staged inode without clobbering a new arrival.
			err = unix.Linkat(staging, pending, fd, name, 0)
		}
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported action %s", n.Action)
	}
	if n.snapshot != nil {
		return nil
	} // Restore never changes the recorded baseline.
	return record(db, n, n.Desired, content)
}

func execute(home *os.File, plan []*node, request planRequest) (err error) {
	if len(plan) == 0 && request.command == "uninstall" && !request.bound && len(request.overrides) == 0 {
		return nil
	}
	db, err := openWriter(home.Name())
	if err != nil {
		return err
	}
	defer db.Close()
	staging, err := openStaging(home)
	if err != nil {
		return fmt.Errorf("open %s/tmp: %w", stateDir, err)
	}
	defer unix.Close(staging)
	if request.command == "install" && !request.bound {
		if err = bindHome(db, request); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				_, cleanupErr := db.Exec("DELETE FROM installation WHERE NOT EXISTS (SELECT 1 FROM objects)")
				err = errors.Join(err, cleanupErr)
			}
		}()
	}
	changed := false
	for _, n := range plan {
		if n.Action != "KEEP" || n.Desired.Source != n.Owned.Source {
			changed = true
		}
		// Bootstrapping the ledger may have created these two parents.
		if n.Action == "CREATE" && strings.HasPrefix(filepath.Join(home.Name(), stateDir), n.Path+"/") {
			n.Result = "unmanaged"
			continue
		}
		if err = apply(home, db, staging, n); err != nil {
			n.Result = "failed"
			n.Error = err.Error()
			return fmt.Errorf("%s: %w", n.Path, err)
		}
		if n.Result == "" {
			n.Result = "ok"
		}
	}
	return finishDeployment(db, request, changed)
}
