// Package goalterm hands a foreground terminal to a single pending desktop
// action. Only the desktop supplies the action and its arguments.
package goalterm

import (
	"context"
	"errors"
	"os"
)

type Run func(ctx context.Context, in, out, errOut *os.File) error

const helperFlag = "--studio-goal-terminal"

var errUnavailable = errors.New("共享 Goal 终端交接已失效，请在工作台重新核对。")

// Handle recognizes only the dedicated helper mode, before desktop startup.
func Handle(args []string) (bool, error) {
	if len(args) == 0 || args[0] != helperFlag {
		return false, nil
	}
	if len(args) != 2 {
		return true, errUnavailable
	}
	return true, attach(args[1])
}
