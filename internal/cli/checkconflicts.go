package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/chinmaymjog/sievehook/internal/conflicts"
)

// runCheckConflicts reports repos where a local core.hooksPath shadows
// sievehook's global hook. Purely informational — always exits 0.
func runCheckConflicts(args []string) int {
	var root string
	if len(args) > 0 && isHelp(args[0]) {
		printUsage(os.Stdout)
		return 0
	}
	if len(args) > 1 || (len(args) == 1 && strings.HasPrefix(args[0], "-")) {
		fmt.Fprintln(os.Stderr, "sievehook: usage: sievehook check-conflicts [root]")
		return 2
	}
	if len(args) == 1 {
		root = args[0]
	}

	hooksDir, err := conflicts.HooksDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sievehook:", err)
		return 1
	}

	roots := conflicts.ScanRoots(root)
	fmt.Println("🔎 Scanning for repos with a conflicting local core.hooksPath...")
	fmt.Println("   Roots:", strings.Join(roots, " "))

	found := conflicts.Find(roots, hooksDir)
	for _, c := range found {
		fmt.Printf("⚠️  %s\n", c.Repo)
		fmt.Printf("    local core.hooksPath = %s  (overrides sievehook — NOT scanned)\n", c.LocalPath)
	}

	ownHooks := conflicts.FindRepoHooks(roots)
	for _, r := range ownHooks {
		fmt.Printf("ℹ️  %s\n", r.Repo)
		fmt.Printf("    own .git/hooks: %s  (sievehook forwards these; a hook not in sievehook's list is NOT run)\n", strings.Join(r.Hooks, ", "))
	}

	fmt.Println()
	if len(found) == 0 {
		fmt.Println("✅ No conflicts found under the scanned roots.")
	} else {
		fmt.Printf("%d repo(s) found with a local core.hooksPath that bypasses sievehook.\n", len(found))
		fmt.Println()
		fmt.Println("Fix: have that repo's existing hook manager also invoke the sievehook hook, e.g.")
		fmt.Println("add this line to its pre-commit script (.husky/pre-commit or equivalent):")
		fmt.Println()
		fmt.Printf("  \"%s/pre-commit\" || exit 1\n", hooksDir)
	}
	return 0
}
