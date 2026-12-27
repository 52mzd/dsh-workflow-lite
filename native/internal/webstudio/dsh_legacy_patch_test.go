//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"strings"
	"testing"
)

// SpecRune v0.9.4 plugins/dsh/src/install.mjs, omitting explanatory comments.
const dshLegacyPatchFixture = `# --- specrune managed（删除下面这条 insert 即可卸载）---
- insert:
    - id: specrune
      name: "specrune-dsh-host"
      config: {}
    - id: specrune-subagent-implement
      name: "@deepseek-ai/dsh-tool-subagent"
      config:
        provider: specrune-implement
        toolName: specrune_implement
        maxDepth: provider-managed
    - id: specrune-subagent-check
      name: "@deepseek-ai/dsh-tool-subagent"
      config:
        provider: specrune-check
        toolName: specrune_check
        maxDepth: provider-managed
    - id: specrune-subagent-research
      name: "@deepseek-ai/dsh-tool-subagent"
      config:
        provider: specrune-research
        toolName: specrune_research
        maxDepth: provider-managed
    - id: specrune-panel
      name: "specrune-panel"
      config: {}
# --- end specrune managed ---
`

func TestDSHLegacyPatchMixed(t *testing.T) {
	const before = "# 改动前的配置\n- id: provider\n  config: {name: '自行配置'}\n"
	const zen = "    # 此项必须保留\n    - id: zen-remote\n      name: 'zen-remote'\n      config: {} # 注释\n"
	const other = `- id: llm-deepseek
  config:
    endpoint: !!js process.env.ENDPOINT
- insert:
    - id: user-role
      name: "@deepseek-ai/dsh-tool-subagent"
      config:
        provider: user
        toolName: custom
        maxDepth: 1
`
	const after = "# 文件结尾"
	raw := strings.Replace(dshLegacyPatchFixture, "    - id: specrune-subagent-implement", zen+"    - id: specrune-subagent-implement", 1)
	raw = before + strings.Replace(raw, dshManagedEnd, other+dshManagedEnd, 1) + after
	want := before + "- insert:\n" + zen + other + after
	for _, ending := range []string{"\n", "\r\n"} {
		input := []byte(strings.ReplaceAll(raw, "\n", ending))
		original := bytes.Clone(input)
		got, err := inspectDSHLegacyPatch(input)
		if err != nil || got.Entries != 5 || !got.Host || !got.Panel {
			t.Fatalf("preview: %#v, %v", got, err)
		}
		if !bytes.Equal(input, original) || string(got.Clean) != strings.ReplaceAll(want, "\n", ending) {
			t.Fatalf("unexpected edits: %q", got.Clean)
		}
		again, err := inspectDSHLegacyPatch(got.Clean)
		if err != nil || again.Entries != 0 || !bytes.Equal(again.Clean, got.Clean) {
			t.Fatalf("second inspection: %#v, %v", again, err)
		}
	}
}

func TestDSHLegacyPatchLastInsert(t *testing.T) {
	const header = "\ufeff# Your patch layer\r\n\r\n"
	const comment = "    # 旧配置中的备注\n"
	raw := strings.Replace(dshLegacyPatchFixture, "- insert:\n", "- insert: # 保留\n"+comment, 1)
	raw = strings.Replace(raw, "      config: {}", "      config: {} # 用户注释", 1)
	for _, ending := range []string{"\n", "\r\n", ""} {
		input := header + strings.TrimSuffix(raw, "\n") + ending
		got, err := inspectDSHLegacyPatch([]byte(input))
		want := header + "# 保留\n" + comment + "      # 用户注释\n[]" + ending
		if err != nil || string(got.Clean) != want {
			t.Fatalf("last insert: %q, %v", got.Clean, err)
		}
	}
}

func TestDSHLegacyPatchRemoveOnlyOwnInsert(t *testing.T) {
	const zen = "- insert:\n    - id: zen-remote\n      name: zen-remote\n"
	const defaults = "- id: llm-deepseek\n  config: {model: 'user-selected'}\n"
	raw := strings.Replace(dshLegacyPatchFixture, "- insert:", zen+"- insert:", 1)
	raw = strings.Replace(raw, dshManagedEnd+"\n", defaults+dshManagedEnd+"\n", 1)
	got, err := inspectDSHLegacyPatch([]byte(raw))
	if err != nil || string(got.Clean) != zen+defaults {
		t.Fatalf("separate inserts: %q, %v", got.Clean, err)
	}
}

func TestDSHLegacyPatchUnrelated(t *testing.T) {
	for _, raw := range []string{
		"", "# 用户配置\n", "[]\n",
		"- id: specrune-panel\n  disabled: true\n",
		"- id: llm-deepseek\n  config: {name: 'specrune-dsh-host'}\n",
		"- insert:\n    - name: custom\n      config: !!js |\n        process.env.KEY || 'specrune'\n",
		"- insert: [{id: custom, name: '@deepseek-ai/dsh-tool-subagent', config: {provider: me, toolName: my_tool}}]\n",
	} {
		got, err := inspectDSHLegacyPatch([]byte(raw))
		if err != nil || got.Host || got.Panel || got.Entries != 0 || string(got.Clean) != raw {
			t.Fatalf("unrelated patch: %#v, %v", got, err)
		}
	}
}

func TestDSHLegacyPatchManuallyRemoved(t *testing.T) {
	const raw = dshManagedStart + "\n- insert:\n" + zenEntry + modelEntry + dshManagedEnd + "\n"
	input := []byte(raw)
	got, err := inspectDSHLegacyPatch(input)
	if err != nil || got.Entries != 0 || got.Host || got.Panel || string(got.Clean) != raw || string(input) != raw {
		t.Fatalf("expected unchanged patch with no legacy entries: %#v, %v", got, err)
	}
}

func TestDSHLegacyPatchRejectsAmbiguity(t *testing.T) {
	modified := func(old, replacement string) string {
		t.Helper()
		if !strings.Contains(dshLegacyPatchFixture, old) {
			t.Fatalf("bad fixture substitution %q", old)
		}
		return strings.Replace(dshLegacyPatchFixture, old, replacement, 1)
	}
	const host = "    - id: specrune\n      name: \"specrune-dsh-host\"\n      config: {}\n"
	const unmarked = "- insert:\n" + host
	const group = "- id: user-group\n  config:\n" + host
	for name, raw := range map[string]string{
		"missing start":          modified(dshManagedStart, ""),
		"missing end":            modified(dshManagedEnd, ""),
		"orphan start":           dshManagedStart + "\n" + modelEntry,
		"only nested":            dshManagedStart + "\n" + group + dshManagedEnd,
		"duplicate start":        dshManagedStart + "\n" + dshLegacyPatchFixture,
		"marker in scalar":       modified(dshManagedStart, "- id: llm-deepseek\n  config: |\n    "+dshManagedStart),
		"marker in comment":      modified("config: {}", "config: {} "+dshManagedEnd),
		"reversed":               dshManagedEnd + "\n" + dshManagedStart,
		"second block":           dshLegacyPatchFixture + dshLegacyPatchFixture,
		"unmarked":               unmarked,
		"unmarked role":          "- insert: [{name: '@deepseek-ai/dsh-tool-subagent', config: {provider: specrune-implement}}]",
		"unmarked nested":        group,
		"escaped name":           "- insert: [{name: \"specrune-\\x64sh-host\"}]",
		"outside":                dshLegacyPatchFixture + unmarked,
		"nested":                 dshLegacyPatchFixture + group,
		"template incomplete":    modified(host, ""),
		"renamed host id":        modified("id: specrune\n", "id: custom\n"),
		"duplicate host":         modified(host, host+host),
		"duplicate id":           modified("id: specrune\n", "id: specrune\n      id: specrune\n"),
		"custom config":          modified("config: {}", "config: {token: do-not-log}"),
		"custom field":           modified("config: {}", "config: {}\n      disabled: true"),
		"custom provider":        modified("provider: specrune-check", "provider: other"),
		"custom tool name":       modified("toolName: specrune_check", "toolName: other"),
		"custom depth":           modified("maxDepth: provider-managed", "maxDepth: 1"),
		"target group":           modified("- insert:", "- id: unrelated\n  insert:"),
		"tagged component":       modified("id: specrune\n", "id: !!js specrune\n"),
		"tagged insert":          modified("- insert:", "- !!js insert:"),
		"alias":                  modified(host, "    - &host {id: specrune, name: specrune-dsh-host, config: {}}\n    - *host\n"),
		"spread across inserts":  modified(host, host+"- insert:\n"),
		"end before final entry": strings.TrimSuffix(modified("    - id: specrune-panel", dshManagedEnd+"\n    - id: specrune-panel"), dshManagedEnd+"\n"),
		"multiple documents":     dshLegacyPatchFixture + "---\n[]\n",
		"invalid yaml":           dshLegacyPatchFixture + "- config: {token: do-not-log",
		"invalid list":           modified("- insert:", "- insert: {name: specrune-dsh-host}\n- insert:"),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := inspectDSHLegacyPatch([]byte(raw))
			if err == nil || got.Clean != nil || got.Entries != 0 || got.Host || got.Panel {
				t.Fatalf("unexpected cleanup plan: %#v, %v", got, err)
			}
			if !strings.Contains(err.Error(), "cordis.patch.yml") || strings.Contains(err.Error(), "do-not-log") {
				t.Fatalf("unsafe or unclear detail: %v", err)
			}
		})
	}
}

func TestDSHLegacyPatchNeverDropsSharedLine(t *testing.T) {
	const inline = `- insert: [{id: specrune, name: specrune-dsh-host, config: {}}, {id: zen-remote, name: zen-remote},
    {id: specrune-subagent-implement, name: '@deepseek-ai/dsh-tool-subagent', config: {provider: specrune-implement, toolName: specrune_implement, maxDepth: provider-managed}},
    {id: specrune-subagent-check, name: '@deepseek-ai/dsh-tool-subagent', config: {provider: specrune-check, toolName: specrune_check, maxDepth: provider-managed}},
    {id: specrune-subagent-research, name: '@deepseek-ai/dsh-tool-subagent', config: {provider: specrune-research, toolName: specrune_research, maxDepth: provider-managed}},
    {id: specrune-panel, name: specrune-panel, config: {}}]
`
	got, err := inspectDSHLegacyPatch([]byte(dshManagedStart + "\n" + inline + dshManagedEnd))
	if err == nil || got.Clean != nil {
		t.Fatalf("shared line allowed: %#v", got)
	}
}
