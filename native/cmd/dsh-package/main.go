// Command dsh-package creates the same pinned DSH candidate as the installer.
package main

import (
	"io"
	"log"
	"os"

	"github.com/52mzd/dsh-workflow-lite/native/internal/hostkit"
)

func main() {
	src, err := io.ReadAll(io.LimitReader(os.Stdin, (8<<20)+1))
	if err != nil {
		log.Fatal(err)
	}
	pkg, err := hostkit.PackDSH(src)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stdout.Write(pkg); err != nil {
		log.Fatal(err)
	}
}
