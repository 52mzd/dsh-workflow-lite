//go:build !js

package studio

import "github.com/nsgo-dev/nsgo/core"

func Root(cx *core.Scope) core.Node {
	return editorRoot(cx)
}
