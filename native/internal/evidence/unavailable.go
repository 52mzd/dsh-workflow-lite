//go:build !windows && (!darwin || ios) && (!linux || android)

package evidence

import "os"

// Mobile and web clients have no access to desktop session stores.
type Reader struct{}

func New() *Reader { return &Reader{} }

func (*Reader) Read(Query) Evidence { return Evidence{} }

func HasResearch(*os.Root) bool { return false }

func directoryStats(*os.File) (uint64, uint64, int64) { return 0, 0, 0 }
