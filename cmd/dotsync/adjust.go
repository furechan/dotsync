package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

type approval struct {
	Path        string `json:"path"`
	Action      string `json:"action"`
	Source      string `json:"source,omitempty"`
	Fingerprint string `json:"-"`
}

func linkDigest(target string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(target))) }

func (n *node) unresolved() bool { return n.Conflict != "" && !n.Override }

func (n *node) overridable() bool {
	return n.Conflict != "" && (n.Action == "REPLACE" || n.Action == "DELETE")
}

// Only the destination and its ledger entry are known at approval time.
// Install decides whether the conflict calls for replacement or deletion.
func review(n *node) approval {
	data, _ := json.Marshal([2]object{n.Owned, n.Actual})
	path := n.Path
	if n.recordPath != "" {
		path = n.recordPath
	}
	return approval{Path: path, Action: "OVERRIDE", Fingerprint: fmt.Sprintf("%x", sha256.Sum256(data))}
}

// Inspect only this path and its parents, including before the first install.
func (t *tree) approve(path string, dry bool) ([]approval, error) {
	single := tree{home: t.home, fold: t.fold, nodes: map[string]*node{}}
	if err := single.add(path, object{Kind: file}, true); err != nil {
		return nil, err
	}
	if _, err := single.inspectNodes(); err != nil {
		return nil, err
	}
	n := single.entry(path)
	if n.Action == "BLOCK" {
		return nil, fmt.Errorf("%s: %s", path, n.Conflict)
	}
	if n.Actual.Kind != file && n.Actual.Kind != link {
		return nil, fmt.Errorf("expected an existing file or symlink: %s", path)
	}
	if old := t.nodes[t.key(path)]; old != nil {
		n.Owned = old.Owned
		n.recordPath = old.recordPath
	}
	if n.Owned.Kind == file && n.Actual.Kind == file && len(fileChanges(n.Owned, n.Actual)) == 0 {
		return nil, fmt.Errorf("destination matches ledger: %s", path)
	}
	a := review(n)
	if !dry {
		db, err := openWriter(t.home)
		if err != nil {
			return nil, err
		}
		defer db.Close()
		if _, err = db.Exec("INSERT OR REPLACE INTO overrides(path,fingerprint) VALUES(?,?)", a.Path, a.Fingerprint); err != nil {
			return nil, err
		}
	}
	return []approval{a}, nil
}

func readOverrides(db *sql.DB) ([]approval, error) {
	rows, err := db.Query("SELECT path,fingerprint FROM overrides ORDER BY path")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []approval
	for rows.Next() {
		a := approval{Action: "OVERRIDE"}
		if err := rows.Scan(&a.Path, &a.Fingerprint); err != nil {
			return nil, err
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

func matchOverrides(plan []*node, r *planRequest) {
	if len(r.overrides) == 0 {
		return
	}
	byPath := map[string]approval{}
	for _, a := range r.overrides {
		byPath[a.Path] = a
	}
	for _, n := range plan {
		if n.overridable() {
			current := review(n)
			n.Override = byPath[current.Path] == current
		}
	}
}

func writeAdjustments(out io.Writer, items []approval, structured, preview bool) error {
	if structured {
		if items == nil {
			items = []approval{}
		}
		return json.NewEncoder(out).Encode(items)
	}
	for _, a := range items {
		prefix := ""
		if preview {
			prefix = "Preview  "
		}
		dest := a.Path
		if a.Source != "" {
			dest += " → " + a.Source
		}
		fmt.Fprintf(out, "%s%-9s %s\n", prefix, a.Action, dest)
	}
	return nil
}

func adjustPath(home *os.File, r planRequest, path string, fold, dry bool) ([]approval, error) {
	t := tree{home: home.Name(), fold: fold, nodes: map[string]*node{}}
	if r.command != "list" {
		if strings.HasSuffix(path, "/") || filepath.Base(path) == "." || filepath.Base(path) == ".." {
			return nil, fmt.Errorf("expected a file path: %s", path)
		}
		var err error
		path, err = filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(t.home, path)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("expected a file under %s: %s", t.home, path)
		}
	}
	if err := t.load(dry, &r); err != nil {
		return nil, err
	}
	if r.command == "override" {
		return t.approve(path, dry)
	}
	if r.command == "list" {
		return r.overrides, nil
	}
	action := strings.ToUpper(r.command)
	var plan []*node
	if r.command == "clear" {
		found := false
		for _, a := range r.overrides {
			if t.key(a.Path) == t.key(path) {
				path = a.Path
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("no pending override for %s", path)
		}
	} else {
		n := t.nodes[t.key(path)]
		if n == nil || n.Owned.Kind != file {
			return nil, fmt.Errorf("not a managed file: %s", path)
		}
		path = n.recordPath
		if r.command == "adopt" {
			if err := adopt(home, n, r.force, dry); err != nil {
				return nil, err
			}
			return []approval{{Path: path, Action: "ADOPT", Source: n.Owned.Source}}, nil
		}
		if r.modeOnly {
			if err := t.checkSources(r.filesystemFold); err != nil {
				return nil, err
			}
			if err := restoreMode(home, n, dry); err != nil {
				return nil, err
			}
			return []approval{{Path: path, Action: "RESTORE-MODE"}}, nil
		}
		if r.command == "restore" {
			var err error
			plan, err = t.restorePlan(n, r.filesystemFold, r.contentOnly)
			if err != nil {
				return nil, err
			}
		}
	}
	if r.contentOnly {
		action = "RESTORE-CONTENT"
	}
	if !dry {
		if err := applyAdjustment(home, path, action, plan); err != nil {
			return nil, err
		}
	}
	return []approval{{Path: path, Action: action}}, nil
}

func applyAdjustment(home *os.File, path, action string, plan []*node) error {
	var db *sql.DB
	var err error
	if action != "RESTORE-CONTENT" {
		db, err = openWriter(home.Name())
		if err != nil {
			return err
		}
		defer db.Close()
	}
	switch action {
	case "FORGET":
		_, err = db.Exec("DELETE FROM objects WHERE path=?", path)
	case "RESTORE", "RESTORE-CONTENT":
		staging, e := openStaging(home)
		if e != nil {
			return e
		}
		defer unix.Close(staging)
		for _, n := range plan {
			if e = apply(home, db, staging, n); e != nil {
				return fmt.Errorf("%s: %w", n.Path, e)
			}
		}
		if action == "RESTORE-CONTENT" {
			return nil
		}
		fallthrough
	case "CLEAR":
		_, err = db.Exec("DELETE FROM overrides WHERE path=?", path)
	}
	return err
}

// Plan just the requested file and its parents. No other ledger entry
// should become obsolete because it is absent from this operation.
func (t *tree) restorePlan(n *node, filesystemFold, contentOnly bool) ([]*node, error) {
	if !n.hasSnapshot {
		return nil, fmt.Errorf("no deployed snapshot for %s", n.Path)
	}
	single := tree{home: t.home, fold: t.fold, protected: t.protected, nodes: map[string]*node{}}
	if err := single.add(n.Path, n.Owned, false); err != nil {
		return nil, err
	}
	if err := single.add(n.Path, n.Owned, true); err != nil {
		return nil, err
	}
	if err := single.checkSources(filesystemFold); err != nil {
		return nil, err
	}
	target := single.entry(n.Path)
	data, err := readSnapshot(t.home, n.recordPath, 0)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("sha256:%x", sha256.Sum256(data)) != n.Owned.Digest {
		return nil, fmt.Errorf("%s: ledger snapshot does not match digest", n.Path)
	}
	target.snapshot = &data
	target.hasSnapshot = true
	plan, err := single.plan()
	if err != nil {
		return nil, err
	}
	for _, item := range plan {
		if item.Conflict != "" && (item != target || item.Action != "REPLACE") {
			return nil, fmt.Errorf("%s: %s", item.Path, item.Conflict)
		}
	}
	if contentOnly {
		if target.Actual.Kind != file {
			return nil, fmt.Errorf("%s: --content requires an existing regular file", n.Path)
		}
		target.Desired.Mode = target.Actual.Mode
		if target.Actual.Digest == target.Owned.Digest {
			target.Action = "KEEP"
		}
	}
	return plan, nil
}
