package scan

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "present.txt")
	if err := os.WriteFile(present, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !fileExists(present) {
		t.Errorf("fileExists(%q) = false, want true", present)
	}
	if fileExists(filepath.Join(dir, "absent.txt")) {
		t.Error("fileExists() = true for a file that doesn't exist")
	}
}

// commitFile stages and commits name with content, with a fixed identity so
// the test does not depend on the machine's git config.
func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	stageFile(t, dir, name, content)
	out, err := exec.Command("git", "-C", dir,
		"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
		"commit", "-q", "--no-verify", "-m", "add "+name).CombinedOutput()
	if err != nil {
		t.Fatalf("git commit failed: %v\n%s", err, out)
	}
}

func TestResolveIgnore(t *testing.T) {
	const committedEntries = "aaaa:file:rule:1\n"

	// resolve runs resolveIgnore into a fresh dir and returns what gitleaks
	// would be given there ("" if nothing).
	resolve := func(t *testing.T, repo string) (honoured, warning string) {
		t.Helper()
		dir := t.TempDir()
		warning, err := resolveIgnore(repo, dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(dir, ignoreFileName))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(got), warning
	}

	t.Run("no ignore file anywhere", func(t *testing.T) {
		dir := initTestRepo(t)
		commitFile(t, dir, "a.txt", "x")
		if got, warning := resolve(t, dir); got != "" || warning != "" {
			t.Fatalf("got honoured=%q warning=%q, want both empty", got, warning)
		}
	})

	t.Run("uncommitted file is not honoured and warns", func(t *testing.T) {
		dir := initTestRepo(t)
		commitFile(t, dir, "a.txt", "x")
		stageFile(t, dir, ".gitleaksignore", committedEntries)
		if got, warning := resolve(t, dir); got != "" || warning == "" {
			t.Fatalf("got honoured=%q warning=%q, want nothing and a warning", got, warning)
		}
	})

	t.Run("first commit with a staged ignore file is not honoured", func(t *testing.T) {
		dir := initTestRepo(t) // no HEAD yet
		stageFile(t, dir, ".gitleaksignore", committedEntries)
		if got, warning := resolve(t, dir); got != "" || warning == "" {
			t.Fatalf("got honoured=%q warning=%q, want nothing and a warning", got, warning)
		}
	})

	t.Run("committed and unchanged is honoured silently", func(t *testing.T) {
		dir := initTestRepo(t)
		commitFile(t, dir, ".gitleaksignore", committedEntries)
		if got, warning := resolve(t, dir); got != committedEntries || warning != "" {
			t.Fatalf("got honoured=%q warning=%q", got, warning)
		}
	})

	t.Run("working-tree edits are ignored and warn", func(t *testing.T) {
		dir := initTestRepo(t)
		commitFile(t, dir, ".gitleaksignore", committedEntries)
		stageFile(t, dir, ".gitleaksignore", committedEntries+"bbbb:other:rule:2\n")
		if got, warning := resolve(t, dir); got != committedEntries || warning == "" {
			t.Fatalf("got honoured=%q warning=%q; the edited entry must not apply", got, warning)
		}
	})
}

// gitleaks always loads <source>/.gitleaksignore, so neither its source nor
// its working directory may be the repository. The fake engine reports what it
// was given and what `git diff --staged` shows from there.
func TestRunGitleaksIsolatesSource(t *testing.T) {
	repo := initTestRepo(t)
	stageFile(t, repo, ".gitleaksignore", "uncommitted:entry\n")
	stageFile(t, repo, "staged.txt", "x")

	// A coloured diff would hide every finding from gitleaks.
	gitRun(t, repo, "config", "color.diff", "always")

	out := filepath.Join(t.TempDir(), "seen")
	fake := filepath.Join(t.TempDir(), "gitleaks")
	script := "#!/bin/sh\n{ pwd -P; ls -A; git diff --staged --name-only .; git diff --staged . | grep -c \"$(printf '\\033')\"; true; } > '" + out + "'\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	if ok, err := runGitleaks(fake, "unused.toml", repo); !ok || err != nil {
		t.Fatalf("runGitleaks() = %v, %v", ok, err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(got)), "\n")
	resolved, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if lines[0] == resolved {
		t.Error("gitleaks ran inside the repository")
	}
	// The last line counts diff lines containing an escape character.
	if want := []string{".gitleaksignore", "staged.txt", "0"}; !slices.Equal(lines[1:], want) {
		t.Errorf("gitleaks saw %q, want only the uncoloured staged diff %q and no ignore file on disk", lines[1:], want)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}
