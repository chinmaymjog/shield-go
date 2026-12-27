// Command sievehook is the sievehook CLI: a git pre-commit hook that
// scans staged changes for secrets before they're committed.
package main

import (
	"os"

	"github.com/chinmaymjog/sievehook/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
