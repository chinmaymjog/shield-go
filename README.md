# sievehook

A git pre-commit hook that scans staged changes for secrets — API keys,
tokens, credentials — using [gitleaks](https://github.com/gitleaks/gitleaks)
and [trufflehog](https://github.com/trufflesecurity/trufflehog), before
they ever reach a commit.

Ships as a single static Go binary with no runtime dependencies beyond git
itself. It installs **once per machine**, not once per repo: `sievehook
install` points git's global `core.hooksPath` at a hook script sievehook
writes, so it applies to your current and future repositories (except those
that set their own `core.hooksPath`, see
[Hook conflicts](docs/hook-conflicts.md)). There's no `.pre-commit-config.yaml`, no
per-repo setup, nothing for a consumer repo to opt into or maintain.

A blocked commit looks like this:

```text
🛡️  sievehook: scanning 1 staged file(s) (gitleaks + trufflehog)...
Finding:     REDACTED
Secret:      REDACTED
RuleID:      github-pat
Entropy:     4.108695
File:        config.env
Line:        1
Fingerprint: config.env:github-pat:1

❌ sievehook: potential secret(s) detected. Commit blocked.
```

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

From then on `git commit` scans what is staged. A clean commit prints one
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

## How it works

On each commit the hook scans only what is staged, taken from git's index and
not from your working tree:

- **gitleaks** reads the staged diff and looks for known secret formats.
- **trufflehog** checks the staged files for credentials that its provider
  confirms are live.

Either finding blocks the commit. Both tools are downloaded on first use, so you
do not install them yourself. Their versions are fixed in each sievehook release,
checksum-verified and cached in `~/.sievehook/bin`. The
[threat model](docs/threat-model.md) covers the details.

## What sievehook catches (and what it won't)

**Catches:**
- Credentials in a known format (AWS, GitHub, Stripe, GitLab, private keys and
  the rest of gitleaks' default rules).
- Credentials that trufflehog recognises and confirms as live with their
  provider.
- Values assigned to names containing `password`, `passwd`, `pass` or `secret`,
  such as `MYSQL_PASSWORD`.
- Passwords inside Postgres, MySQL, MongoDB, Redis and AMQP connection strings.

**Won't catch:**
- A made-up token with the wrong length or characters for its format. A GitHub
  token needs exactly 36 characters after `ghp_`. This is the usual reason a test
  secret gets through.
- Placeholder-looking values (repeated or sequential characters) and documented
  examples such as `AKIAIOSFODNN7EXAMPLE`.
- A random string under an unrelated name, with no known format.
- Secrets already in your history: only staged changes are scanned.
- Commits made without the pre-commit hook. Git does not run it for
  `cherry-pick`, `rebase`, `revert` or a merge without conflicts, and
  `git commit --no-verify` skips it.
- Known formats inside binary files, lock files or SVGs. gitleaks skips them;
  only a credential that trufflehog can verify is caught there.

It catches accidents on your machine. Keep a server-side scan as well.

A realistic, random fake secret that gets through is a bug: please report it.

## More documentation

- [Deny-list guard](docs/deny-list.md): block private terms such as project or
  customer names
- [Hook conflicts](docs/hook-conflicts.md): repos that override sievehook, and
  repos with their own hooks
- [Verifying a release](docs/verifying.md)
- [Threat model](docs/threat-model.md)
- [Contributing](CONTRIBUTING.md) and [releasing](docs/releasing.md)
- [Changelog](CHANGELOG.md)
