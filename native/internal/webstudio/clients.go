//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/desktop/nsgo/web"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/nsgo-dev/nsgo/core"
)

type clientInfo struct {
	Host      string `json:"host"`
	Provider  string `json:"provider,omitempty"`
	Path      string `json:"path"`
	Custom    bool   `json:"custom"`
	Available bool   `json:"available"`
	Model     string `json:"model"`
	Error     string `json:"error,omitempty"`
}

func clientPathKey(host string) string { return "studio.client." + host + ".path" }

const codexModelKey = "studio.client.codex.model"

// Only native storage, never the WebView, supplies the executable. Display
// missing custom paths exactly as configured so they can be repaired or reset.
func (w *Window) client(host string) clientInfo {
	store := w.cx.Storage()
	path, _ := store.GetItem(clientPathKey(host))
	c := clientInfo{Host: host, Path: path, Custom: path != ""}
	if host == "codex" {
		c.Model, _ = store.GetItem(codexModelKey)
	}
	resolved, err := runner.Resolve(host, path)
	if err != nil {
		c.Error = err.Error()
		return c
	}
	c.Path, c.Available = resolved, true
	return c
}

func (w *Window) clients() []clientInfo {
	return []clientInfo{w.client("codex"), w.client("dsh")}
}

type clientChange struct {
	Host  string  `json:"host"`
	Model *string `json:"model,omitempty"`
}

func decodeClientChange(r web.Request) (clientChange, error) {
	var a clientChange
	decoder := json.NewDecoder(bytes.NewReader(r.Args))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || (a.Host != "codex" && a.Host != "dsh") ||
		(r.Cmd == "studio_set_model") != (a.Model != nil) {
		return a, errors.New("无效的客户端设置。")
	}
	return a, nil
}

func (w *Window) clientCommand(r web.Request, respond answer) bool {
	switch r.Cmd {
	case "studio_history", "studio_history_detail":
		w.historyCommand(r, respond)
		return true
	case "studio_sdk":
		var a struct{ Model, Provider *string }
		decoder := json.NewDecoder(bytes.NewReader(r.Args))
		decoder.DisallowUnknownFields()
		if len(r.Args) > 0 && decoder.Decode(&a) != nil || (a.Model == nil) != (a.Provider == nil) {
			respond(nil, errors.New("请一起保存 DSH 模型和提供方。"))
			return true
		}
		if a.Model != nil {
			if w.job != nil || w.launching || w.closing != nil {
				respond(nil, errors.New("请在执行结束后再修改客户端设置。"))
				return true
			}
			if (*a.Model == "") != (*a.Provider == "") || !runner.ValidModelID(*a.Model) || !runner.ValidModelID(*a.Provider) {
				respond(nil, errors.New("请一起填写 DSH 模型和提供方，或恢复 SDK 默认设置。"))
				return true
			}
			raw, _ := json.Marshal(a)
			if err := w.cx.Storage().SetItem("studio.sdk", string(raw)); err != nil {
				respond(nil, err)
				return true
			}
		}
		w.readSDKSettings(respond)
		return true
	case "studio_clients":
		respond(w.clients(), nil)
		return true
	case "studio_pick_client", "studio_reset_client", "studio_set_model":
	default:
		return false
	}
	a, err := decodeClientChange(r)
	if err != nil {
		respond(nil, err)
		return true
	}
	if w.launching || w.job != nil || w.closing != nil {
		respond(nil, errors.New("请在执行结束后再修改客户端设置。"))
		return true
	}
	save := func(key, value string) {
		if err := w.cx.Storage().SetItem(key, value); err != nil {
			respond(nil, err)
			return
		}
		respond(w.clients(), nil)
	}
	switch r.Cmd {
	case "studio_reset_client":
		save(clientPathKey(a.Host), "")
	case "studio_set_model":
		model := strings.TrimSpace(*a.Model)
		if a.Host != "codex" {
			respond(nil, errors.New("请在 DSH 设置中一起保存模型和提供方。"))
		} else if err := runner.ValidateModel(a.Host, model); err != nil {
			respond(nil, err)
		} else {
			save(codexModelKey, model)
		}
	case "studio_pick_client":
		caption := "选择可信的 " + a.Host + " 可执行文件"
		w.cx.PickFiles(core.PickFilesOptions{Title: caption}, func(files []core.File, err error) {
			switch {
			case err != nil:
				respond(nil, err)
			case len(files) == 0:
				respond(w.clients(), nil)
			case len(files) != 1 || files[0].Path == "":
				respond(nil, errors.New("请选择一个本机可执行文件。"))
			case w.launching || w.job != nil || w.closing != nil:
				respond(nil, errors.New("客户端正在执行，请稍后重试。"))
			default:
				path, err := runner.Resolve(a.Host, files[0].Path)
				if err != nil {
					respond(nil, err)
					return
				}
				save(clientPathKey(a.Host), path)
			}
		})
	}
	return true
}
