# Releasing

Release tags cannot be moved or deleted, and published releases are immutable.
If anything fails after the release is published, fix it and release the next
patch version; do not re-run the old tag.

## Before tagging

1. Check that `main` is green, including the last
   [end-to-end run](../.github/workflows/e2e.yml).
2. On your own machine, install the build from `main` and follow
   [Check that it works](../README.md#check-that-it-works).
3. In [CHANGELOG.md](../CHANGELOG.md), rename **Unreleased** to the version and
   date, add a new **Unreleased** and update the links at the bottom. Merge that
   by pull request. The release workflow stops if the version has no section.

## Tagging

Push a `vX.Y.Z` tag to `main`. A GitHub Actions workflow runs
[goreleaser](https://goreleaser.com) (see
[`.goreleaser.yaml`](../.goreleaser.yaml)), which cross-builds
`darwin`/`linux` × `amd64`/`arm64` binaries, publishes a GitHub Release
with the archives attached, and pushes the matching `Formula/sievehook.rb` to
the configured Homebrew tap. Before publishing anything, the workflow runs the
tests and checks that `HOMEBREW_TAP_TOKEN` can still reach the tap. The tap's
`main` is protected, so that token must belong to one of its admins.

## After the release

Download it and follow [Verifying a release](verifying.md), then
[Check that it works](../README.md#check-that-it-works).

## Repository settings

Written down so they can be checked and restored:

- Private vulnerability reporting, secret scanning with push protection and
  Dependabot security updates are on. [SECURITY.md](../SECURITY.md) depends on
  the first.
- Ruleset `protect-main`: no deletion, no force-push, changes only through a pull
  request, and the checks `test`, `Gitleaks`, `scan / Scan` and `govulncheck`
  must pass. Nobody can bypass it.
- Ruleset `protect-release-tags`: release tags cannot be moved or deleted.
- Immutable releases are on.
- The branch is deleted after a merge.
- Secrets: `HOMEBREW_TAP_TOKEN` in the `release` environment, and
  `DENYLIST_REGEX` for the deny-list scan.
