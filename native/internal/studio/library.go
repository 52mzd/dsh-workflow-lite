package studio

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/52mzd/dsh-workflow-lite/native/internal/workflow"
	"github.com/nsgo-dev/nsgo/core"
)

// One versioned record keeps the document list and the current selection
// consistent across native platforms and the browser's local storage.
type library struct {
	Version   int
	Documents []workflow.Document
	Current   string
	Folder    string
	Engine    string
}

type storage interface {
	GetItem(string) (string, bool)
	SetItem(string, string) error
	Err() error
}

const libraryKey = "workflow-lite.native.library"

func loadLibrary(s storage) (library, error) {
	raw, found := s.GetItem(libraryKey)
	if err := s.Err(); err != nil {
		return library{}, err
	}
	if !found {
		l := library{Version: 1, Engine: "codex"}
		l.insert(example())
		return l, nil
	}
	var l library
	if json.Unmarshal([]byte(raw), &l) != nil || l.Version != 1 {
		return library{}, errors.New("无法识别本机资料库的版本，已保留原始内容。")
	}
	ids := map[string]bool{}
	for _, d := range l.Documents {
		if d.ID == "" || ids[d.ID] {
			return library{}, errors.New("工作流编号异常，已停止写入。")
		}
		if err := d.Validate(); err != nil {
			return library{}, fmt.Errorf("工作流「%s」无法读取，已保留原始内容。%w", d.Name, err)
		}
		ids[d.ID] = true
	}
	if len(l.Documents) == 0 {
		l.Current = ""
	} else if !ids[l.Current] {
		l.Current = l.Documents[0].ID
	}
	if l.Engine != "dsh" {
		l.Engine = "codex"
	}
	return l, nil
}

func (l *library) save(s storage) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	err = s.SetItem(libraryKey, string(data))
	var full *core.StorageFullError
	if errors.As(err, &full) {
		return errors.New("资料库已满。可先导出 JSON 备份，移除不需要的工作流后重试。")
	}
	return err
}

func (l *library) doc() *workflow.Document {
	for i := range l.Documents {
		if l.Documents[i].ID == l.Current {
			return &l.Documents[i]
		}
	}
	return nil
}

func (l *library) insert(d workflow.Document) {
	d.Name = l.freeName(d.Name, "")
	l.Documents = append([]workflow.Document{d}, l.Documents...)
	l.Current = d.ID
}

func (l *library) freeName(name, except string) string {
	base := strings.TrimSpace(name)
	if base == "" {
		base = "未命名工作流"
	}
	name = base
	for i := 2; ; i++ {
		found := false
		for _, d := range l.Documents {
			if d.ID != except && strings.EqualFold(d.Name, name) {
				found = true
				break
			}
		}
		if !found {
			return name
		}
		name = fmt.Sprintf("%s %d", base, i)
	}
}

func example() workflow.Document {
	d := workflow.New("变更审查")
	makeStep := func(name, summary, prompt string, x, y float64) string {
		id := d.Add(workflow.Step, name, x, y)
		n := d.Node(id)
		n.Description, n.Prompt = summary, prompt
		return id
	}
	a := makeStep("梳理变更", "定位本次改动涉及的文件", "只读查看当前工作区的变更，列出受影响的文件、行为和待确认的问题。", 0, 130)
	b := makeStep("检查行为", "查找行为变化和边界问题", "对照变更清单核对行为和边界条件，写明每项问题的文件位置与复现条件。", 278, 25)
	c := makeStep("核对测试", "找出尚未覆盖的使用场景", "只读检查对应测试，列出未覆盖的关键路径及建议测试用例。", 278, 235)
	destination := makeStep("汇总报告", "按严重程度整理审查结论", "汇总上游结果，区分已确认问题与待验证事项。按严重程度给出简短报告，不要修改文件。", 556, 130)
	for _, e := range [][2]string{{a, b}, {a, c}, {b, destination}, {c, destination}} {
		_ = d.Connect(e[0], e[1])
	}
	return d
}
