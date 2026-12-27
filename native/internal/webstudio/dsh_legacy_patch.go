//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

type dshLegacyPatch struct {
	Clean       []byte
	Entries     int
	Host, Panel bool
}

const (
	dshManagedStart     = "# --- specrune managed（删除下面这条 insert 即可卸载）---"
	dshManagedEnd       = "# --- end specrune managed ---"
	dshLegacyEntryCount = 5
)

var (
	errDSHLegacyPatch = errors.New("cordis.patch.yml 中的 SpecRune 注入与旧版模板不符，请手动核对标记和插件配置后再试。")
	errDSHPatchFormat = errors.New("无法安全解析 cordis.patch.yml，请检查 YAML 格式、重复字段和锚点后再试。")
)

// The old installer placed five entries in one insert. Its markers delimit
// where to look, not what to delete: users can add patches and entries there.
func inspectDSHLegacyPatch(raw []byte) (dshLegacyPatch, error) {
	plain := bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	root, err := parseDSHPatch(plain)
	if err != nil {
		return dshLegacyPatch{}, err
	}
	lines := bytes.SplitAfter(plain, []byte{'\n'})
	start, end := 0, 0
	for i, line := range lines {
		switch string(bytes.TrimSpace(line)) {
		case dshManagedStart:
			if start != 0 {
				return dshLegacyPatch{}, errDSHLegacyPatch
			}
			start = i + 1
		case dshManagedEnd:
			if end != 0 || start == 0 {
				return dshLegacyPatch{}, errDSHLegacyPatch
			}
			end = i + 1
		}
	}
	if start != 0 && end == 0 {
		return dshLegacyPatch{}, errDSHLegacyPatch
	}

	remove, err := planDSHPatchRows(root, start, end)
	if err != nil {
		return dshLegacyPatch{}, err
	}
	if len(remove) == 0 {
		return dshLegacyPatch{Clean: raw}, nil
	}

	// Splice the original bytes, including mixed line endings and comments.
	// Cordis requires an array even when the last patch has been removed.
	var out bytes.Buffer
	out.Write(raw[:len(raw)-len(plain)])
	for i, line := range lines {
		switch row := i + 1; {
		case row == end && len(root.Content) == 0:
			out.WriteString("[]")
			out.Write(line[len(bytes.TrimRight(line, "\r\n")):])
		case row == start || row == end:
		case remove[row]:
			if hash := bytes.IndexByte(line, '#'); hash >= 0 {
				// A former inline comment must not become a new marker.
				if comment := string(bytes.TrimSpace(line[hash:])); comment == dshManagedStart || comment == dshManagedEnd {
					return dshLegacyPatch{}, errDSHLegacyPatch
				}
				out.Write(line[:len(line)-len(bytes.TrimLeft(line, " "))])
				out.Write(line[hash:])
			}
		default:
			out.Write(line)
		}
	}
	// Reject edits that also removed or reinterpreted another YAML node.
	check, err := parseDSHPatch(out.Bytes())
	if err != nil || !sameDSHPatch(root, check) {
		return dshLegacyPatch{}, errDSHPatchFormat
	}
	return dshLegacyPatch{Clean: out.Bytes(), Entries: dshLegacyEntryCount, Host: true, Panel: true}, nil
}

// Keep an independent model of the expected tree by removing the five
// verified entries from the parsed lists, before editing any source bytes.
func planDSHPatchRows(root *yaml.Node, start, end int) (map[int]bool, error) {
	remove := make(map[int]bool)
	seen := make(map[string]bool)
	var managed *yaml.Node
	for _, patch := range root.Content {
		insert := dshPatchField(patch, "insert")
		if insert.Kind == 0 {
			continue
		}
		if insert.Kind != yaml.SequenceNode {
			return nil, errDSHPatchFormat
		}
		kept := insert.Content[:0]
		for _, entry := range insert.Content {
			if !dshPatchCandidate(entry) {
				kept = append(kept, entry)
				continue
			}
			id := dshPatchField(entry, "id").Value
			// Only a plain, top-level insert owns these entries. Flow lists
			// can share a physical line with an unrelated entry.
			if start == 0 || patch.Line <= start || patch.Line >= end || managed != nil && managed != patch ||
				len(patch.Content) != 2 || patch.Style != 0 || patch.Content[0].Style&yaml.TaggedStyle != 0 || insert.Style != 0 {
				return nil, errDSHLegacyPatch
			}
			if seen[id] || !matchesDSHLegacyEntry(entry, id) || !markDSHPatchRows(entry, remove, end) {
				return nil, errDSHLegacyPatch
			}
			managed = patch
			seen[id] = true
		}
		insert.Content = kept
	}
	if hasNestedDSHInjection(root) {
		return nil, errDSHLegacyPatch
	}
	// A manual uninstall can leave both markers around unrelated settings.
	if len(seen) == 0 {
		return nil, nil
	}
	if len(seen) != dshLegacyEntryCount {
		return nil, errDSHLegacyPatch
	}
	if len(dshPatchField(managed, "insert").Content) == 0 {
		remove[managed.Line] = true
		root.Content = slices.DeleteFunc(root.Content, func(n *yaml.Node) bool { return n == managed })
	}
	return remove, nil
}

// Decode only the syntax tree. In particular !!js scalars are opaque data.
func parseDSHPatch(raw []byte) (*yaml.Node, error) {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&doc); err == io.EOF {
		return &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}, nil
	} else if err != nil || dec.Decode(new(yaml.Node)) != io.EOF || !utf8.Valid(raw) ||
		doc.Content[0].Kind != yaml.SequenceNode || !safeDSHPatchNode(doc.Content[0]) {
		return nil, errDSHPatchFormat
	}
	return doc.Content[0], nil
}

func safeDSHPatchNode(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return false
	}
	if n.Kind == yaml.MappingNode {
		keys := make(map[string]bool)
		for i := 0; i < len(n.Content); i += 2 {
			key := n.Content[i]
			if key.Kind != yaml.ScalarNode || key.Tag == "!!merge" || keys[key.Value] {
				return false
			}
			keys[key.Value] = true
		}
	}
	for _, child := range n.Content {
		if !safeDSHPatchNode(child) {
			return false
		}
	}
	return true
}

func sameDSHPatch(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Tag == b.Tag && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, sameDSHPatch)
}

func dshPatchField(n *yaml.Node, key string) *yaml.Node {
	if n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
	}
	return &yaml.Node{}
}

func dshPatchCandidate(entry *yaml.Node) bool {
	id := dshPatchField(entry, "id").Value
	name := dshPatchField(entry, "name").Value
	if id == "specrune" || id == dshPanel || name == dshPlugin || name == dshPanel || name == dshPlugin+"/panel" {
		return true
	}
	config := dshPatchField(entry, "config")
	for _, role := range []string{"implement", "check", "research"} {
		if id == "specrune-subagent-"+role || dshPatchField(config, "provider").Value == "specrune-"+role ||
			dshPatchField(config, "toolName").Value == "specrune_"+role {
			return true
		}
	}
	return false
}

// A group config can itself mount entries. Never claim nested injections.
func hasNestedDSHInjection(n *yaml.Node) bool {
	config := dshPatchField(n, "config")
	if config.Kind == yaml.SequenceNode && slices.ContainsFunc(config.Content, dshPatchCandidate) {
		return true
	}
	return slices.ContainsFunc(n.Content, hasNestedDSHInjection)
}

func matchesDSHLegacyEntry(entry *yaml.Node, id string) bool {
	name := dshPatchField(entry, "name").Value
	config := dshPatchField(entry, "config")
	if len(entry.Content) != 6 || config.Kind != yaml.MappingNode {
		return false
	}
	switch id {
	case "specrune":
		return name == dshPlugin && len(config.Content) == 0
	case dshPanel:
		return name == dshPanel && len(config.Content) == 0
	case "specrune-subagent-implement", "specrune-subagent-check", "specrune-subagent-research":
		role := id[len("specrune-subagent-"):]
		return name == "@deepseek-ai/dsh-tool-subagent" && len(config.Content) == 6 &&
			dshPatchField(config, "provider").Value == "specrune-"+role &&
			dshPatchField(config, "toolName").Value == "specrune_"+role &&
			dshPatchField(config, "maxDepth").Value == "provider-managed"
	}
	return false
}

func markDSHPatchRows(n *yaml.Node, remove map[int]bool, end int) bool {
	if n.Line >= end || n.Style&(yaml.TaggedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		return false
	}
	remove[n.Line] = true
	for _, child := range n.Content {
		if !markDSHPatchRows(child, remove, end) {
			return false
		}
	}
	return true
}
