// Package conflicts detects repos where a local core.hooksPath (most
// commonly set by Husky or another JS-based hook manager) silently
// overrides sievehook's global hook. Git's config precedence is
// local > global, so any such repo never runs the sievehook hook at all — with
// no error, no warning, nothing in the commit output to indicate it.
package conflicts

import (
	"os"
	"path/filepath"

	"github.com/chinmaymjog/sievehook/internal/engines"
)

// HooksDir returns the directory sievehook's global core.hooksPath points at.
func HooksDir() (string, error) {
	home, err := engines.Home()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "hooks"), nil
}

// ScanRoots decides which directories to walk. explicitRoot, if non-empty,
// is used verbatim. Otherwise the default is intentionally narrow (common
// developer roots) for speed on large home directories.
func ScanRoots(explicitRoot string) []string {
	if explicitRoot != "" {
		return []string{explicitRoot}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}

	var roots []string
	for _, sub := range []string{"repos", "src", "work", "workspace"} {
		dir := filepath.Join(home, sub)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			roots = append(roots, dir)
		}
	}
	if len(roots) == 0 {
		roots = []string{home}
	}
	return roots
}
