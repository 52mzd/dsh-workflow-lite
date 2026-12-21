//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"crypto/sha256"
	"errors"
	"fmt"
)

// The editor uses the shared workflow parser. Pin the entire guide while
// a relay runs, including instructions below unchanged step headings.
type relayGuide struct {
	Markdown string `json:"markdown"`
	Revision string `json:"revision"`
}

func (ws *workspace) relayGuide() (relayGuide, error) {
	text, err := ws.workflowGuide()
	if err != nil {
		return relayGuide{}, err
	}
	return relayGuide{text, fmt.Sprintf("%x", sha256.Sum256([]byte(text)))}, nil
}

func (ws *workspace) checkGuide(revision, task string) error {
	if revision == "" {
		return nil
	}
	if task == "" {
		return errors.New("请先关联 SpecRune 任务。")
	}
	guide, err := ws.relayGuide()
	if err != nil {
		return err
	}
	if guide.Revision != revision {
		return errors.New("项目的 SpecRune 工作流已变更，请重新预览接力方案。")
	}
	return nil
}
