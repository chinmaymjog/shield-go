# Contributing

Thanks for helping improve sievehook.

## Basics
- Open an issue before large changes.
- Run `go vet ./...` and `go test ./...` before submitting; CI runs the same.
- Add or update tests for bug fixes.
- One logical change per pull request, referencing the issue (`Fixes #N`).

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

- on pull requests, builds the code, installs it as the global hook and checks
  that real commits are blocked and allowed ([`scripts/e2e.sh`](scripts/e2e.sh));
- weekly, also installs the **published** release with the
  [manual commands](README.md#without-homebrew) and blocks a commit.

The Homebrew install is tested in
[homebrew-tap](https://github.com/chinmaymjog/homebrew-tap).

What is faked: the credentials are random strings, so trufflehog's live
verification never finds anything and the blocks come from gitleaks and the
deny-list. Publishing a release is not tested.

## AI-assisted contributions
AI tools are welcome, with these rules:
- **You are accountable** for every line you submit. Read and understand the code; unreviewed AI output will be closed.
- **Disclose** substantial AI assistance in the PR description.
- Don't paste secrets, tokens, or private data into AI tools or issues.
- Low-effort, bulk, or off-topic AI-generated PRs and issues may be closed without review.

## Security issues
See [SECURITY.md](SECURITY.md); do not file them as public issues.
