package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

type Request struct {
	ID   string          `json:"id"`
	Cmd  string          `json:"cmd"`
	Args json.RawMessage `json:"args"`
}

type Reply func(json.RawMessage, string)

// These actions belong to the embedded editor, not the workflow service.
// The page receives the chosen file's contents, never a filesystem handle or path.
type Actions struct {
	cx      *core.Scope
	current *importFile
}

func NewActions(cx *core.Scope) *Actions {
	w := &Actions{cx: cx}
	cx.Cleanup(w.clear)
	return w
}

func externalURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" && u.User == nil && core.CheckLinkURL(raw) == nil
}

func (w *Actions) Handle(r Request, done Reply) {
	var args struct {
		URL       string
		AllowJSON bool
		Token     string
	}
	if json.Unmarshal(r.Args, &args) != nil {
		done(nil, "无效的窗口请求")
		return
	}
	switch r.Cmd {
	case "open_external":
		if !externalURL(args.URL) {
			done(nil, "只支持用浏览器打开 HTTP 或 HTTPS 网址。")
			return
		}
		w.cx.OpenURL(args.URL, func(opened bool) {
			if !opened {
				done(nil, "无法打开浏览器。")
				return
			}
			done(nil, "")
		})
	case "pick_import":
		types := []string{".zip"}
		if args.AllowJSON {
			types = append(types, ".json")
		}
		w.cx.PickFiles(core.PickFilesOptions{Title: "选择工作流文件", Types: types}, func(files []core.File, err error) {
			if err != nil {
				done(nil, err.Error())
				return
			}
			if len(files) == 0 {
				done(nil, "")
				return
			}
			w.clear()
			w.current, err = openImport(files[0].Path, args.AllowJSON)
			if err != nil {
				done(nil, err.Error())
				return
			}
			w.next(done)
		})
	case "read_import":
		if w.current == nil || w.current.token != args.Token || w.current.reading {
			done(nil, "文件选择已失效，请重新选择。")
			return
		}
		w.next(done)
	}
}

const maxImportSize = 200 << 20
const importChunkSize = 2 << 20

type importFile struct {
	file      *os.File
	token     string
	remaining int64
	reading   bool
	expire    func() bool
}

func openImport(path string, allowJSON bool) (*importFile, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".zip" && !(allowJSON && ext == ".json") {
		return nil, errors.New("请选择支持的工作流文件。")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通文件。")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		f.Close()
		return nil, errors.New("所选文件已更改，请重新选择。")
	}
	if actual.Size() > maxImportSize {
		f.Close()
		return nil, errors.New("文件超过 200 MB")
	}
	return &importFile{file: f, token: rand.Text(), remaining: actual.Size()}, nil
}

func (w *Actions) clear() {
	if f := w.current; f != nil {
		if f.expire != nil {
			f.expire()
		}
		f.file.Close()
		w.current = nil
	}
}

func (f *importFile) chunk() (json.RawMessage, error) {
	data := make([]byte, min(f.remaining, importChunkSize))
	if _, err := io.ReadFull(f.file, data); err != nil {
		return nil, err
	}
	f.remaining -= int64(len(data))
	next := ""
	if f.remaining > 0 {
		next = f.token
	}
	return json.Marshal(map[string]any{"name": filepath.Base(f.file.Name()), "data": data, "next": next})
}

// Only one bounded chunk is in flight. A reload or canceled import releases
// the file even if the page never asks for its next chunk.
func (w *Actions) next(done Reply) {
	f := w.current
	f.reading = true
	if f.expire != nil {
		f.expire()
	}
	go func() {
		result, err := f.chunk()
		w.cx.Post(func() {
			if w.current != f {
				done(nil, "文件选择已更改。")
				return
			}
			if err != nil || f.remaining == 0 {
				w.clear()
			} else {
				f.reading = false
				f.expire = w.cx.AfterFunc(time.Minute, w.clear)
			}
			if err != nil {
				done(nil, "无法读取工作流文件，请重新选择。")
				return
			}
			done(result, "")
		})
	}()
}
