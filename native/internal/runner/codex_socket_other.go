//go:build (!darwin && !linux) || ios || android

package runner

import (
	"context"
	"errors"
	"io"
)

func openCodexSocket(context.Context) (io.ReadWriteCloser, error) {
	return nil, errors.ErrUnsupported
}
