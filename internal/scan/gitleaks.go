package scan

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ignoreFileName is the per-repo gitleaks suppression file.
const ignoreFileName = ".gitleaksignore"

// runGitleaks runs `gitleaks protect --staged` against the git index diff
// directly — naturally scoped to what's about to be committed, no manual
// file copy needed. --verbose prints the File/Line/RuleID for each finding
// (without it, only a "leaks found: N" count is shown); --log-level warn
// drops the routine "N commits scanned" noise; --no-color avoids raw ANSI
// escapes around --redact's REDACTED text.
//
// gitleaks is not pointed at the working tree. It always loads
// <source>/.gitleaksignore, whatever --gitleaks-ignore-path says, so an
// uncommitted ignore file there would silence the scan. Instead its source is
// an otherwise empty directory holding only the committed ignore file, and
// GIT_DIR/GIT_WORK_TREE make `git diff --staged` in that directory read this
// repository's index.
func runGitleaks(binPath, configPath, repoRoot string) (bool, error) {
	gitDir, err := gitPath(repoRoot, "--git-dir")
	if err != nil {
		return false, err
	}
	index, err := gitPath(repoRoot, "--git-path", "index")
	if err != nil {
		return false, err
	}

	emptyTree, err := exec.Command("git", "-C", repoRoot, "hash-object", "-t", "tree", os.DevNull).Output()
	if err != nil {
		return false, fmt.Errorf("git hash-object: %w", err)
	}

	source, err := os.MkdirTemp("", "sg-sievehook-gitleaks-src-*")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(source)

	warning, err := resolveIgnore(repoRoot, source)
	if err != nil {
		return false, err
	}
	if warning != "" {
		fmt.Fprintln(os.Stderr, warning)
	}

	cmd := exec.Command(binPath,
		"protect", "--staged", "--no-banner", "--verbose", "--log-level", "warn", "--no-color",
		"--config", configPath, "--source", source, "--gitleaks-ignore-path", source, "--redact",
	)
	cmd.Dir = source
	// Later entries win over anything git already set for the hook.
	cmd.Env = append(os.Environ(), "GIT_DIR="+gitDir, "GIT_WORK_TREE="+source, "GIT_INDEX_FILE="+index,
		// gitleaks parses `git diff` output and finds nothing in a coloured
		// diff, which color.ui=always or color.diff=always would produce.
		// GIT_CONFIG_PARAMETERS is how `git -c` is passed down; the last
		// entry wins, so this also overrides a `git -c ... commit`.
		"GIT_CONFIG_PARAMETERS="+strings.TrimSpace(os.Getenv("GIT_CONFIG_PARAMETERS")+" 'color.diff=false'"),
		// Likewise, a repository's .gitattributes marking a file "-diff" would
		// show it as binary. Reading attributes from the empty tree ignores
		// them (git 2.41 or later; older git ignores this variable).
		"GIT_ATTR_SOURCE="+strings.TrimSpace(string(emptyTree)))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return runPasses(cmd)
}

// gitPath returns the absolute form of a path `git rev-parse` reports for the
// repository. `--git-path index` honours GIT_INDEX_FILE, which git sets to a
// temporary index for `git commit <paths>` and `git commit -a`.
func gitPath(repoRoot string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repoRoot, "rev-parse"}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse %s: %w", strings.Join(args, " "), err)
	}
	p := strings.TrimSuffix(string(out), "\n")
	if !filepath.IsAbs(p) {
		p = filepath.Join(repoRoot, p)
	}
	return p, nil
}

// resolveIgnore decides which .gitleaksignore gitleaks may honour. Only the
// version already committed at HEAD counts: honouring the working-tree file
// would let a commit that adds an ignore entry also suppress the finding it
// is committing, and would let a file nobody has reviewed silence the scan.
//
// It writes the committed file, if there is one, into dir and returns a warning
// for the user if the working-tree file differs from it (empty otherwise). Any
// failure to read HEAD means no ignore file is honoured, which can only produce
// more findings, never fewer.
func resolveIgnore(repoRoot, dir string) (warning string, err error) {
	committed, hasCommitted := committedIgnore(repoRoot)
	if hasCommitted {
		if err := os.WriteFile(filepath.Join(dir, ignoreFileName), committed, 0o600); err != nil {
			return "", err
		}
	}

	working, err := os.ReadFile(filepath.Join(repoRoot, ignoreFileName))
	switch {
	case err != nil:
		// no working-tree file; if one is committed and was deleted, nothing
		// to warn about — the committed version is still what applies.
	case !hasCommitted:
		warning = fmt.Sprintf("sievehook: %s is not committed yet, so it is ignored for this commit. "+
			"Commit it on its own first; its entries apply from the next commit.", ignoreFileName)
	case !bytes.Equal(working, committed):
		warning = fmt.Sprintf("sievehook: %s differs from the committed version; only the committed version is honoured. "+
			"Commit your change to it on its own first.", ignoreFileName)
	}
	return warning, nil
}

// committedIgnore returns the contents of .gitleaksignore at HEAD, and whether
// it exists there. A repo with no commits yet, or no such file at HEAD, reports
// false.
func committedIgnore(repoRoot string) ([]byte, bool) {
	out, err := exec.Command("git", "-C", repoRoot, "show", "HEAD:"+ignoreFileName).Output()
	if err != nil {
		return nil, false
	}
	return out, true
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
