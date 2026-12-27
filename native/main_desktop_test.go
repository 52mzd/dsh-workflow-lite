//go:build !standalone && (windows || (darwin && !ios) || (linux && !android))

package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestMainWindowMaterial(t *testing.T) {
	for os, want := range map[string]core.WindowMaterial{
		"windows": core.WindowMaterialAcrylic,
		"darwin":  core.WindowMaterialSidebar,
		"linux":   core.WindowMaterialSidebar,
	} {
		if got := mainWindowMaterial(os); got != want {
			t.Errorf("%s material = %v, want %v", os, got, want)
		}
	}
}
