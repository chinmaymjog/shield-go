# Hook conflicts

## Local hooksPath conflicts

`core.hooksPath` is git's lowest-precedence hook setting: any repo with its
own **local** `core.hooksPath` (most commonly set by Husky or another
JS-based hook manager) silently overrides sievehook's global one for that repo
— no error, no warning, nothing in the commit output to indicate it's not
being scanned.

```sh
sievehook check-conflicts [root]
```

scans for exactly this (`sievehook install` also runs it automatically right
after installing). With no argument it walks a handful of common developer
directories under `$HOME` (`repos`, `src`, `work`, `workspace`); pass an
explicit root to scope it, or set `SIEVEHOOK_DEEP_CONFLICT_SCAN=true` to
walk the whole home directory. If it finds a conflict, the fix is to have
that repo's existing hook manager also invoke sievehook's hook — `sievehook
check-conflicts` prints the exact line to add (e.g. to `.husky/pre-commit`)
for each conflicting repo it finds.

sievehook cannot warn you at commit time: in such a repo its hook never runs. A
repo that adds an override after install is only found the next time you run the
check. To run it daily, add this line with `crontab -e`, replacing
`/path/to/sievehook` with the output of `command -v sievehook`:

```text
0 10 * * * /path/to/sievehook check-conflicts | grep -B1 'NOT scanned' > "$HOME/.sievehook-conflicts"
```

Then add this to your shell profile, so a new terminal lists any unscanned repo:

```sh
[ -s "$HOME/.sievehook-conflicts" ] && cat "$HOME/.sievehook-conflicts"
```

The check covers the same directories as above; pass a root if your repos live
elsewhere.

## Repos' own `.git/hooks`

Once a global `core.hooksPath` is set, git ignores each repo's own
`.git/hooks/` directory. To avoid silently disabling hooks such as the
`pre-commit` framework, git-lfs (`pre-push`, `post-checkout`, ...) or a
`commit-msg` hook, `sievehook install` handles them for you:

- the `pre-commit` shim runs the scan first and, only if it passes, chains
  to `$(git rev-parse --git-common-dir)/hooks/pre-commit` when executable;
- thin shims for the other standard hook names exec
  `.git/hooks/<name>` when it is present and executable; repos without
  their own hooks behave exactly as before.

`sievehook check-conflicts` also lists repos that have executable, non-`.sample`
files in `.git/hooks` (informational). Re-run `sievehook install` after
upgrading to get the new shims.
