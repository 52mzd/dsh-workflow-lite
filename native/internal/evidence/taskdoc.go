//go:build windows || (darwin && !ios) || (linux && !android)

package evidence

import (
	"path/filepath"
	"strings"
)

// A successful "task doc --set --stdin" has the same meaning for the
// workflow as a write to the named task document. Keep only its destination,
// including when the contents arrived via a pipe or a here-document.
func (s *commandScope) taskDocWrite(args []string) string {
	if len(args) < 6 || args[0] != "task" || args[1] != "doc" {
		return ""
	}
	var set, stdin bool
	var fields []string
	for i := 2; i < len(args); i++ {
		switch args[i] {
		case "--set":
			set = true
		case "--stdin":
			stdin = true
		case "--json":
		case "--repo":
			i++
			if i == len(args) || !s.local(args[i]) {
				return ""
			}
		default:
			if repo, ok := strings.CutPrefix(args[i], "--repo="); ok {
				if !s.local(repo) {
					return ""
				}
				continue
			}
			if strings.HasPrefix(args[i], "-") || args[i] == "" {
				return ""
			}
			fields = append(fields, args[i])
		}
	}
	if !set || !stdin || len(fields) != 2 {
		return ""
	}
	doc := strings.ToLower(fields[1])
	switch doc {
	case "prd", "design", "implement":
	default:
		return ""
	}
	ref := reference(s.root, filepath.Clean(fields[0]))
	if name, ok := strings.CutPrefix(ref, ".specrune/tasks/"); !ok || !taskArg.MatchString(name) {
		return ""
	}
	return "tee '" + ref + "/" + doc + ".md'"
}
