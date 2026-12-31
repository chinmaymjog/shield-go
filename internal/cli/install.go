package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/chinmaymjog/sievehook/internal/conflicts"
	"github.com/chinmaymjog/sievehook/internal/engines"
)

// wellKnownSievehookLocations are absolute paths checked, in order, by the
// generated hook script when "sievehook" isn't resolvable via $PATH — GUI git
// clients (Tower, SourceTree, VS Code, Finder-launched apps) commonly run
// hooks with a minimal PATH that excludes Homebrew's bin dir.
var wellKnownSievehookLocations = []string{
	"/opt/homebrew/bin/sievehook",              // Homebrew, Apple Silicon
	"/usr/local/bin/sievehook",                 // Homebrew, Intel mac / generic
	"/home/linuxbrew/.linuxbrew/bin/sievehook", // Linuxbrew
}

// runInstall wires sievehook into git as a global pre-commit hook: writes a
// hook script under sievehook's hooks dir and points git's global
// core.hooksPath at it. It applies to current and future repos without per-repo
// setup, except those that set a local core.hooksPath.
// Safe to re-run any time (e.g. after upgrading sievehook).
func runInstall(args []string) int {
	if code, done := rejectArgs("install", args); done {
		return code
	}
	hooksDir, err := conflicts.HooksDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sievehook:", err)
		return 1
	}
	// Git executes everything in this directory on every commit in every repo,
	// so write access to it is code execution. Keep it, and the state directory
	// above it, private to the current user.
	home, err := engines.Home()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sievehook:", err)
		return 1
	}
	for _, dir := range []string{home, hooksDir} {
		if err := engines.SecureDir(dir); err != nil {
			fmt.Fprintln(os.Stderr, "sievehook: could not secure", dir, ":", err)
			return 1
		}
	}

	hookPath := filepath.Join(hooksDir, "pre-commit")
	if err := writeHook(hookPath, hookScript(selfPathHint())); err != nil {
		fmt.Fprintln(os.Stderr, "sievehook: could not write", hookPath, ":", err)
		return 1
	}

	for _, name := range forwardedHooks {
		shimPath := filepath.Join(hooksDir, name)
		shim := forwardScript(name)
		if name == "commit-msg" || name == "pre-push" {
			shim = denylistForwardScript(name, selfPathHint())
		}
		if err := writeHook(shimPath, shim); err != nil {
			fmt.Fprintln(os.Stderr, "sievehook: could not write", shimPath, ":", err)
			return 1
		}
	}

	previous, _ := currentGlobalHooksPath()
	if err := exec.Command("git", "config", "--global", "core.hooksPath", hooksDir).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "sievehook: could not set git core.hooksPath:", err)
		return 1
	}

	if warning := replacedHooksPathWarning(previous, hooksDir); warning != "" {
		fmt.Fprintln(os.Stderr, warning)
	}
	fmt.Println("✅ sievehook installed.")
	fmt.Println("   core.hooksPath =", hooksDir)
	fmt.Println("   `git commit` is now scanned in your repos, except those with their own core.hooksPath.")
	fmt.Println("   Not scanned: cherry-pick, rebase, revert, clean merges and commit --no-verify.")
	fmt.Println()

	// core.hooksPath is the LOWEST-precedence git hook setting: any repo
	// with its own local core.hooksPath (Husky, lint-staged, etc.) silently
	// overrides this global one. Surface known conflicts right away.
	// Non-fatal — install still succeeds either way.
	runCheckConflicts(nil)
	return 0
}

// replacedHooksPathWarning tells the user that install overwrote a global
// core.hooksPath of their own, which `sievehook uninstall` will not restore.
func replacedHooksPathWarning(previous, ours string) string {
	if previous == "" || previous == ours {
		return ""
	}
	return fmt.Sprintf("⚠️  Global core.hooksPath was %q; it now points at sievehook, so hooks there no longer run.\n"+
		"   `sievehook uninstall` does not restore it. To go back: git config --global core.hooksPath %s",
		previous, shq(previous))
}

// hookScript is the pre-commit script installed at <hooksDir>/pre-commit.
// It's a plain, readable POSIX script (not a symlink to the sievehook binary,
// and not a path baked in via a symlink-resolved os.Executable()) so a
// developer can `cat` it to see exactly what runs, and so it keeps working
// across a `brew upgrade` — resolving through Homebrew's symlink into a
// specific Cellar version's path would break the moment `brew cleanup`
// removes that old version. selfHint, if non-empty, is tried last: a
// best-effort extra location for non-Homebrew installs (e.g. a local
// `go build` whose output directory isn't on PATH or in the list above).
func hookScript(selfHint string) string {
	return fmt.Sprintf(`#!/bin/sh
# Installed by "sievehook install". Resolves the sievehook binary robustly:
# $PATH first (the common case for terminal-driven commits), then a short
# list of well-known install locations for GUI git clients that run hooks
# with a minimal PATH. Runs the deny-list check (a no-op unless configured),
# then the scan, then chains to the repo's own pre-commit hook (core.hooksPath
# would otherwise silently disable it).
%s
if [ -z "$SIEVEHOOK" ]; then
  echo "sievehook: could not locate the sievehook binary (checked \$PATH and common install locations)." >&2
  echo "sievehook: re-run 'sievehook install', or make sure sievehook is on \$PATH, then retry the commit." >&2
  exit 1
fi
"$SIEVEHOOK" denylist hook pre-commit
[ "$?" -eq 1 ] && exit 1
"$SIEVEHOOK" hook-run "$@" || exit $?
repo_hook="$(git rev-parse --git-common-dir 2>/dev/null)/hooks/pre-commit"
if [ -f "$repo_hook" ] && [ -x "$repo_hook" ]; then
  exec "$repo_hook" "$@"
fi
exit 0
`, sievehookLookup(selfHint))
}

// sievehookLookup returns the shell snippet that sets $SIEVEHOOK to the sievehook binary
// (empty if it cannot be found): $PATH first, then well-known locations, then a
// best-effort hint for non-Homebrew installs such as a local `go build`.
func sievehookLookup(selfHint string) string {
	candidates := append(append([]string{}, wellKnownSievehookLocations...), selfHint)

	var fallback strings.Builder
	for _, c := range candidates {
		if c == "" {
			continue
		}
		fmt.Fprintf(&fallback, "[ -z \"$SIEVEHOOK\" ] && [ -x %s ] && SIEVEHOOK=%s\n", shq(c), shq(c))
	}
	return fmt.Sprintf(`SIEVEHOOK=
if command -v sievehook >/dev/null 2>&1; then
  SIEVEHOOK=sievehook
else
%s
fi`, fallback.String())
}

// denylistForwardScript returns the shim for commit-msg and pre-push: it runs the
// deny-list check, then forwards to the repo's own hook of the same name. Only an
// exit code of 1 from sievehook blocks; a missing or older sievehook is ignored here
// (the pre-commit hook already reports a missing binary). pre-push reads stdin
// twice (the check and the repo hook), so it is buffered in a temp file.
func denylistForwardScript(name, selfHint string) string {
	if name == "pre-push" {
		return fmt.Sprintf(`#!/bin/sh
# Installed by "sievehook install": checks outgoing commits against the deny-list,
# then forwards to the repo's own pre-push hook, which a global core.hooksPath
# would otherwise silently disable.
%s
tmp="$(mktemp)"
cat > "$tmp"
if [ -n "$SIEVEHOOK" ]; then
  "$SIEVEHOOK" denylist hook pre-push "$@" < "$tmp"
  if [ "$?" -eq 1 ]; then rm -f "$tmp"; exit 1; fi
fi
repo_hook="$(git rev-parse --git-common-dir 2>/dev/null)/hooks/pre-push"
if [ -f "$repo_hook" ] && [ -x "$repo_hook" ]; then
  "$repo_hook" "$@" < "$tmp"
  rc=$?
  rm -f "$tmp"
  exit $rc
fi
rm -f "$tmp"
exit 0
`, sievehookLookup(selfHint))
	}
	return fmt.Sprintf(`#!/bin/sh
# Installed by "sievehook install": checks the commit message against the deny-list,
# then forwards to the repo's own %[2]s hook, which a global core.hooksPath would
# otherwise silently disable.
%[1]s
if [ -n "$SIEVEHOOK" ]; then
  "$SIEVEHOOK" denylist hook %[2]s "$@"
  [ "$?" -eq 1 ] && exit 1
fi
repo_hook="$(git rev-parse --git-common-dir 2>/dev/null)/hooks/%[2]s"
if [ -f "$repo_hook" ] && [ -x "$repo_hook" ]; then
  exec "$repo_hook" "$@"
fi
exit 0
`, sievehookLookup(selfHint), name)
}

// forwardedHooks are the standard git hooks (other than pre-commit, which
// runs the scan) for which sievehook installs a thin shim. With a global
// core.hooksPath git ignores <repo>/.git/hooks entirely, so each shim
// forwards to the repo's own hook of the same name.
var forwardedHooks = []string{
	"applypatch-msg", "pre-applypatch", "post-applypatch",
	"prepare-commit-msg", "commit-msg", "post-commit",
	"pre-merge-commit", "post-merge", "pre-rebase", "post-rewrite",
	"post-checkout", "pre-push", "pre-auto-gc", "reference-transaction",
	"push-to-checkout",
}

// fsmonitor-watchman and post-index-change are deliberately not forwarded: an
// fsmonitor hook that prints nothing tells git no files changed, so a shim
// without a repo hook behind it could hide modifications from git status.

// forwardScript returns a shim that execs the repo's own hook <name>, if
// present and executable. exec keeps stdin (pre-push, post-rewrite) and
// the exit status intact.
func forwardScript(name string) string {
	return fmt.Sprintf(`#!/bin/sh
# Installed by "sievehook install": forwards to the repo's own %[1]s hook,
# which a global core.hooksPath would otherwise silently disable.
repo_hook="$(git rev-parse --git-common-dir 2>/dev/null)/hooks/%[1]s"
if [ -f "$repo_hook" ] && [ -x "$repo_hook" ]; then
  exec "$repo_hook" "$@"
fi
exit 0
`, name)
}

// shq shell-quotes s for safe embedding in the generated hook script.
func shq(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// selfPathHint returns the running sievehook binary's path as reported by
// os.Executable(), or "" if it can't be determined. Best-effort only — see
// hookScript's doc comment for why this isn't symlink-resolved.
func selfPathHint() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// writeHook installs a hook script at path with mode 0700, replacing whatever
// is there. It writes a temp file in the same directory and renames it into
// place, so a pre-existing file is replaced outright — never written through,
// which matters if it was a symlink — and its old owner and mode do not
// survive a re-install.
func writeHook(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(0o700); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}
