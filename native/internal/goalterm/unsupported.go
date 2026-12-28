//go:build (!darwin && !linux) || ios || android

package goalterm

import (
	"context"
	"errors"
	"time"
)

var errUnsupported = errors.New("此平台不支持共享 Goal 终端交接。")

type Ticket struct{}

func New(context.Context, time.Duration, Run) (*Ticket, error) { return nil, errUnsupported }
func (*Ticket) Command() string                                { return "" }
func (*Ticket) Open() error                                    { return errUnsupported }
func (*Ticket) Close()                                         {}
func (*Ticket) Available() bool                                { return false }
func attach(string) error                                      { return errUnsupported }
