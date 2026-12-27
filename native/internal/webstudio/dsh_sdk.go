//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"go.yaml.in/yaml/v3"
)

type sdkModel struct{ Model, Provider string }

const sdkDesktopNotice = "自动检测到的 DSH 缺少所需的会话方法，工作流将使用 DeepSeek Harness Desktop 内置程序。"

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
		settings := override
		var err error
		path := client.Path
		if client.Available {
			client.Path, err = runner.ResolveDSHSDK(ctx, path, root, client.Custom, false)
		}
		if err == nil {
			settings, err = override.resolve(ctx, root, client)
		}
		result := map[string]string{"model": settings.Model, "provider": settings.Provider, "source": "sdk"}
		if client.Path != "" && client.Path != path {
			result["sdkNotice"] = sdkDesktopNotice + "\n" + client.Path
		}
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
	if _, err := runner.ResolveForWorkspace("dsh", client.Path, root); err != nil {
		return sdkModel{}, errors.New("无法从项目目录读取 DSH SDK 默认配置，请在设置中选择可信的全局 DSH 程序。")
	}
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "specrune-dsh-config-*")
	if err != nil {
		return sdkModel{}, errSDKDefaults
	}
	defer os.RemoveAll(dir)
	cmd, probeHome, err := runner.DSHProbeCommand(ctx, client.Path, root, dir, "--dump-config")
	if err != nil {
		return sdkModel{}, errSDKDefaults
	}
	home, err := dshHome()
	if err != nil || snapshotSDKConfig(home, probeHome) != nil {
		return sdkModel{}, errSDKDefaults
	}
	// The dump may include provider credentials. No raw stdout, stderr or
	// parser errors may cross the native boundary or enter a log or report.
	out, diagnostics := &specBuffer{limit: 2 << 20}, &specBuffer{limit: 32 << 10}
	cmd.Stdout, cmd.Stderr = out, diagnostics
	// A skipped profile bundle might own the selected model. Do not
	// silently take a different provider from a partially composed dump.
	if err := cmd.Run(); err != nil || out.overflow || diagnostics.overflow || bytes.Contains(diagnostics.data, []byte("skipping profile bundle")) {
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
