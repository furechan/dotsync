package main

import (
	"database/sql"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
	_ "modernc.org/sqlite"
)

const (
	stateDir   = ".local/state/dotsync"
	ledgerName = "ledger.db"
	legacyName = "state.db"
)

// Select one ledger under the home lock. Never open two independent sets
// of ownership records or rename a database away from its SQLite sidecars.
func findLedger(directory string, requireClosed bool) (string, error) {
	var found string
	for _, name := range []string{ledgerName, legacyName} {
		path := filepath.Join(directory, name)
		info, err := os.Lstat(path)
		absent := os.IsNotExist(err)
		if err != nil && !absent {
			return "", err
		}
		if !absent {
			if !info.Mode().IsRegular() {
				return "", fmt.Errorf("expected regular ledger: %s", path)
			}
			if found != "" {
				return "", fmt.Errorf("both %s and %s exist; resolve the duplicate ledgers before syncing", found, path)
			}
			found = path
		}
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			side, err := os.Lstat(path + suffix)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return "", err
			}
			if requireClosed || absent || !side.Mode().IsRegular() {
				return "", fmt.Errorf("cannot confirm closed ledger: %s", path+suffix)
			}
		}
	}
	return found, nil
}

// Previews use immutable mode to avoid creating sidecars. A writer may
// let SQLite recover a rollback journal left by an interrupted operation.
func (t *tree) load(dry bool) error {
	path := t.home
	for _, name := range strings.Split(stateDir, "/") {
		path = filepath.Join(path, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected real ledger directory: %s", path)
		}
	}
	path, err := findLedger(path, dry)
	if err != nil || path == "" {
		return err
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw"}
	if dry {
		uri.RawQuery = "mode=ro&immutable=1"
	}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != 1 {
		return fmt.Errorf("unsupported ledger version %d", version)
	}
	rows, err := db.Query("SELECT path,kind,source,digest,mode FROM objects ORDER BY path")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var dst string
		var obj object
		var source, digest sql.NullString
		var mode sql.NullInt64
		if err = rows.Scan(&dst, &obj.Kind, &source, &digest, &mode); err != nil {
			return err
		}
		switch obj.Kind {
		case file:
			hash, err := hex.DecodeString(strings.TrimPrefix(digest.String, "sha256:"))
			if !filepath.IsAbs(source.String) || !strings.HasPrefix(digest.String, "sha256:") || err != nil || len(hash) != 32 || !mode.Valid || mode.Int64 < 0 || mode.Int64 > 0777 {
				return fmt.Errorf("invalid file record for %q", dst)
			}
			obj.Source = source.String
			obj.Digest = strings.ToLower(digest.String)
			obj.Mode = uint32(mode.Int64)
		case dir:
			if source.Valid || digest.Valid || mode.Valid {
				return fmt.Errorf("invalid directory record for %q", dst)
			}
		default:
			return fmt.Errorf("invalid object kind %q", obj.Kind)
		}
		if err = t.add(dst, obj, false); err != nil {
			return err
		}
	}
	return rows.Err()
}

//go:embed ledger.sql
var schema string

// Lock the home before planning. Readers take shared locks and need no lock file.
func lockHome(home string, dry bool) (*os.File, error) {
	f, err := os.Open(home)
	if err != nil {
		return nil, err
	}
	mode := unix.LOCK_EX
	if dry {
		mode = unix.LOCK_SH
	}
	if err = unix.Flock(int(f.Fd()), mode|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("lock home %s: %w", home, err)
	}
	return f, nil
}

// Ledger infrastructure is outside the set of managed objects.
func openWriter(home string) (*sql.DB, error) {
	path := home
	for _, part := range strings.Split(stateDir, "/") {
		path = filepath.Join(path, part)
		if err := os.Mkdir(path, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("invalid ledger directory %s", path)
		}
	}
	// Planning has validated and closed the old database. Only a write
	// run may migrate it, after conflict resolution and SQLite recovery.
	existing, err := findLedger(path, true)
	if err != nil {
		return nil, err
	}
	path = filepath.Join(path, ledgerName)
	if existing != "" && existing != path {
		if err = os.Rename(existing, path); err != nil {
			return nil, fmt.Errorf("rename legacy ledger: %w", err)
		}
	}
	fresh := false
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		fresh = true
		if err = f.Close(); err != nil {
			return nil, err
		}
	} else if !os.IsExist(err) {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid ledger file %s", path)
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=synchronous(FULL)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if fresh {
		_, err = db.Exec("BEGIN;" + schema + "COMMIT;")
	} else {
		var version int
		err = db.QueryRow("PRAGMA user_version").Scan(&version)
		if err == nil && version != 1 {
			err = fmt.Errorf("unsupported ledger version %d", version)
		}
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Each statement commits independently, including the removal half of a conversion.
func record(db *sql.DB, n *node, obj object) error {
	path := n.recordPath
	if path == "" {
		path = n.Path
	}
	var err error
	switch obj.Kind {
	case missing:
		_, err = db.Exec("DELETE FROM objects WHERE path=?", path)
	case dir:
		_, err = db.Exec("INSERT OR REPLACE INTO objects(path,kind) VALUES(?, 'directory')", path)
	case file:
		_, err = db.Exec("INSERT OR REPLACE INTO objects(path,kind,source,digest,mode) VALUES(?,'file',?,?,?)", path, obj.Source, obj.Digest, obj.Mode)
	default:
		return fmt.Errorf("invalid ownership type %q", obj.Kind)
	}
	if err != nil {
		return fmt.Errorf("commit ownership: %w", err)
	}
	return nil
}
