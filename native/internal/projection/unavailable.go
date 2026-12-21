//go:build !windows && !(darwin && !ios) && !(linux && !android)

package projection

import "errors"

type Engine struct{}

var errUnavailable = errors.New("请在桌面版跟随本机 SpecRune 任务。")

func New() (*Engine, error) { return nil, errUnavailable }

func (*Engine) Project(Input) (Result, error) { return Result{}, errUnavailable }
