package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type mapping struct {
	Src      string   `toml:"src"`
	Dest     string   `toml:"dest"`
	Tags     []string `toml:"tags"`
	Readonly bool     `toml:"readonly"`
}

type config struct {
	TagsFile *string   `toml:"tags_file"`
	Mappings []mapping `toml:"mappings"`
}

func (t *tree) discover(path string, request *planRequest) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cfg config
	if err = toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&cfg); err != nil {
		return err
	}
	selected := map[string]bool{}
	if cfg.TagsFile != nil {
		if request.tags != "" {
			return fmt.Errorf("--tags cannot be combined with tags_file")
		}
		name := *cfg.TagsFile
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("tags_file cannot be empty")
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(request.directory, name)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return fmt.Errorf("tags_file: %w", err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			tag, _, _ := strings.Cut(line, "#")
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if strings.ContainsAny(tag, ", \t") {
				return fmt.Errorf("%s:%d: expected one tag per line", name, i+1)
			}
			selected[tag] = false
		}
	} else if request.tags != "" {
		for _, tag := range strings.Split(request.tags, ",") {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				return fmt.Errorf("empty tag")
			}
			selected[tag] = false
		}
	}
	hasActive := false
	for _, m := range cfg.Mappings {
		if m.Src == "" {
			return fmt.Errorf("mapping requires src")
		}
		active := len(m.Tags) == 0
		for _, tag := range m.Tags {
			if strings.TrimSpace(tag) == "" || strings.ContainsAny(tag, ",# \t\r\n") {
				return fmt.Errorf("invalid mapping tag %q", tag)
			}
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
			m.Src = filepath.Join(request.directory, m.Src)
		}
		if !filepath.IsAbs(m.Dest) {
			m.Dest = filepath.Join(t.home, m.Dest)
		}
		if err = t.walk(m); err != nil {
			return err
		}
	}
	request.effectiveTags = make([]string, 0, len(selected))
	for tag, found := range selected {
		if !found {
			return fmt.Errorf("unknown tag %q", tag)
		}
		request.effectiveTags = append(request.effectiveTags, tag)
	}
	sort.Strings(request.effectiveTags)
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
