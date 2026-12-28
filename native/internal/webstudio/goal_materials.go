//go:build windows || (darwin && !ios) || (linux && !android)

package webstudio

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/52mzd/dsh-workflow-lite/native/internal/evidence"
)

var errGoalChanged = errors.New("任务、材料或运行状态已变化，请重新预览或查询状态。")

// The driver fingerprints selected files, but lists role materials by name.
// Pin the actual sources in memory until the user hands off this preview.
func goalMaterials(ctx context.Context, root, ref string, paths []string) ([32]byte, error) {
	var out [32]byte
	project, err := os.OpenRoot(root)
	if err != nil {
		return out, errGoalChanged
	}
	defer project.Close()
	names := []string{".specrune/workflow.md", ref + "/task.json", ref + "/implement.jsonl", ref + "/check.jsonl"}
	hash := sha256.New()
	left := int64(32 << 20)
	for _, name := range append(names, paths...) {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		f, before := evidence.OpenRegular(project, name)
		if f == nil {
			return out, errGoalChanged
		}
		size := before.Size()
		if size > 1<<20 || size > left {
			f.Close()
			return out, errors.New("任务材料过大，无法核实，请缩小范围。")
		}
		fmt.Fprintf(hash, "%d:%s:%d:", len(name), name, size)
		n, err := io.Copy(hash, io.LimitReader(f, size+1))
		after, statErr := f.Stat()
		f.Close()
		now, lookupErr := project.Lstat(name)
		if err != nil || statErr != nil || lookupErr != nil || n != size || after.Size() != size ||
			!os.SameFile(before, now) || !after.ModTime().Equal(before.ModTime()) || !now.ModTime().Equal(before.ModTime()) {
			return out, errGoalChanged
		}
		left -= size
	}
	copy(out[:], hash.Sum(nil))
	return out, nil
}
