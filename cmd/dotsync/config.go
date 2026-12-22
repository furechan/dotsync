package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type mapping struct {
	Src      string   `json:"src"`
	Dest     string   `json:"dest"`
	Tags     []string `json:"tags"`
	Readonly bool     `json:"readonly"`
}

func (t *tree) discover(config, tags string) error {
	data, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	var mappings []mapping
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&mappings); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("unexpected data after configuration")
	}
	selected := map[string]bool{}
	if tags != "" {
		for _, tag := range strings.Split(tags, ",") {
			if strings.TrimSpace(tag) == "" {
				return fmt.Errorf("empty tag")
			}
			selected[tag] = false
		}
	}
	hasActive := false
	for _, m := range mappings {
		if m.Src == "" {
			return fmt.Errorf("mapping requires src")
		}
		active := len(m.Tags) == 0
		for _, tag := range m.Tags {
			if _, ok := selected[tag]; ok {
				active = true
				selected[tag] = true
			}
		}
		if !active {
			continue
		}
		hasActive = true
		if !filepath.IsAbs(m.Src) {
			m.Src = filepath.Join(filepath.Dir(config), m.Src)
		}
		if !filepath.IsAbs(m.Dest) {
			m.Dest = filepath.Join(t.home, m.Dest)
		}
		if err = t.walk(m); err != nil {
			return err
		}
	}
	for tag, found := range selected {
		if !found {
			return fmt.Errorf("unknown tag %q", tag)
		}
	}
	if !hasActive {
		return fmt.Errorf("no active mappings")
	}
	return nil
}

func (t *tree) walk(m mapping) error {
	return filepath.WalkDir(m.Src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			// The mapping itself requires its destination even without files.
			// Other directories are inferred from their managed descendants.
			if path == m.Src && filepath.Clean(m.Dest) != t.home {
				return t.add(filepath.Clean(m.Dest), object{Kind: dir}, true)
			}
			return nil
		}
		if path == m.Src {
			return fmt.Errorf("expected a real source directory: %s", path)
		}
		if !e.Type().IsRegular() {
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		obj, err := readFile(path, info)
		if err != nil {
			return err
		}
		obj.Source = path
		if m.Readonly {
			obj.Mode &^= 0222
		}
		rel, err := filepath.Rel(m.Src, path)
		if err != nil {
			return err
		}
		return t.add(filepath.Join(m.Dest, rel), obj, true)
	})
}
