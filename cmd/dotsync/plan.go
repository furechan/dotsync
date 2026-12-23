package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/text/unicode/norm"
)

type node struct {
	Path    string `json:"path"`
	Desired object `json:"desired"`
	Owned   object `json:"owned"`
	Actual  object `json:"actual"`
	decision
	SourceChanged      *bool `json:"source_changed"`
	DestinationChanged *bool `json:"destination_changed"`
	parent             bool
	hasSnapshot        bool
	snapshot           *[]byte
	Override           bool    `json:"override,omitempty"`
	pendingDeletes     []*node // Child removals awaiting conflict resolution.
	recordPath         string  // Original spelling of the SQLite primary key.
	Result             string  `json:"result,omitempty"`
	Error              string  `json:"error,omitempty"`
}

type tree struct {
	home      string
	fold      bool
	nodes     map[string]*node
	protected []string
}

func (t *tree) key(path string) string {
	path = filepath.Clean(path)
	// APFS treats canonical Unicode spellings as equivalent even on
	// case-sensitive volumes. Keep stored paths in their original spelling.
	if runtime.GOOS == "darwin" || t.fold {
		path = norm.NFC.String(path)
	}
	if t.fold {
		return strings.ToLower(path)
	}
	return path
}

func (t *tree) entry(path string) *node {
	k := t.key(path)
	if t.nodes[k] == nil {
		t.nodes[k] = &node{Path: path}
	}
	return t.nodes[k]
}

// Intermediate directories are shared by siblings, even when unowned.
func (t *tree) add(path string, obj object, desired bool) error {
	rel, err := filepath.Rel(t.home, path)
	if err != nil || !filepath.IsAbs(path) || !filepath.IsLocal(rel) || rel == "." || filepath.Clean(path) != path {
		return fmt.Errorf("invalid destination %q under %s", path, t.home)
	}
	state := t.key(filepath.Join(t.home, stateDir))
	k := t.key(path)
	if k == state || strings.HasPrefix(k, state+"/") || (obj.Kind == file && strings.HasPrefix(state, k+"/")) {
		return fmt.Errorf("destination overlaps ledger: %s", path)
	}
	n := t.entry(path)
	if desired {
		if n.Desired.Kind == dir && obj.Kind == dir {
			return nil
		}
		if n.Desired.Kind != missing {
			return fmt.Errorf("duplicate destination %s from %s and %s", path, n.Desired.Source, obj.Source)
		}
		n.Desired = obj
	} else {
		if n.Owned.Kind != missing {
			return fmt.Errorf("duplicate ownership record: %s", path)
		}
		n.Owned = obj
		n.recordPath = path
	}
	for p := filepath.Dir(path); p != t.home; p = filepath.Dir(p) {
		parent := t.entry(p)
		parent.parent = true
		if desired {
			if parent.Desired.Kind == file {
				return fmt.Errorf("%s from %s blocks %s", p, parent.Desired.Source, obj.Source)
			}
			parent.Desired.Kind = dir
		}
	}
	return nil
}

func readFile(path string, info os.FileInfo) (object, error) {
	f, err := os.Open(path)
	if err != nil {
		return object{}, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return object{}, err
	}
	return object{Kind: file, Digest: fmt.Sprintf("sha256:%x", h.Sum(nil)), Mode: uint32(info.Mode().Perm())}, nil
}

func inspect(path string) (object, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return object{}, nil
	}
	if err != nil {
		return object{}, err
	}
	switch {
	case info.Mode().IsRegular():
		return readFile(path, info)
	case info.IsDir():
		return object{Kind: dir}, nil
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return object{}, err
		}
		return object{Kind: link, Digest: linkDigest(target)}, nil
	default:
		return object{Kind: other}, nil
	}
}

// Children have already been planned. An unrelated or retained entry
// rules out removal. Otherwise remember which decisions could change it.
func (t *tree) emptyAfterDeletes(parent *node) (bool, error) {
	children, err := os.ReadDir(parent.Path)
	if err != nil {
		return false, err
	}
	var pending []*node
	for _, child := range children {
		n := t.nodes[t.key(filepath.Join(parent.Path, child.Name()))]
		if n == nil {
			return false, nil
		}
		switch {
		case n.Action == "DELETE" && n.Conflict == "":
			continue
		case n.Action == "DELETE", n.Action == "RELEASE" && len(n.pendingDeletes) > 0:
			pending = append(pending, n)
		default:
			return false, nil
		}
	}
	parent.pendingDeletes = pending
	return len(pending) == 0, nil
}

// Ask the OS about effective access instead of inferring it from mode bits.
// The operation itself remains authoritative if permissions change later.
func checkAccess(path string, mode uint32, need string) error {
	if err := unix.Faccessat(unix.AT_FDCWD, path, mode, unix.AT_EACCESS); err != nil {
		return fmt.Errorf("%s requires %s access: %w", path, need, err)
	}
	return nil
}

func denied(err error) bool {
	return errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EROFS)
}

// Only changes to a directory's entries require write access. A missing
// parent has its own CREATE action checked against the nearest existing one.
func (t *tree) checkParent(n *node) error {
	switch n.Action {
	case "CREATE", "COPY", "REPLACE", "CONVERT", "DELETE":
	default:
		return nil
	}
	parent := filepath.Dir(n.Path)
	if p := t.nodes[t.key(parent)]; p != nil && p.Actual.Kind != dir {
		return nil
	}
	return checkAccess(parent, unix.W_OK|unix.X_OK, "write and search")
}

func (t *tree) inspectNodes() ([]*node, error) {
	nodes := make([]*node, 0, len(t.nodes))
	for _, n := range t.nodes {
		nodes = append(nodes, n)
	}
	// Sorted keys put every prefix before its descendants.
	sort.Slice(nodes, func(i, j int) bool { return t.key(nodes[i].Path) < t.key(nodes[j].Path) })
	for _, n := range nodes {
		parent := t.nodes[t.key(filepath.Dir(n.Path))]
		if parent != nil && parent.Action == "BLOCK" {
			n.decision = block("parent", "cannot inspect through "+parent.Path)
			continue
		}
		if parent != nil && parent.Actual.Kind != dir {
			continue
		}
		actual, err := inspect(n.Path)
		if err != nil {
			return nil, err
		}
		n.Actual = actual
		if n.parent && actual.Kind == link {
			n.decision = block("symlink_parent", "symlink blocks parent directory")
			continue
		}
		if n.parent && actual.Kind == dir {
			if err := checkAccess(n.Path, unix.X_OK, "search"); err != nil {
				if !denied(err) {
					return nil, err
				}
				n.decision = block("access", err.Error())
			}
		}
	}
	return nodes, nil
}

// Compare canonical roots without following destination links. Parent
// symlinks below home are rejected separately during inspection.
func (t tree) checkSources(filesystemFold bool) error {
	// A case-sensitive planning override cannot disable filesystem protections.
	t.fold = t.fold || filesystemFold
	if len(t.protected) == 0 {
		return nil
	}
	home, err := filepath.EvalSymlinks(t.home)
	if err != nil {
		return err
	}
	for _, source := range t.protected {
		root := t.key(source)
		inside := func(path string) bool {
			k := t.key(path)
			return k == root || strings.HasPrefix(k, root+"/") || root == "/"
		}
		if inside(filepath.Join(home, stateDir)) {
			return fmt.Errorf("ledger overlaps source directory %s", source)
		}
		for _, n := range t.nodes {
			rel, err := filepath.Rel(t.home, n.Path)
			if err != nil {
				return err
			}
			if inside(filepath.Join(home, rel)) {
				return fmt.Errorf("destination %s overlaps source directory %s", n.Path, source)
			}
		}
	}
	return nil
}

func (t *tree) plan() ([]*node, error) {
	nodes, err := t.inspectNodes()
	if err != nil {
		return nil, err
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		if n.Action == "BLOCK" {
			continue
		}
		empty := false
		if n.Owned.Kind == dir && n.Actual.Kind == dir && n.Desired.Kind != dir {
			var err error
			empty, err = t.emptyAfterDeletes(n)
			if denied(err) {
				n.decision = block("access", "cannot list directory: "+err.Error())
				continue
			}
			if err != nil {
				return nil, err
			}
		}
		n.decision = decide(n.Desired, n.Owned, n.Actual, empty)
		if err := t.checkParent(n); err != nil {
			if !denied(err) {
				return nil, err
			}
			n.decision = decision{Action: "BLOCK", Conflict: err.Error(), Conflicts: append(n.Conflicts, "access")}
		}
	}
	// A child below a conflicting parent cannot be deployed independently.
	plan := make([]*node, 0, len(nodes))
	var cleanup []*node
	for _, n := range nodes {
		p := t.nodes[t.key(filepath.Dir(n.Path))]
		if p != nil && p.Conflict != "" && p.Actual.Kind != dir {
			n.decision = block("parent", "parent conflict at "+p.Path)
		}
		if n.Action == "IGNORE" {
			continue
		}
		if n.Actual.Kind == dir && n.Desired.Kind != dir {
			cleanup = append(cleanup, n)
		} else {
			plan = append(plan, n)
		}
	}
	for i := len(cleanup) - 1; i >= 0; i-- {
		plan = append(plan, cleanup[i])
	}
	return plan, nil
}
