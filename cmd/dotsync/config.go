package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
)

type mapping struct {
	Src      string   `toml:"src"`
	Dest     string   `toml:"dest"`
	Tags     []string `toml:"tags"`
	Include  []string `toml:"include"`
	Readonly bool     `toml:"readonly"`
}

type config struct {
	Exclude  []string  `toml:"exclude"`
	TagsFile *string   `toml:"tags_file"`
	Mappings []mapping `toml:"mappings"`
}

func validatePatterns(field string, patterns []string) error {
	for _, pattern := range patterns {
		if _, err := filepath.Match(pattern, ""); err != nil || pattern == "" || filepath.IsAbs(pattern) {
			return fmt.Errorf("invalid %s pattern %q", field, pattern)
		}
	}
	return nil
}

func matchesAny(patterns []string, name, rel string) bool {
	for _, pattern := range patterns {
		candidate := name
		if strings.Contains(pattern, "/") {
			candidate = rel
		}
		if match, _ := filepath.Match(pattern, candidate); match {
			return true
		}
	}
	return false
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
	if err := validatePatterns("exclude", cfg.Exclude); err != nil {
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
		for _, tag := range strings.Fields(string(data)) {
			if strings.Contains(tag, "#") {
				return fmt.Errorf("%s: comments are unsupported, remove # and any comment text", name)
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
		if m.Include != nil && len(m.Include) == 0 {
			return fmt.Errorf("mapping %q: include must contain at least one pattern", m.Src)
		}
		if err := validatePatterns("include", m.Include); err != nil {
			return fmt.Errorf("mapping %q: %w", m.Src, err)
		}
		active := len(m.Tags) == 0
		for _, tag := range m.Tags {
			if tag == "" || strings.ContainsAny(tag, ",#") || strings.ContainsFunc(tag, unicode.IsSpace) {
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
		wildcard := filepath.Base(m.Src) == "*"
		if wildcard {
			m.Src = filepath.Dir(m.Src)
		}
		source, err := filepath.EvalSymlinks(m.Src)
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(request.directory, source); err != nil || !filepath.IsLocal(rel) {
			t.protected = append(t.protected, source)
		}
		if wildcard {
			err = t.walkPackages(m, cfg.Exclude)
		} else {
			err = t.walk(m, cfg.Exclude)
		}
		if err != nil {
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

// A terminal * maps each package's contents directly into the same destination.
func (t *tree) walkPackages(m mapping, exclude []string) error {
	info, err := os.Lstat(m.Src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected a real source directory: %s", m.Src)
	}
	entries, err := os.ReadDir(m.Src)
	if err != nil {
		return err
	}
	found := false
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		found = true
		child := m
		child.Src = filepath.Join(m.Src, entry.Name())
		if err := t.walk(child, exclude); err != nil {
			return err
		}
	}
	if !found {
		return fmt.Errorf("no package directories matched %s", filepath.Join(m.Src, "*"))
	}
	return nil
}

func (t *tree) walk(m mapping, exclude []string) error {
	return filepath.WalkDir(m.Src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(m.Src, path)
		if err != nil {
			return err
		}
		if path != m.Src && matchesAny(exclude, e.Name(), rel) {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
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
		if m.Include != nil && !matchesAny(m.Include, e.Name(), rel) {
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
		return t.add(filepath.Join(m.Dest, rel), obj, true)
	})
}
