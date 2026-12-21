//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/panel"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"go.yaml.in/yaml/v3"
)

type sdkModel struct{ Model, Provider string }

func (m sdkModel) valid() bool {
	return m.Model != "" && m.Provider != "" && runner.ValidModelID(m.Model) && runner.ValidModelID(m.Provider)
}

// A blank pair means follow the SDK. Never persist a detected default as an
// override: switching clients or editing the SDK must affect the next launch.
func (w *Window) sdkOverride() sdkModel {
	var saved sdkModel
	if raw, ok := w.cx.Storage().GetItem("studio.sdk"); ok {
		_ = json.Unmarshal([]byte(raw), &saved)
	}
	return saved
}

func (w *Window) readSDKSettings(respond answer) {
	cx, root, client := w.cx, w.ws.path, w.client("dsh")
	override, ctx := w.sdkOverride(), cx.Context()
	go func() {
		settings, err := override.resolve(ctx, root, client)
		result := map[string]string{"model": settings.Model, "provider": settings.Provider, "source": "sdk"}
		if override != (sdkModel{}) {
			result["source"] = "override"
		}
		if err != nil {
			// Keep the form usable even if the CLI is missing or its config
			// cannot be read. A manual override can still be entered.
			result["sdkError"] = err.Error()
		}
		cx.Post(func() { respond(result, nil) })
	}()
}

var errSDKDefaults = errors.New("无法读取本机 DSH SDK 的默认模型，请检查 SDK 配置或在设置中指定模型和提供方。")

func (m sdkModel) resolve(parent context.Context, root string, client clientInfo) (sdkModel, error) {
	if m != (sdkModel{}) {
		if !m.valid() {
			return sdkModel{}, errors.New("已保存的 DSH 配置不完整，请重新填写或恢复 SDK 默认设置。")
		}
		return m, nil
	}
	if !client.Available || !filepath.IsAbs(client.Path) {
		return sdkModel{}, errSDKDefaults
	}
	// This probe may run when the settings page opens, without a launch
	// prompt. Do not let a checkout supply the executable or Node interpreter.
	if root != "" {
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			return sdkModel{}, errSDKDefaults
		}
		root = real
	}
	outside := func(path string) bool {
		if !filepath.IsAbs(path) || strings.ContainsRune(path, os.PathListSeparator) {
			return false
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false
		}
		if root == "" {
			return true
		}
		rel, err := filepath.Rel(root, real)
		return err != nil || !filepath.IsLocal(rel)
	}
	dir := filepath.Dir(client.Path)
	if !outside(client.Path) || !outside(dir) || !client.Custom && strings.EqualFold(filepath.Base(dir), ".bin") {
		return sdkModel{}, errors.New("无法从项目目录读取 DSH SDK 默认配置，请在设置中选择可信的全局 DSH 程序。")
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, client.Path, "--profile", "sdk", "--dump-config")
	cmd.Dir = dir
	cmd.WaitDelay = 500 * time.Millisecond
	runner.PrepareCommand(cmd)
	var search []string
	for _, path := range append([]string{dir}, filepath.SplitList(panel.SearchPath())...) {
		if outside(path) {
			search = append(search, path)
		}
	}
	for _, pair := range cmd.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "PATH", "NODE_OPTIONS", "NODE_PATH", "CODEX_THREAD_ID", "SPECRUNE_CONTEXT_ID", "DSH_SESSION_ID":
			continue
		}
		cmd.Env = append(cmd.Env, pair)
	}
	cmd.Env = append(cmd.Env, "PATH="+strings.Join(search, string(os.PathListSeparator)), "NO_COLOR=1")
	// The dump may include provider credentials. No raw stdout, stderr or
	// parser errors may cross the native boundary or enter a log or report.
	out := &specBuffer{limit: 2 << 20}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.overflow {
		if ctx.Err() != nil {
			return sdkModel{}, errors.New("读取 DSH SDK 配置超时或已取消，请重新检测。")
		}
		return sdkModel{}, errSDKDefaults
	}
	return parseSDKModel(out.data)
}

// Read only the active top-level default-model entry in the SDK's composed
// Cordis document. Reject dynamic !!js values and ambiguous configurations.
func parseSDKModel(raw []byte) (sdkModel, error) {
	var rows []struct {
		ID, Name         string
		Disabled, Config yaml.Node
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if decoder.Decode(&rows) != nil || decoder.Decode(new(yaml.Node)) != io.EOF {
		return sdkModel{}, errSDKDefaults
	}
	var model sdkModel
	for _, item := range rows {
		if item.ID != "agent-default-model" || item.Name != "" && item.Name != "@deepseek-ai/dsh-agent-default-model" {
			continue
		}
		if !item.Disabled.IsZero() && (item.Disabled.Tag != "!!bool" || item.Disabled.Value != "false") {
			continue
		}
		var fields struct{ Model, Provider yaml.Node }
		if model != (sdkModel{}) || item.Config.Tag != "!!map" || item.Config.Decode(&fields) != nil || fields.Model.Tag != "!!str" || fields.Provider.Tag != "!!str" {
			return sdkModel{}, errSDKDefaults
		}
		model = sdkModel{Model: fields.Model.Value, Provider: fields.Provider.Value}
		if !model.valid() {
			return sdkModel{}, errSDKDefaults
		}
	}
	if !model.valid() {
		return sdkModel{}, errSDKDefaults
	}
	return model, nil
}
