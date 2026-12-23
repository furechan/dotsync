package main

import (
	"fmt"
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
	Action   string `json:"action"`
	Conflict string `json:"conflict,omitempty"`
}

func differences(expected, actual object) string {
	var changes []string
	if expected.Digest != actual.Digest {
		changes = append(changes, "content changed")
	}
	if expected.Mode != actual.Mode {
		changes = append(changes, fmt.Sprintf("mode changed from %04o to %04o", expected.Mode, actual.Mode))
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
		return decision{"BLOCK", "symlink in parent path"}
	}
	if want.Kind == dir && actual.Kind == dir && owned.Kind == missing {
		return decision{Action: "KEEP"}
	}
	var conflict string
	switch {
	case owned.Kind == missing:
		conflict = "unmanaged " + string(actual.Kind)
	case owned.Kind != actual.Kind:
		conflict = fmt.Sprintf("expected %s, found %s", owned.Kind, actual.Kind)
	case actual.Kind == file:
		conflict = differences(owned, actual)
	}
	if conflict != "" {
		if actual.Kind == file && want.Kind == file && differences(want, actual) == "" {
			return decision{Action: "FAST-FORWARD"}
		}
		if actual.Kind == dir || actual.Kind == other || want.Kind == dir {
			return decision{"CONFLICT", conflict}
		}
		if want.Kind == missing {
			return decision{"DELETE", conflict}
		}
		return decision{"REPLACE", conflict}
	}
	if actual.Kind == dir && want.Kind != dir && !empty {
		if want.Kind == missing {
			return decision{Action: "RELEASE"}
		}
		return decision{"BLOCK", "directory would remain nonempty"}
	}
	switch {
	case want.Kind == missing:
		return decision{Action: "DELETE"}
	case want.Kind != actual.Kind:
		return decision{Action: "CONVERT"}
	case want.Kind == file && differences(want, actual) != "":
		return decision{Action: "REPLACE"}
	default:
		return decision{Action: "KEEP"}
	}
}
