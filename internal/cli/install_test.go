package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHookScriptResolvesViaPATHFirst(t *testing.T) {
	script := hookScript("/home/dev/bin/sievehook")
	if !strings.HasPrefix(script, "#!/bin/sh\n") {
		t.Fatalf("hookScript() does not start with a shebang: %q", script)
	}
	if !strings.Contains(script, "command -v sievehook") {
		t.Errorf("hookScript() does not check $PATH first: %q", script)
	}
	if !strings.Contains(script, "SIEVEHOOK=sievehook") {
		t.Errorf("hookScript() does not exec the PATH-resolved sievehook: %q", script)
	}
}

func TestHookScriptFallsBackToWellKnownLocations(t *testing.T) {
	script := hookScript("")
	for _, loc := range wellKnownSievehookLocations {
		if !strings.Contains(script, shq(loc)) {
			t.Errorf("hookScript() missing fallback for %q:\n%s", loc, script)
		}
	}
}

func TestHookScriptIncludesSelfHintLast(t *testing.T) {
	script := hookScript("/home/dev/bin/sievehook")
	if !strings.Contains(script, shq("/home/dev/bin/sievehook")) {
		t.Errorf("hookScript() does not include the self-path hint:\n%s", script)
	}
}

func TestHookScriptErrorsIfNothingFound(t *testing.T) {
	script := hookScript("")
	if !strings.Contains(script, "exit 1") {
		t.Errorf("hookScript() has no failure path when sievehook can't be located:\n%s", script)
	}
}

// TestHookScriptIsValidShell exercises the generated script through the
// real shell to catch quoting mistakes that string-matching assertions
// above wouldn't: an unterminated quote or bad escape would make even the
// unreachable branches fail to parse.
func TestHookScriptIsValidShell(t *testing.T) {
	script := hookScript("/weird 'path/with spaces/sievehook")
	cmd := exec.Command("sh", "-n", "/dev/stdin")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated hook script is not valid shell: %v\n%s\n---\n%s", err, out, script)
	}
}

func TestHookScriptChainsToRepoHook(t *testing.T) {
	script := hookScript("")
	if !strings.Contains(script, "git rev-parse --git-common-dir") || !strings.Contains(script, "/hooks/pre-commit") {
		t.Errorf("pre-commit shim does not chain to repo hook:\n%s", script)
	}
	if strings.Index(script, "hook-run") > strings.Index(script, "repo_hook=") {
		t.Errorf("scan must run before chaining:\n%s", script)
	}
}

func TestForwardScriptsAreValidShell(t *testing.T) {
	for _, name := range forwardedHooks {
		cmd := exec.Command("sh", "-n", "/dev/stdin")
		cmd.Stdin = strings.NewReader(forwardScript(name))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s shim invalid: %v\n%s", name, err, out)
		}
	}
}

// TestShimsRunRepoHooks runs the real shims in a temp repo: the pre-commit
// shim (with a fake sievehook on PATH) must chain to the repo hook, a failing
// scan must block it, and a forwarding shim must exec the repo's hook.
func TestShimsRunRepoHooks(t *testing.T) {
	dir := t.TempDir()
	run := func(c *exec.Cmd) {
		t.Helper()
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c.Args, err, out)
		}
	}
	repo := filepath.Join(dir, "repo")
	run(exec.Command("git", "init", "-q", repo))
	bin := filepath.Join(dir, "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "sievehook"), []byte("#!/bin/sh\nexit ${FAKE_SCAN_RC:-0}\n"), 0o755)
	hooks := filepath.Join(repo, ".git", "hooks")
	marker := filepath.Join(dir, "marker")
	for _, n := range []string{"pre-commit", "pre-push"} {
		os.WriteFile(filepath.Join(hooks, n), []byte("#!/bin/sh\necho "+n+" >> "+marker+"\n"), 0o755)
	}
	shim := func(name, body string) *exec.Cmd {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o755)
		c := exec.Command(p)
		c.Dir = repo
		c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		return c
	}

	run(shim("pc", hookScript("")))
	run(shim("pp", forwardScript("pre-push")))
	got, _ := os.ReadFile(marker)
	if string(got) != "pre-commit\npre-push\n" {
		t.Errorf("marker = %q", got)
	}

	os.Remove(marker)
	c := shim("pc2", hookScript(""))
	c.Env = append(c.Env, "FAKE_SCAN_RC=1")
	if err := c.Run(); err == nil {
		t.Error("failing scan should fail the hook")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("repo hook ran despite failed scan")
	}

	// No repo hook: shim is a no-op success.
	os.Remove(filepath.Join(hooks, "pre-push"))
	run(shim("pp2", forwardScript("pre-push")))
}

// isolateInstall points sievehook's state, git's global config and HOME at temp
// dirs so runInstall cannot touch the real machine. It returns the sievehook home.
func isolateInstall(t *testing.T) string {
	t.Helper()
	fakeHome := t.TempDir()
	sievehookHome := filepath.Join(fakeHome, "sievehook-home")
	t.Setenv("HOME", fakeHome)
	t.Setenv("SIEVEHOOK_HOME", sievehookHome)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(fakeHome, "gitconfig"))
	return sievehookHome
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %v, want %v", path, got, want)
	}
}

func TestInstallCreatesPrivateDirsAndHooks(t *testing.T) {
	sievehookHome := isolateInstall(t)

	if rc := runInstall(nil); rc != 0 {
		t.Fatalf("runInstall = %d, want 0", rc)
	}

	hooks := filepath.Join(sievehookHome, "hooks")
	assertMode(t, sievehookHome, 0o700)
	assertMode(t, hooks, 0o700)
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push", "post-checkout"} {
		assertMode(t, filepath.Join(hooks, name), 0o700)
	}
}

func TestReinstallTightensLooseDirsAndFiles(t *testing.T) {
	sievehookHome := isolateInstall(t)
	hooks := filepath.Join(sievehookHome, "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sievehookHome, 0o755); err != nil {
		t.Fatal(err)
	}
	loose := filepath.Join(hooks, "pre-commit")
	if err := os.WriteFile(loose, []byte("old"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(loose, 0o777); err != nil {
		t.Fatal(err)
	}

	if rc := runInstall(nil); rc != 0 {
		t.Fatalf("runInstall = %d, want 0", rc)
	}

	assertMode(t, sievehookHome, 0o700)
	assertMode(t, hooks, 0o700)
	assertMode(t, loose, 0o700)
	got, err := os.ReadFile(loose)
	if err != nil || string(got) == "old" {
		t.Fatalf("pre-commit was not rewritten (err %v)", err)
	}
}

// A planted symlink at a hook path must be replaced, not written through to
// wherever it points.
func TestInstallReplacesSymlinkedHookWithoutWritingThrough(t *testing.T) {
	sievehookHome := isolateInstall(t)
	hooks := filepath.Join(sievehookHome, "hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(hooks, "pre-commit")); err != nil {
		t.Fatal(err)
	}

	if rc := runInstall(nil); rc != 0 {
		t.Fatalf("runInstall = %d, want 0", rc)
	}

	if got, _ := os.ReadFile(victim); string(got) != "untouched" {
		t.Fatalf("install wrote through the symlink: victim = %q", got)
	}
	info, err := os.Lstat(filepath.Join(hooks, "pre-commit"))
	if err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("pre-commit should be a regular file after install (err %v, mode %v)", err, info.Mode())
	}
}

func TestReplacedHooksPathWarning(t *testing.T) {
	for _, previous := range []string{"", "/home/x/.sievehook/hooks"} {
		if got := replacedHooksPathWarning(previous, "/home/x/.sievehook/hooks"); got != "" {
			t.Errorf("previous %q: unexpected warning %q", previous, got)
		}
	}
	got := replacedHooksPathWarning("/home/x/my hooks", "/home/x/.sievehook/hooks")
	if !strings.Contains(got, "core.hooksPath '/home/x/my hooks'") {
		t.Errorf("warning does not say how to restore the old value: %q", got)
	}
}
