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
	"sort"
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

// Source reports compare the selected mappings with the last deployment.
// An existing parent directory may never have been owned, so only file
// additions and changes to recorded paths can be inferred from the ledger.
func (t *tree) sourceReport() []*node {
	result := make([]*node, 0)
	for _, n := range t.nodes {
		switch {
		case n.Owned.Kind == missing && n.Desired.Kind != file:
			continue
		case n.Owned.Kind == missing:
			n.Action = "ADDED"
		case n.Desired.Kind == missing:
			n.Action = "REMOVED"
		case n.Desired.Kind != n.Owned.Kind:
			n.Action = "TYPE"
		case n.Desired != n.Owned:
			n.Action = "MODIFIED"
		default:
			n.Action = "KEEP"
		}
		result = append(result, n)
	}
	sort.Slice(result, func(i, j int) bool { return t.key(result[i].Path) < t.key(result[j].Path) })
	return result
}

type reportEntry struct {
	node
	Detail string `json:"detail,omitempty"`
	Diff   string `json:"diff,omitempty"`
}

func writeReport(home *os.File, plan []*node, request *planRequest, verbose, quiet, structured bool, out, diagnostic io.Writer) (int, error) {
	source := request.sourceDiff
	labels := out
	if request.command != "status" {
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
		current := n.Actual
		if source {
			current = n.Desired
		}
		switch n.Action {
		case "MODIFIED":
			e.Detail = differences(n.Owned, current)
			if source && n.Owned.Source != current.Source {
				e.Detail = strings.TrimSpace(e.Detail + "  source path changed")
			}
		case "TYPE":
			e.Detail = fmt.Sprintf("%s → %s", n.Owned.Kind, current.Kind)
		}
		if request.command != "status" && n.Action != "KEEP" && n.Action != "BLOCK" {
			if err := e.compare(home, current, source); errors.Is(err, errLargeDiff) {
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

// Both reports use the deployed snapshot as the old side. Read only
// the selected new side, even when the other side is unavailable.
func (e *reportEntry) compare(home *os.File, current object, source bool) error {
	if e.Owned.Digest == current.Digest || e.Action == "TYPE" {
		return nil
	}
	rel, err := filepath.Rel(home.Name(), e.Path)
	if err != nil {
		return err
	}
	oldName, newName := "/dev/null", "/dev/null"
	var old, data []byte
	if e.Owned.Kind == file {
		if !e.hasSnapshot {
			e.Detail = strings.TrimSpace(e.Detail + "  original contents unavailable")
			return nil
		}
		oldName = patchLabel("a/" + rel)
		old, err = storedContent(home.Name(), e.recordPath)
		if err != nil {
			return err
		}
		if fmt.Sprintf("sha256:%x", sha256.Sum256(old)) != e.Owned.Digest {
			return errors.New("ledger snapshot does not match digest")
		}
	}
	if current.Kind == file {
		newName = patchLabel("b/" + rel)
		if source {
			data, err = diffInput(unix.AT_FDCWD, current.Source, current)
		} else {
			fd, openErr := parentFD(home, e.Path)
			if openErr != nil {
				return openErr
			}
			defer unix.Close(fd)
			data, err = diffInput(fd, filepath.Base(e.Path), current)
		}
		if err != nil {
			return err
		}
	}
	for _, buf := range [][]byte{old, data} {
		if bytes.IndexByte(buf, 0) >= 0 || bytes.IndexByte(buf, 0x1b) >= 0 || !utf8.Valid(buf) {
			e.Detail = strings.TrimSpace(e.Detail + "  binary files differ")
			return nil
		}
	}
	// Drop the library's optional command preamble.
	_, body, _ := bytes.Cut(diff.Diff(oldName, old, newName, data), []byte("\n"))
	e.Diff = string(body)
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
