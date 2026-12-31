# Threat model

sievehook installs a git hook on every repository on a developer's machine and
downloads and executes third-party binaries on each commit. This document
states what it is trying to protect, who it is defending against, what it
relies on, and what it does not cover. It describes the code as of the commit
that introduced it; where a control is new or unproven, that is said.

Report a vulnerability through [SECURITY.md](../SECURITY.md), not a public issue.

## What sievehook is for

sievehook is a **seatbelt against accidents**, not a defence against a determined
insider. Its main job is stopping a developer from committing a credential they
did not mean to commit. Everything in the second half of this document is about
keeping the tool itself from becoming a way to attack the machine it runs on.

## Assets

| Asset | Why it matters |
| --- | --- |
| Secrets in staged changes | The thing sievehook exists to keep out of git history. |
| The developer machine | A global hook runs on every commit in every repo, and it executes downloaded binaries, so sievehook is code execution on every `git commit`. |
| The engine cache (`~/.sievehook/bin`) | Whatever is in it gets executed. |
| The hook scripts (`~/.sievehook/hooks`) | Git executes them directly. |
| Deny-list terms (`~/.config/sievehook/denylist`) | Internal project and customer names; leaking them defeats the point. |
| Release integrity | Users install sievehook and trust it to be what the maintainer built. |

## Actors

| Actor | Capability assumed |
| --- | --- |
| **Accidental committer** | The primary case. Pastes a key into a file and stages it. |
| **Malicious or compromised repository** | Controls files in a repo the developer clones: `.gitleaksignore`, repo hooks, hook-manager config. Cannot run code until the developer runs git there. |
| **Network attacker** | Can block or alter requests to GitHub while an engine is being downloaded. |
| **Compromised upstream release** | gitleaks or trufflehog (or their GitHub release) ships a malicious binary or checksums file. |
| **Compromised sievehook release** | Someone alters a sievehook release or the Homebrew tap. |
| **Other local user** | A different account on the same machine, with write access to loosely-protected directories. |
| **Same-user process** | Any process running as the developer, including a malicious dependency. |

Not in scope as an adversary: a developer who deliberately wants to bypass the
hook (see [Non-goals](#non-goals-and-known-gaps)).

## Trust boundaries and assumptions

sievehook trusts:

- **GitHub's TLS endpoint** to serve release assets, but never to *authenticate*
  them. Authenticity comes from the pins below.
- **Homebrew** and the maintainer's tap to deliver the sievehook binary itself.
- **The developer's own user account.** A process running as the developer can
  already read their secrets and edit their git config; sievehook does not try to
  defend against it.
- **The embedded gitleaks ruleset.** It ships inside the binary and is passed
  with `--config`, so a repository cannot substitute its own rules.

sievehook does not trust:

- Anything fetched from the network until it matches a pinned digest.
- Anything in the engine cache that is not a regular file owned by the current
  user and closed to group and other.
- The contents of a repository, other than a committed `.gitleaksignore` (see the gap below).

## Threats and mitigations

### Secrets reach git history

- **Mitigation:** gitleaks scans the staged diff (`protect --staged`) and
  trufflehog scans a snapshot of exactly the staged files with
  `--only-verified`. Either failing blocks the commit. gitleaks runs with
  `--redact` so findings do not print the secret.
- **Scan isolation:** gitleaks always loads `.gitleaksignore` from the directory
  it scans, and finds nothing in a coloured diff. So sievehook runs it from an empty
  directory holding only the committed ignore file, with colour off and repo
  `.gitattributes` ignored. Releases up to v0.3.0 do none of this.
- **Residual:** detection is shape- and verification-based. See the README's
  [What sievehook catches](../README.md#what-sievehook-catches-and-what-it-wont).

### A network attacker substitutes an engine binary

- **Mitigation:** each engine version is pinned in `internal/engines/spec.go`
  by the sha256 of its `checksums.txt`. The download fails closed: a missing
  pin, a failed fetch or any digest mismatch installs nothing. The asset is then
  checked against the (now authenticated) `checksums.txt`.
- **Why it is built this way:** an implementation that falls back to "trust it"
  when `checksums.txt` cannot be fetched lets an attacker who can block that one
  request install anything. sievehook never falls back.

### A malicious archive abuses extraction

- **Mitigation:** extraction accepts only a regular-file entry with the expected
  name, writes at most 1 GiB, and creates the output exclusively with mode 0700.
  Symlinks, hardlinks and directories are rejected. (#37)
- **Residual:** this is defence in depth. The checksum pin is the primary
  control.

### The engine cache is tampered with

- **Mitigation:** the state and `bin` directories are created 0700, loose
  permissions on directories the user owns are tightened, and directories owned
  by someone else are refused. A cached binary that is not a regular file owned
  by the user, or is group/world-writable, is deleted and re-fetched through the
  verified download rather than executed. This also covers
  `SIEVEHOOK_HOME` pointing at a directory owned by someone else. (#38)
- **Hooks directory:** `sievehook install` applies the same rules to the state
  directory and the hooks directory (0700, owned by the user, foreign-owned
  directories refused) and installs each hook script 0700 via a temp file and
  rename, so a re-install replaces a loose or symlinked hook instead of writing
  through it. (#47)
- **Residual:** a same-user process can still modify the cache. The cached
  binary is not re-hashed against a stored digest, because an attacker who can
  write the binary can write the digest.

### A sievehook release is tampered with

- **Mitigation:** releases are signed keylessly with cosign, carry a per-archive
  SBOM and a GitHub build-provenance attestation, so users can check a download
  against the release workflow that built it. Verification steps are in
  [Verifying a release](verifying.md). (#39)
- **Status:** configured but **not yet exercised by a real release**. Treat the
  controls as unproven until the first signed release has been verified.
- **Residual:** releases made before signing was added have only
  `checksums.txt`, which anyone able to alter a release can also alter.

### An upstream engine release is compromised

- **Mitigation:** the pin (see above), plus a CI check
  (`scripts/verify-pins.sh`, `.github/workflows/verify-pins.yml`) that runs when
  `internal/engines/spec.go` changes and weekly. It confirms the pinned
  `checksums.txt` digest equals what upstream serves, which also catches an
  asset replaced under an existing tag (upstream releases are not immutable). (#43)
- **trufflehog:** upstream signs `checksums.txt` keylessly with cosign, so the
  same check verifies the signature against trufflehog's own release workflow
  identity and the GitHub OIDC issuer. A pin that was not signed by that workflow
  fails CI.
- **gitleaks:** upstream publishes no signature, SBOM or attestation, so nothing
  can be verified. Its pin is **trust-on-first-use**: it proves the file did not
  change since the maintainer pinned it, not that gitleaks published it. The CI
  check fails if a newer gitleaks release starts publishing a signature, so the
  pin gets upgraded to verified at that point.
- **Why not at runtime:** trufflehog's signature is a detached `.sig`/`.pem` pair
  with a certificate valid for about ten minutes, so checking it later needs a
  transparency-log lookup and a large Sigstore dependency on every user's
  machine. The shipped pin already fixes the digest, so verifying when the pin is
  bumped checks the thing users actually trust at far lower cost.
- **Residual:** the check runs in CI, not on user machines, and depends on the
  maintainer not merging a bump with the check failing. cosign's `--certificate`
  and `--signature` flags are deprecated upstream in favour of bundles; trufflehog
  does not publish a bundle, so the check will need revisiting if they are removed
  (it fails loudly rather than skipping).

### The hook is silently bypassed

A global `core.hooksPath` has the lowest precedence in git's config, so these
all stop the hook from running with no error:

- A repository with its own `core.hooksPath` (Husky and similar).
- `git commit --no-verify`.
- A `git -c core.hooksPath=...` override or `GIT_CONFIG_*` environment.

**Mitigation:** `sievehook install` and `sievehook check-conflicts` walk common
developer roots (`~/repos`, `~/src`, `~/work`, `~/workspace`, or the whole home
directory with `SIEVEHOOK_DEEP_CONFLICT_SCAN=true`) and report repos whose local
`core.hooksPath` overrides sievehook's. The check is informational and only runs
when invoked, so a repo that adds an override later is not noticed until it is
run again. This cannot be closed from inside the hook, which never runs in such a
repo; [Hook conflicts](hook-conflicts.md) shows how to run the check daily. `--no-verify` is not defended
against (see below).

Because a global hooks path disables each repo's own `.git/hooks`, sievehook also
installs shims that forward every standard hook to the repo's own copy. This
keeps repo hooks working but means a malicious repo's hook runs exactly as it
would without sievehook.

### The deny-list leaks the terms it protects

- **Mitigation:** matches are reported as `file:line` or a commit hash, never as
  text, so terms do not land in terminal scrollback, CI logs or screenshots. A
  matching path is shown as `[path hidden]`. Parse errors never repeat a pattern.
  The file lives outside every repository (`sievehook denylist init` creates it with
  mode 600) and only applies to repositories matching a configured `remote:` or
  `path:` scope.
- **Residual:** lock files and SVGs are skipped to avoid hash noise, so a term in
  those files is not caught.

## Non-goals and known gaps

These are deliberate limits or open weaknesses, listed so no one assumes
coverage that is not there.

- **`git commit --no-verify` and hook overrides.** A developer who wants to
  bypass the hook can. sievehook catches accidents, not intent. Server-side or CI
  scanning is the control for that.
- **A committed `.gitleaksignore` is trusted.** Only the version at `HEAD` is
  honoured, so an entry cannot suppress a finding in the commit that adds it, and
  sievehook warns when the working-tree copy differs. But a repository that ships a
  `.gitleaksignore` in its history can still suppress findings in later commits
  without the developer having reviewed it, and sievehook does not report when an
  entry actually suppressed something. (#46)
- **Inline `gitleaks:allow` comments are honoured**, including in the commit
  that adds the secret. Review is the control.
- **Overrides added after install** are not noticed until
  `sievehook check-conflicts` runs again (see above). (#48)
- **git older than 2.41** still applies `.gitattributes`, so a file marked
  `-diff` is not scanned by gitleaks.
- **A previous global `core.hooksPath` is replaced** by `sievehook install`, which
  warns but does not chain to it or restore it.
- **History.** Only what is staged in this commit is scanned. Secrets already in
  history, or in unstaged files, are out of scope.
- **Deletions and mode changes are not scanned.** The staged-file filter is
  add/copy/modify/rename only.
- **Verification sends candidate secrets to their provider.** trufflehog's
  `--only-verified` confirms a credential by trying it against the live service.
  That means a candidate secret is sent to its own provider's API from the
  developer's machine. Offline, verification cannot succeed, so a commit with a
  real, unrevoked secret may pass trufflehog; gitleaks still applies.
- **A trufflehog failure blocks the commit.** The hook fails closed when an
  engine cannot be prepared or run, including offline on first use. The cost is a
  nudge toward `--no-verify`.
- **Staged content is written to a temporary directory.** The snapshot trufflehog
  scans is created under the OS temp directory (via `os.MkdirTemp`, mode 0700) and
  removed when the hook exits. A hook killed mid-run can leave it behind.
- **Same-user compromise.** A malicious dependency or script running as the
  developer can edit the cache, the hook scripts, the global git config and the
  deny-list. sievehook does not defend against it.
- **`$PATH` lookup.** The hook script finds `sievehook` on `$PATH` first, then a few
  well-known install locations. An attacker who controls `$PATH` can run a
  different `sievehook`.
- **trufflehog output.** Whether trufflehog prints the raw matched credential to
  the terminal when it reports a finding has not been checked here. If it does,
  that is a leak into scrollback that gitleaks's `--redact` avoids.

## Open items

| Item | Tracking |
| --- | --- |
| Confirm the first signed release verifies as documented | follow-up to #39 |
| Report when a committed `.gitleaksignore` entry suppresses a finding | follow-up to #46 |
| Check what trufflehog prints for a finding | not yet filed |
