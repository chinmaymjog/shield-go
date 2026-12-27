# sievehook

A git pre-commit hook that scans staged changes for secrets — API keys,
tokens, credentials — using [gitleaks](https://github.com/gitleaks/gitleaks)
and [trufflehog](https://github.com/trufflesecurity/trufflehog), before
they ever reach a commit.

Ships as a single static Go binary with no runtime dependencies beyond git
itself. It installs **once per machine**, not once per repo: `sievehook
install` points git's global `core.hooksPath` at a hook script sievehook
writes, so every repository on that machine — current and future clones —
gets scanned automatically. There's no `.pre-commit-config.yaml`, no
per-repo setup, nothing for a consumer repo to opt into or maintain.

> **Renamed from shield in v0.4.0.** The old names are not read any more. If you
> installed shield, do this before installing sievehook:
>
> ```sh
> shield uninstall
> brew uninstall chinmaymjog/homebrew-shield/shield
> brew untap chinmaymjog/homebrew-shield
> mv ~/.config/shield ~/.config/sievehook   # only if you use the deny-list
> ```
>
> Without the `mv`, **the deny-list guard is silently off**. Also rename any
> `SHIELD_*`, `SOURCEGUARD_SHIELD_HOME` or `SG_SHIELD_*` variables, and update
> Husky hooks or `crontab` lines that mention `shield`.

**Platforms:** macOS and Linux, `amd64`/`arm64`. No Windows build —
goreleaser only cross-compiles `darwin`/`linux` (see
[`.goreleaser.yaml`](.goreleaser.yaml)).

## Requirements

- macOS or Linux, `amd64` or `arm64`, with `git` (2.41 or later closes the
  `.gitattributes` gap described under [Troubleshooting](#troubleshooting)).
- Network access to `github.com` on the first commit, to download the two
  engines. That first scan can take 30 seconds or more; later ones use the cache.
- [Homebrew](https://brew.sh) for the recommended route (not needed for the
  [manual one](#without-homebrew)).

## Install

### Homebrew

```sh
brew tap chinmaymjog/tap
brew trust chinmaymjog/tap
brew install chinmaymjog/tap/sievehook
sievehook install
```

`brew trust` is required once by newer Homebrew versions. If yours says it is an
unknown command, skip that line.

### Without Homebrew

Set `VERSION` to the [latest release](https://github.com/chinmaymjog/sievehook/releases/latest)
(without the `v`):

```sh
VERSION=X.Y.Z
OS=$(uname -s | tr '[:upper:]' '[:lower:]')
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
BASE=https://github.com/chinmaymjog/sievehook/releases/download/v$VERSION
curl -fsSLO "$BASE/sievehook_${VERSION}_${OS}_${ARCH}.tar.gz"
curl -fsSLO "$BASE/checksums.txt"
grep "_${OS}_${ARCH}.tar.gz$" checksums.txt | shasum -a 256 -c -
tar -xzf "sievehook_${VERSION}_${OS}_${ARCH}.tar.gz" sievehook
sudo install -m 755 sievehook /usr/local/bin/sievehook
sievehook install
```

Stop if the `shasum` line does not say `OK`. See
[Verifying a release](#verifying-a-release) for the stronger checks.

### What `sievehook install` changes

It sets git's **global** `core.hooksPath` to `~/.sievehook/hooks` and
writes the hook scripts there. If you already had a global `core.hooksPath`, it
is replaced: sievehook prints the old value and the command to restore it, and
those hooks do not run while sievehook is installed.

## Check that it works

In a throwaway repository, commit a fake token (random, so it is not a real
credential):

```sh
git init sievehook-test && cd sievehook-test
printf 'GITHUB_TOKEN=ghp_%s\n' "$(openssl rand -hex 18)" > config.env
git add config.env
git commit -m "should be blocked"
```

The commit must fail, ending with
`sievehook: potential secret(s) detected. Commit blocked.` If it
succeeds, see [Troubleshooting](#troubleshooting). Then delete the directory:

```sh
cd .. && rm -rf sievehook-test
```

From then on every `git commit` scans what is staged. A clean commit prints one
`scanning N staged file(s)` line and goes through.

## Upgrade

With Homebrew:

```sh
brew update
brew upgrade chinmaymjog/tap/sievehook
sievehook install
```

Without Homebrew, repeat the [manual install](#without-homebrew) with the new
`VERSION`. Run `sievehook install` again in both cases, so the hook scripts match
the new binary.

Releases up to and including v0.3.0 can miss secrets in two cases: an
uncommitted `.gitleaksignore` suppresses findings, and `color.ui=always` or
`color.diff=always` in git config stops gitleaks seeing anything. Upgrade to a
later release; `sievehook version` shows yours.

## Uninstall

Run `sievehook uninstall` **first**, while `sievehook` is still installed:

```sh
sievehook uninstall
brew uninstall chinmaymjog/tap/sievehook
brew untap chinmaymjog/tap
```

Without Homebrew, replace the two `brew` lines with
`sudo rm /usr/local/bin/sievehook`.

`sievehook uninstall` unsets `core.hooksPath` (only if it still points at sievehook)
and removes the hook scripts and cached engines. It does not restore an earlier
`core.hooksPath`, and it leaves your deny-list file
(`~/.config/sievehook/denylist`) for you to delete.

## Configuration

Nothing needs configuring. These are the knobs:

| Setting | Effect |
| --- | --- |
| `.gitleaksignore` in a repo | Suppresses listed gitleaks findings, once committed. See [False positives](#false-positives). |
| `~/.config/sievehook/denylist` | Private terms to block. See [Deny-list guard](#deny-list-guard). |
| `SIEVEHOOK_DENYLIST_FILE` | Use a different deny-list file. Otherwise `$XDG_CONFIG_HOME/sievehook/denylist`, then `~/.config/sievehook/denylist`. |
| `SIEVEHOOK_HOME` | Where hooks and engines live (default `~/.sievehook`). It must be set both for `sievehook install` and in every environment that commits, so put it in your shell profile. |
| `SIEVEHOOK_DEEP_CONFLICT_SCAN=true` | Make `sievehook check-conflicts` walk the whole home directory. |

The detection rules and engine versions are built into the binary; changing
them means building your own (see [Forking](#forking-this-for-your-own-org)).

### False positives

For a gitleaks finding that is not a secret, either:

- add the `Fingerprint:` line from the output to `.gitleaksignore` at the top of
  the repository, commit that file **on its own**, then commit the rest; or
- put a `gitleaks:allow` comment on the line. This applies immediately, in the
  same commit, so look for it in code review.

A trufflehog finding is a *verified* credential: the provider accepted it.
Rotate or revoke it.

## Troubleshooting

| Symptom | Cause and fix |
| --- | --- |
| A commit with a fake token succeeds | Check `git config --show-origin core.hooksPath` inside that repo. A repo-level value (Husky and similar) overrides sievehook: see [Local hooksPath conflicts](#local-hookspath-conflicts). No value at all: run `sievehook install`. Also make sure the fake token has the right [shape](#what-sievehook-catches-and-what-it-wont). |
| `sievehook: could not locate the sievehook binary` on every commit | sievehook was removed without `sievehook uninstall`. Reinstall it, or undo by hand: `git config --global --unset core.hooksPath && rm -rf ~/.sievehook` |
| `sievehook: failed to prepare gitleaks` or `trufflehog` | The download failed. Check access to `github.com` (`HTTPS_PROXY` is honoured) and commit again. A checksum mismatch installs nothing, on purpose. |
| trufflehog fails with no finding | It could not run or reach a provider; check the network and commit again. |
| Other hooks stopped running after `sievehook install` | Run `git config --global core.hooksPath`. Sievehook forwards each repo's own `.git/hooks`, but not a previous global hooks directory. |

`git commit --no-verify` skips the hook altogether. With git older than 2.41, a
`.gitattributes` entry such as `*.env -diff` also hides those files from
gitleaks.

## Verifying a release

Each release publishes `checksums.txt`, a keyless [cosign](https://github.com/sigstore/cosign)
signature for it (`checksums.txt.sigstore.json`), a per-archive SBOM, and a
GitHub build-provenance attestation. To check a download (replace `X.Y.Z`):

```sh
gh release download vX.Y.Z -R chinmaymjog/sievehook \
  -p checksums.txt -p checksums.txt.sigstore.json -p 'sievehook_X.Y.Z_*.tar.gz'

# 1. checksums.txt was signed by this repo's release workflow
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/chinmaymjog/sievehook/.github/workflows/release.yml@refs/tags/vX.Y.Z" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

# 2. your archive matches checksums.txt (use `shasum -a 256 -c` on macOS)
sha256sum -c --ignore-missing checksums.txt

# 3. the archive was built by that workflow from this repo
gh attestation verify sievehook_X.Y.Z_linux_amd64.tar.gz -R chinmaymjog/sievehook
```

Releases published before signing was added (up to and including v0.3.0)
have only `checksums.txt`.

Releases up to and including v0.3.1 were published as `shield`: their files are
named `shield_*`, and v0.3.1 is signed under the `shield-go` repository name, so
the commands above do not match them.

For what sievehook does and does not defend against, see the
[threat model](docs/threat-model.md).

## How scanning works

On each `git commit`, the installed hook runs `sievehook hook-run`, which:

1. Exits immediately (no download, no scan) if there's nothing staged, or
   if you're not inside a git repo at all.
2. Downloads and caches gitleaks/trufflehog on first use — see
   [Engine versions](#engine-versions-gitleaks--trufflehog) below.
3. Runs `gitleaks protect --staged` against the git index diff, from an empty
   directory, so nothing in your working tree can configure or silence it.
4. Snapshots the staged files (as they are in the index, not the working
   tree) into a temp directory and runs `trufflehog filesystem
   --only-verified` against it — trufflehog has no staged-diff mode, so
   this scopes it to exactly what's about to be committed.
5. Blocks the commit (non-zero exit) if either tool reports a finding.

Only what's staged in *this* commit is scanned — pre-existing secrets
elsewhere in a repo's history are out of scope for a pre-commit hook by
design; that's a job for a separate history/continuous scanner.

A gitleaks false positive can be suppressed (see
[False positives](#false-positives)). Only the version of `.gitleaksignore`
**already committed at `HEAD`** is honoured, so an entry never suppresses a
finding in the same commit that adds it. If the working-tree copy differs from
`HEAD`, sievehook warns and uses the committed one.

## What sievehook catches (and what it won't)

Detection is **shape- and verification-based, not "does this look like a
secret to a human."** That's a deliberate precision-over-recall choice to
keep false-positive noise low enough that people don't start ignoring
blocked commits. In practice:

**Catches:**
- Real credentials matching a known token format — AWS, GitHub, Stripe,
  GitLab, private key blocks, and everything else in gitleaks' default
  ruleset, plus a couple of gaps we've had to close ourselves (see below).
- Any credential trufflehog can *verify* still works against the live
  provider — regardless of format, since it doesn't rely on shape at all.
- `password`/`passwd`/`pass`/`secret`-named assignments, including
  compound names like `MYSQL_PASSWORD` or `APP_SECRET`
  ([`internal/scan/gitleaks.toml`](internal/scan/gitleaks.toml)).
- Connection strings with embedded credentials — a `user:password@host`
  segment inside a Postgres/MySQL/MongoDB/Redis/AMQP-scheme URL — which
  gitleaks' own default ruleset doesn't cover at all.

**Won't catch:**
- A fake token in the wrong shape for what it's pretending to be — wrong
  length, or characters the real format doesn't allow (e.g. a GitHub token
  needs exactly 36 characters after `ghp_`; a GitLab PAT is `glpat-` + 20
  alphanumeric characters with no punctuation). This is the single most
  common cause of "sievehook missed my test secret" — the test value itself
  wasn't shaped like a real one.
- Low-entropy/placeholder-looking values — `abcdefghijklmnop...`,
  repeated characters, sequential digits. Real key material is random;
  several rules (private keys, AWS keys, generic API keys) gate on entropy
  specifically to avoid flagging obvious placeholder text.
- Well-known documented example credentials, e.g. AWS's own
  `AKIAIOSFODNN7EXAMPLE` — intentionally allowlisted so copying an
  official SDK example doesn't block a commit.
- An arbitrary secret-shaped value under a variable name that isn't
  `password`/`secret`/a recognized vendor's format — e.g. `t1 = "..."` or
  a made-up `api_key_...` prefix with no real provider behind it. gitleaks
  does have a generic API-key rule, but it's still name/shape-gated, not a
  catch-all for "any high-entropy string, anywhere."
- Secrets already committed to history before sievehook was installed —
  pre-commit only ever sees what's staged in *this* commit (see
  [How scanning works](#how-scanning-works) above); that's a different
  tool's job.

**If you're testing this yourself**, use a realistically-shaped fake (the
correct prefix and length for whatever you're impersonating) rather than
an arbitrary string — that's what actually exercises detection. A real
miss on a realistically-shaped, reasonably-random fake secret is a bug;
please report it. A miss on a malformed or placeholder-looking one is
usually working as intended — this section is why.

## Deny-list guard

Secrets are not the only thing that should stay out of a repository: internal
project names, customer names, addresses and similar terms can matter just as
much. The deny-list guard blocks any commit or push that adds a term from a
private list. It is off until you create the list.

```sh
sievehook install            # also installs the commit-msg and pre-push shims
sievehook denylist init      # writes ~/.config/sievehook/denylist, mode 600
```

Edit that file. It lives outside every repository and must stay private:

```text
# where the guard applies: a remote URL and/or a repository path
remote: github\.com[:/]yourname/
path: /repos/personal/

# the terms: Go (RE2) regular expressions, case-insensitive; \b marks a word boundary
\bprojectcodename
customername
```

- **Scope is required.** Without a `remote:` or `path:` line the guard does
  nothing, so repositories where the terms are normal are never affected. A
  repo is in scope when a remote URL or its path matches. A push is checked when
  its destination URL matches.
- **What is checked.** `pre-commit`: staged added lines, staged file paths, and
  the author and committer identity. `commit-msg`: the message. `pre-push`: every
  outgoing commit (identity, message, paths, added lines), including commits made
  with `--no-verify`.
- **Matches are never printed.** Findings are `path:line` or a commit hash, and a
  path that itself matches is shown as `[path hidden]`, so the terms do not end up
  in scrollback or logs.
- **Fails closed on a broken file.** An invalid pattern blocks the commit with a
  message that does not repeat the pattern; a missing file means "not configured".
- **Lock files and SVGs are skipped**, since hashes cause accidental matches.
- `sievehook denylist status` shows the effective config and whether the guard is
  active in the current repo; `sievehook denylist check` audits a repo's whole local
  history by hand.

Like any local hook, it can be skipped (`git push --no-verify`). Pair it with a
server-side check for a backstop.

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

## Engine versions (gitleaks / trufflehog)

Nothing needs to be pre-installed — gitleaks and trufflehog are downloaded
on demand, not expected to already be on the machine or on `$PATH`.

The exact trusted version of each tool is pinned in
[`internal/engines/spec.go`](internal/engines/spec.go) — hardcoded in the
sievehook source, not a config file read at runtime. `sievehook`'s own version
*is* the pin: bumping an engine version means editing `spec.go` and cutting
a new sievehook release.

The first `hook-run` after a fresh install (or after a sievehook version bump
that changes a pin) downloads that version once and caches it at
`~/.sievehook/bin/<tool>-<version>-<os>-<arch>`; every commit
after that reuses the cached binary with no network call. Downloads are
checksum-verified against a trust anchor baked into `spec.go` before
anything is extracted or executed — see the comments in
[`internal/engines/download.go`](internal/engines/download.go) for exactly
what's verified and why it fails closed on any mismatch.

Caching is keyed by version. After a pin bump, the first commit downloads
the new version, and any other cached versions of that engine are deleted
automatically — the cache only ever holds the versions the installed sievehook
actually uses. `sievehook uninstall` clears the whole cache.

## Forking this for your own org

Sievehook has no dependency on any other repo and no assumptions baked in
about who's using it — forking it to run against your own repos, under
your own name, with your own rules, is the expected way to adopt it beyond
personal use. Things you'll likely want to change:

- **Your own Homebrew tap.** Update `brews.repository` (owner/name) in
  [`.goreleaser.yaml`](.goreleaser.yaml) to your own tap repo, and
  `release.github` to your own GitHub repo. CI needs a `GITHUB_TOKEN` (repo
  scope) and a `HOMEBREW_TAP_TOKEN` (repo-scope PAT on the tap repo) — see
  [`.github/workflows/release.yml`](.github/workflows/release.yml).
- **Your own detection ruleset.** The gitleaks config is embedded straight
  into the binary from
  [`internal/scan/gitleaks.toml`](internal/scan/gitleaks.toml) (see
  [`internal/scan/config.go`](internal/scan/config.go)) — edit it and cut a
  release; there's nothing to configure at runtime.
- **Your own engine version pins**, if you want a newer/older
  gitleaks/trufflehog than the versions this repo currently trusts — see
  [Engine versions](#engine-versions-gitleaks--trufflehog) above.
- **The module path**, if you want `go install`/imports to point at your
  fork rather than `github.com/chinmaymjog/sievehook` — update `go.mod` and
  the import paths under `internal/`.
- **`SIEVEHOOK_HOME`**, if you don't want the default
  `~/.sievehook` state directory — every command in this repo
  reads it from that one env var (`internal/engines/home.go`), so it's a
  single override point, useful for testing without touching a real
  machine's global git config (see [Development](#development) below).

None of this requires touching the install/uninstall/scan logic itself —
it's all either a config value or a file swap.

## Development

```sh
go build -o bin/sievehook ./cmd/sievehook
go vet ./...
go test ./...
```

To exercise `install`/`uninstall` without touching your real machine's
global git config or `~/.sievehook`, sandbox both:

```sh
export GIT_CONFIG_GLOBAL=$(mktemp)          # isolates git's global config
export SIEVEHOOK_HOME=$(mktemp -d) # isolates sievehook's state dir
./bin/sievehook install
# ...test...
./bin/sievehook uninstall
```

## Testing

[`.github/workflows/e2e.yml`](.github/workflows/e2e.yml) runs on disposable
macOS and Ubuntu runners:

- builds the pull request's code, installs it as the global hook and checks that
  real commits are blocked and allowed ([`scripts/e2e.sh`](scripts/e2e.sh));
- installs that code with `brew`;
- installs the **published** release both ways described above, then blocks a
  commit, upgrades and uninstalls. This job also runs weekly.

What is faked: the credentials are random strings, so trufflehog's live
verification never finds anything and the blocks come from gitleaks and the
deny-list. The pull-request `brew` job uses a temporary local tap and locally
built, unsigned archives in place of a GitHub release. Publishing a release is
not tested.

## Releasing

Release tags cannot be moved or deleted, and published releases are immutable.
If anything fails after the release is published, fix it and release the next
patch version; do not re-run the old tag.

Push a `vX.Y.Z` tag to `main`. A GitHub Actions workflow runs
[goreleaser](https://goreleaser.com) (see
[`.goreleaser.yaml`](.goreleaser.yaml)), which cross-builds
`darwin`/`linux` × `amd64`/`arm64` binaries, publishes a GitHub Release
with the archives attached, and pushes the matching `Formula/sievehook.rb` to
the configured Homebrew tap. Before publishing anything, the workflow runs the
tests and checks that `HOMEBREW_TAP_TOKEN` can still reach the tap. The tap's
`main` is protected, so that token must belong to one of its admins.

## Commands

- `sievehook install` — set up sievehook as the global git pre-commit hook
  (`core.hooksPath` + hook script). Run once per machine after
  `brew install`; safe to re-run any time (e.g. after upgrading sievehook).
- `sievehook uninstall` — reverse `sievehook install`: unset `core.hooksPath`
  (only if it's still sievehook's own — a hooksPath you've since pointed
  elsewhere is left untouched) and remove `~/.sievehook`.
- `sievehook hook-run` — run as the git pre-commit hook (scans staged files).
  Invoked automatically by the hook script `sievehook install` writes; not
  meant to be run by hand.
- `sievehook check-conflicts [root]` — report repos with a conflicting local
  `core.hooksPath`.
- `sievehook denylist init|status|check` — manage the optional deny-list guard
  (see "Deny-list guard"). `sievehook denylist hook ...` is invoked by the hooks
  `sievehook install` writes; not meant to be run by hand.
- `sievehook version` — print the sievehook version.

## Design notes

- No third-party CLI framework (no cobra/pflag) — stdlib `flag` plus a
  small dispatcher is enough for a handful of subcommands, and keeps this
  security tool's dependency graph at zero external Go modules.
- gitleaks and trufflehog are shelled out to as standalone downloaded
  binaries, not vendored as Go libraries — each stays independently
  updatable via its own upstream release process.
- `sievehook install` doesn't happen automatically as a Homebrew
  `post_install` step, on purpose: it mutates git's *global* config, which
  reaches beyond this formula's install prefix and would fire in any
  environment `brew install` runs in (including CI/containers that just
  want the binary). Homebrew also has no matching `post_uninstall` hook for
  Formulas, so an automatic install would be asymmetric with an explicit
  `sievehook uninstall`. Keeping it an explicit, auditable command is a
  deliberate tradeoff for a security tool — the Homebrew formula's caveats
  message points at it so it isn't easy to miss.
