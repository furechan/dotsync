package main

import "testing"

func TestMatrix(t *testing.T) {
	// Columns: missing, regular file, directory, symlink, special object.
	rows := []struct {
		want, owned kind
		actions     [5]string
	}{
		{missing, missing, [5]string{"IGNORE", "IGNORE", "IGNORE", "IGNORE", "IGNORE"}},
		{missing, file, [5]string{"FORGET", "DELETE", "!", "!", "!"}},
		{missing, dir, [5]string{"FORGET", "!", "DELETE", "!", "!"}},
		{file, missing, [5]string{"COPY", "FAST-FORWARD", "!", "!", "!"}},
		{file, file, [5]string{"COPY", "KEEP", "!", "!", "!"}},
		{file, dir, [5]string{"COPY", "FAST-FORWARD", "CONVERT", "!", "!"}},
		{dir, missing, [5]string{"CREATE", "!", "KEEP", "BLOCK", "!"}},
		{dir, file, [5]string{"CREATE", "CONVERT", "!", "BLOCK", "!"}},
		{dir, dir, [5]string{"CREATE", "!", "KEEP", "BLOCK", "!"}},
	}
	for _, row := range rows {
		for i, k := range []kind{missing, file, dir, link, other} {
			got := decide(object{Kind: row.want}, object{Kind: row.owned}, object{Kind: k}, true)
			action := got.Action
			if got.Conflict != "" && action != "BLOCK" {
				action = "!"
			}
			if action != row.actions[i] {
				t.Errorf("desired %q owned %q actual %q: %+v, want %s", row.want, row.owned, k, got, row.actions[i])
			}
		}
	}
}

func TestFileComparison(t *testing.T) {
	base := object{file, "a", "one", 0644}
	for _, tt := range []struct {
		digest string
		mode   uint32
	}{
		{"one", 0444}, {"two", 0644}, {"two", 0444},
	} {
		changed := object{file, "b", tt.digest, tt.mode}
		if d := decide(changed, base, base, false); d.Action != "REPLACE" || d.Conflict != "" {
			t.Error(d)
		}
		if d := decide(changed, base, changed, false); d.Action != "FAST-FORWARD" || d.Conflict != "" {
			t.Error(d)
		}
		for _, want := range []object{base, {}, {Kind: dir}} {
			if d := decide(want, base, changed, false); d.Conflict == "" {
				t.Errorf("missed local change %+v", changed)
			}
		}
	}
	moved := base
	moved.Source = "new"
	if d := decide(moved, base, base, false); d.Action != "KEEP" {
		t.Error(d)
	}
}
