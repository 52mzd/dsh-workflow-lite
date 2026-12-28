//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/client"
	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
	"github.com/52mzd/dsh-workflow-lite/native/internal/web"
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

func clientModelKey(host string) string { return "studio.client." + host + ".model" }

// Only native storage, never the WebView, supplies the executable. Display
// missing custom paths exactly as configured so they can be repaired or reset.
func (w *Window) client(host string) clientInfo {
	store := w.cx.Storage()
	path, _ := store.GetItem(clientPathKey(host))
	c := clientInfo{Host: host, Path: path, Custom: path != ""}
	if host != "dsh" {
		c.Model, _ = store.GetItem(clientModelKey(host))
	}
	resolved, err := runner.ResolveForWorkspace(host, path, w.ws.path)
	if err != nil {
		c.Error = err.Error()
		return c
	}
	c.Path, c.Available = resolved, true
	return c
}

func (w *Window) clients() []clientInfo {
	all := client.All()
	out := make([]clientInfo, 0, len(all))
	for _, v := range all {
		out = append(out, w.client(v.ID))
	}
	return out
}

type clientChange struct {
	Host  string  `json:"host"`
	Model *string `json:"model,omitempty"`
}

func decodeClientChange(r web.Request) (clientChange, error) {
	var a clientChange
	decoder := json.NewDecoder(bytes.NewReader(r.Args))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || !client.SupportsRelay(a.Host) ||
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
			if w.executing() || w.launching || w.closing != nil {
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
		runner.RefreshClients()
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
	if w.launching || w.executing() || w.closing != nil {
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
		runner.RefreshClients()
		save(clientPathKey(a.Host), "")
	case "studio_set_model":
		model := strings.TrimSpace(*a.Model)
		if a.Host == "dsh" {
			respond(nil, errors.New("请在 DSH 设置中一起保存模型和提供方。"))
		} else if err := runner.ValidateModel(a.Host, model); err != nil {
			respond(nil, err)
		} else {
			save(clientModelKey(a.Host), model)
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
			case w.launching || w.executing() || w.closing != nil:
				respond(nil, errors.New("客户端正在执行，请稍后重试。"))
			default:
				path, err := runner.ResolveForWorkspace(a.Host, files[0].Path, w.ws.path)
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
