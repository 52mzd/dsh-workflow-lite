//go:build windows || (darwin && !ios) || (linux && !android)

package receipts

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/52mzd/dsh-workflow-lite/native/internal/runner"
)

// The store itself is limited to 512 KiB. Allow room for JSON framing but
// stop reading before a broken executable can fill memory.
const maxFrame = 1 << 20

type replyBytes []byte

func (b *replyBytes) Write(p []byte) (int, error) {
	if len(p) > maxFrame-len(*b) {
		return 0, ErrInvalid
	}
	*b = append(*b, p...)
	return len(p), nil
}

func decodeFrame(raw []byte) (Window, error) {
	header, body, ok := bytes.Cut(raw, []byte("\r\n\r\n"))
	if !ok || len(raw) > maxFrame || string(header) != "Content-Length: "+strconv.Itoa(len(body)) {
		return Window{}, ErrInvalid
	}
	var reply struct {
		ID       int            `json:"id"`
		Protocol int            `json:"protocol"`
		Error    jsontext.Value `json:"error"`
		Window   *struct {
			Window
			// An absent flag must not silently turn a snapshot into a delta.
			Reset *bool   `json:"reset"`
			Seq   *uint64 `json:"seq"`
			Epoch *string `json:"epoch"`
		} `json:"window"`
	}
	if json.Unmarshal(body, &reply, json.RejectUnknownMembers(true)) != nil || reply.ID != 1 || reply.Protocol != 1 {
		return Window{}, ErrInvalid
	}
	if reply.Error != nil {
		var message string
		if reply.Window == nil && json.Unmarshal(reply.Error, &message) == nil && message == `未知的 hook 方法 "workflow.read"` {
			return Window{}, ErrUnavailable
		}
		return Window{}, ErrInvalid
	}
	if reply.Window == nil || reply.Window.Reset == nil || reply.Window.Seq == nil || reply.Window.Epoch == nil {
		return Window{}, ErrInvalid
	}
	w := reply.Window.Window
	w.Reset, w.Seq, w.Epoch = *reply.Window.Reset, *reply.Window.Seq, *reply.Window.Epoch
	return w, nil
}

// A dedicated child consumes one request and exits on EOF. The verified CLI
// needs neither the caller's credentials nor an inherited session identity.
func fetch(ctx context.Context, cli, root string, cursor Window) (Window, error) {
	if !filepath.IsAbs(cli) {
		return Window{}, ErrUnavailable
	}
	if info, err := os.Lstat(cli); err != nil || !info.Mode().IsRegular() {
		return Window{}, ErrUnavailable
	}
	params := map[string]any{"repoRoot": root}
	if cursor.Epoch != "" {
		params["epoch"] = cursor.Epoch
		params["after"] = cursor.Seq
	}
	raw, err := json.Marshal(map[string]any{"id": 1, "method": "workflow.read", "params": params})
	if err != nil {
		return Window{}, ErrInvalid
	}
	var in bytes.Buffer
	fmt.Fprintf(&in, "Content-Length: %d\r\n\r\n", len(raw))
	in.Write(raw)
	var out replyBytes
	cmd := exec.CommandContext(ctx, cli, "hook-serve")
	runner.PrepareCommand(cmd)
	cmd.Dir = root
	cmd.Env = []string{"SPECRUNE_AUTO_UPDATE=0"}
	cmd.Stdin = &in
	cmd.Stdout = &out
	cmd.WaitDelay = 250 * time.Millisecond
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Window{}, ctx.Err()
		}
		return Window{}, ErrInvalid
	}
	return decodeFrame(out)
}
