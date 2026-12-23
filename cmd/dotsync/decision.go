package main

import (
	"fmt"
	"slices"
	"strings"
)

type kind string

const (
	missing kind = ""
	file    kind = "file"
	dir     kind = "directory"
	link    kind = "symlink"
	other   kind = "other"
)

type object struct {
	Kind   kind   `json:"kind"`
	Source string `json:"source,omitempty"`
	Digest string `json:"digest,omitempty"`
	Mode   uint32 `json:"mode"`
}

type decision struct {
	Action    string   `json:"action"`
	Conflict  string   `json:"conflict,omitempty"`
	Conflicts []string `json:"conflicts"`
}

func block(code, reason string) decision {
	return decision{Action: "BLOCK", Conflict: reason, Conflicts: []string{code}}
}

func fileChanges(expected, actual object) []string {
	var changes []string
	if expected.Digest != actual.Digest {
		changes = append(changes, "content")
	}
	if expected.Mode != actual.Mode {
		changes = append(changes, "mode")
	}
	return changes
}

func differences(expected, actual object) string {
	return describeChanges(fileChanges(expected, actual), expected, actual)
}

func describeChanges(codes []string, expected, actual object) string {
	var changes []string
	for _, code := range codes {
		switch code {
		case "content":
			changes = append(changes, "content changed")
		case "mode":
			changes = append(changes, fmt.Sprintf("mode changed from %04o to %04o", expected.Mode, actual.Mode))
		}
	}
	return strings.Join(changes, ", ")
}

// Decide the proposed action before asking for conflict resolution.
// Directory emptiness accounts for child removals in the same plan.
func decide(want, owned, actual object, empty bool) decision {
	if want.Kind == missing && owned.Kind == missing {
		return decision{Action: "IGNORE"}
	}
	if actual.Kind == missing {
		switch want.Kind {
		case dir:
			return decision{Action: "CREATE"}
		case file:
			return decision{Action: "COPY"}
		default:
			return decision{Action: "FORGET"}
		}
	}
	if want.Kind == dir && actual.Kind == link {
		return block("symlink_parent", "symlink in parent path")
	}
	if want.Kind == dir && actual.Kind == dir && owned.Kind == missing {
		return decision{Action: "KEEP"}
	}
	var conflict string
	var codes []string
	switch {
	case owned.Kind == missing:
		codes = []string{"unmanaged"}
		conflict = "unmanaged " + string(actual.Kind)
	case owned.Kind != actual.Kind:
		codes = []string{"type"}
		conflict = fmt.Sprintf("expected %s, found %s", owned.Kind, actual.Kind)
	case actual.Kind == file:
		codes = fileChanges(owned, actual)
		conflict = describeChanges(codes, owned, actual)
	}
	if conflict != "" {
		if actual.Kind == file && want.Kind == file && len(fileChanges(want, actual)) == 0 {
			return decision{Action: "FAST-FORWARD"}
		}
		if actual.Kind == dir || actual.Kind == other || want.Kind == dir {
			return decision{Action: "CONFLICT", Conflict: conflict, Conflicts: codes}
		}
		if want.Kind == missing {
			return decision{Action: "DELETE", Conflict: conflict, Conflicts: codes}
		}
		return decision{Action: "REPLACE", Conflict: conflict, Conflicts: codes}
	}
	if actual.Kind == dir && want.Kind != dir && !empty {
		if want.Kind == missing {
			return decision{Action: "RELEASE"}
		}
		return block("nonempty_directory", "directory would remain nonempty")
	}
	switch {
	case want.Kind == missing:
		return decision{Action: "DELETE"}
	case want.Kind != actual.Kind:
		return decision{Action: "CONVERT"}
	case want.Kind == file && len(fileChanges(want, actual)) != 0:
		return decision{Action: "REPLACE"}
	default:
		return decision{Action: "KEEP"}
	}
}

// Compare both sides to the last deployment before resolution changes the
// plan. A missing baseline or unobserved side is unknown, never unchanged.
func classifyPlan(plan []*node, request *planRequest) {
	for _, n := range plan {
		if n.Conflicts == nil {
			n.Conflicts = []string{}
		}
		if n.Owned.Kind == missing {
			continue
		}
		if request.command == "install" {
			changed := n.Desired != n.Owned
			n.SourceChanged = &changed
		}
		if request.sourceDiff || slices.Contains(n.Conflicts, "parent") {
			continue
		}
		changed := n.Owned.Kind != n.Actual.Kind || n.Owned.Kind == file && len(fileChanges(n.Owned, n.Actual)) > 0
		n.DestinationChanged = &changed
	}
}
