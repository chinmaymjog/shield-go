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
[Verifying a release](docs/verifying.md) for the stronger checks.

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
| `~/.config/sievehook/denylist` | Private terms to block. See [Deny-list guard](docs/deny-list.md). |
| `SIEVEHOOK_DENYLIST_FILE` | Use a different deny-list file. Otherwise `$XDG_CONFIG_HOME/sievehook/denylist`, then `~/.config/sievehook/denylist`. |
| `SIEVEHOOK_HOME` | Where hooks and engines live (default `~/.sievehook`). It must be set both for `sievehook install` and in every environment that commits, so put it in your shell profile. |
| `SIEVEHOOK_DEEP_CONFLICT_SCAN=true` | Make `sievehook check-conflicts` walk the whole home directory. |

The detection rules and engine versions are built into the binary; changing
them means building your own.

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
| A commit with a fake token succeeds | Check `git config --show-origin core.hooksPath` inside that repo. A repo-level value (Husky and similar) overrides sievehook: see [Local hooksPath conflicts](docs/hook-conflicts.md#local-hookspath-conflicts). No value at all: run `sievehook install`. Also make sure the fake token has the right [shape](#what-sievehook-catches-and-what-it-wont). |
| `sievehook: could not locate the sievehook binary` on every commit | sievehook was removed without `sievehook uninstall`. Reinstall it, or undo by hand: `git config --global --unset core.hooksPath && rm -rf ~/.sievehook` |
| `sievehook: failed to prepare gitleaks` or `trufflehog` | The download failed. Check access to `github.com` (`HTTPS_PROXY` is honoured) and commit again. A checksum mismatch installs nothing, on purpose. |
| trufflehog fails with no finding | It could not run or reach a provider; check the network and commit again. |
| Other hooks stopped running after `sievehook install` | Run `git config --global core.hooksPath`. Sievehook forwards each repo's own `.git/hooks`, but not a previous global hooks directory. |

`git commit --no-verify` skips the hook altogether. With git older than 2.41, a
`.gitattributes` entry such as `*.env -diff` also hides those files from
gitleaks.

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

## More documentation

- [Deny-list guard](docs/deny-list.md): block private terms such as project or
  customer names
- [Hook conflicts](docs/hook-conflicts.md): repos that override sievehook, and
  repos with their own hooks
- [Verifying a release](docs/verifying.md)
- [Threat model](docs/threat-model.md)
- [Contributing](CONTRIBUTING.md) and [releasing](docs/releasing.md)
- [Changelog](CHANGELOG.md)
