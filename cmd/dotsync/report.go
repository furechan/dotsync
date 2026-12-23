package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rogpeppe/go-internal/diff"
	"golang.org/x/sys/unix"
)

// Status needs neither source discovery nor write-access checks.
func (t *tree) status() ([]*node, error) {
	nodes, err := t.inspectNodes()
	if err != nil {
		return nil, err
	}
	result := nodes[:0]
	for _, n := range nodes {
		if n.Owned.Kind == missing {
			continue
		}
		switch {
		case n.Action == "BLOCK":
			// Preserve the reason inspection failed.
		case n.Actual.Kind == missing:
			n.Action = "MISSING"
		case n.Actual.Kind != n.Owned.Kind:
			n.Action = "TYPE"
		case n.Actual.Kind == file && differences(n.Owned, n.Actual) != "":
			n.Action = "MODIFIED"
		default:
			n.Action = "KEEP"
		}
		result = append(result, n)
	}
	return result, nil
}

type reportEntry struct {
	node
	Detail string `json:"detail,omitempty"`
	Diff   string `json:"diff,omitempty"`
}

func writeReport(home *os.File, plan []*node, command string, verbose, quiet, structured bool, out, diagnostic io.Writer) (int, error) {
	patch := command == "install" && !structured
	labels := out
	if patch {
		labels = diagnostic
	}
	code := 0
	entries := make([]reportEntry, 0)
	for _, n := range plan {
		if n.Action != "KEEP" {
			code = 2
		} else if !verbose && !structured {
			continue
		}
		if quiet {
			continue
		}
		e := reportEntry{node: *n}
		switch n.Action {
		case "MODIFIED":
			e.Detail = differences(n.Owned, n.Actual)
		case "TYPE":
			e.Detail = fmt.Sprintf("%s → %s", n.Owned.Kind, n.Actual.Kind)
		}
		if command != "status" && n.Action != "KEEP" && n.Action != "BLOCK" {
			if err := e.compare(home, command == "diff", patch); errors.Is(err, errLargeDiff) {
				e.Detail = strings.TrimSpace(e.Detail + "  " + err.Error())
			} else if err != nil {
				return 1, fmt.Errorf("%s: %w", n.Path, err)
			}
		}
		if structured {
			entries = append(entries, e)
			continue
		}
		line := fmt.Sprintf("%-9s %s", n.Action, n.Path)
		if patch && n.unresolved() {
			line = fmt.Sprintf("CONFLICT  %s (%s)", n.Path, n.Action)
		}
		if n.Override {
			line += "  OVERRIDE"
		}
		if n.Conflict != "" {
			line += "  " + n.Conflict
		}
		if e.Detail != "" {
			line += "  " + e.Detail
		}
		if _, err := fmt.Fprintln(labels, line); err != nil {
			return 1, err
		}
		if e.Diff != "" {
			if _, err := io.WriteString(out, e.Diff); err != nil {
				return 1, err
			}
		}
	}
	if structured {
		return code, json.NewEncoder(out).Encode(entries)
	}
	return code, nil
}

func (e *reportEntry) compare(home *os.File, local, patch bool) error {
	a, b := e.Actual, e.Desired
	if local {
		// Local diffs use the last deployment as the old side.
		b = e.Owned
		if b.Kind != file || (a.Kind != file && a.Kind != missing) {
			return nil
		}
	}
	if a.Kind != file && b.Kind != file {
		return nil
	}
	// A text patch cannot represent changes of object type.
	if patch && ((a.Kind != file && a.Kind != missing) || (b.Kind != file && b.Kind != missing)) {
		return nil
	}
	if !local && a.Kind == file && b.Kind == file && a.Mode != b.Mode {
		e.Detail = fmt.Sprintf("mode %04o → %04o", a.Mode, b.Mode)
	}
	if a.Digest == b.Digest {
		return nil
	}
	oldName, newName := "/dev/null", "/dev/null"
	var old, newData []byte
	var err error
	if a.Kind == file {
		oldName = e.Path
		fd, openErr := parentFD(home, e.Path)
		if openErr != nil {
			return openErr
		}
		defer unix.Close(fd)
		old, err = diffInput(fd, filepath.Base(e.Path), a)
		if err != nil {
			return err
		}
	}
	if local && e.hasSnapshot {
		newName = "deployed:" + e.Path
		newData, err = storedContent(home.Name(), e.recordPath)
		if err != nil {
			return err
		}
		if fmt.Sprintf("sha256:%x", sha256.Sum256(newData)) != b.Digest {
			return errors.New("ledger snapshot does not match digest")
		}
	} else if b.Kind == file {
		// Pre-v2 records can only use a verified original source.
		newName = b.Source
		newData, err = diffInput(unix.AT_FDCWD, b.Source, b)
		if local && err != nil && !errors.Is(err, errLargeDiff) {
			reason := "source unavailable"
			if errors.Is(err, errChanged) {
				reason = "source also changed"
				if a.Kind == file && bytes.Equal(old, newData) {
					reason = "source and local contents now match"
				}
			}
			e.Detail = strings.TrimSpace(e.Detail + "  " + reason + "; original contents unavailable")
			return nil
		}
		if err != nil {
			return err
		}
	}
	for _, data := range [][]byte{old, newData} {
		if bytes.IndexByte(data, 0) >= 0 || bytes.IndexByte(data, 0x1b) >= 0 || !utf8.Valid(data) {
			e.Detail = strings.TrimSpace(e.Detail + "  binary files differ")
			return nil
		}
	}
	if patch {
		rel, err := filepath.Rel(home.Name(), e.Path)
		if err != nil {
			return err
		}
		if a.Kind == file {
			oldName = patchLabel("a/" + rel)
		}
		if b.Kind == file {
			newName = patchLabel("b/" + rel)
		}
		// Drop the library's optional command preamble.
		_, body, _ := bytes.Cut(diff.Diff(oldName, old, newName, newData), []byte("\n"))
		e.Diff = string(body)
	} else if local {
		e.Diff = string(diff.Diff(newName, newData, oldName, old))
	} else {
		e.Diff = string(diff.Diff(oldName, old, newName, newData))
	}
	return nil
}

// Keep unusual filenames from introducing new headers. A tab separates
// filenames containing spaces from the optional unified diff timestamp.
func patchLabel(name string) string {
	if !strconv.CanBackquote(name) || strings.ContainsAny(name, "\t\\\"") {
		return strconv.Quote(name)
	}
	if strings.Contains(name, " ") {
		return name + "\t"
	}
	return name
}

const maxDiffSize = 2 << 20

var errChanged = errors.New("contents changed during diff")
var errLargeDiff = errors.New("content differs (over 2 MiB)")

// A file may have changed between hashing it and rendering its contents.
func diffInput(parent int, name string, expected object) ([]byte, error) {
	fd, err := unix.Openat(parent, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no longer a regular file", name)
	}
	if info.Size() > maxDiffSize {
		return nil, errLargeDiff
	}
	data, err := io.ReadAll(io.LimitReader(f, maxDiffSize+1))
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != expected.Digest {
		return data, fmt.Errorf("%s: %w", name, errChanged)
	}
	return data, nil
}
