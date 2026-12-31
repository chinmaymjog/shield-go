# Changelog

Releases before 0.4.0 are described on the
[releases page](https://github.com/chinmaymjog/sievehook/releases).

## [Unreleased]

### Changed

- The messages from `sievehook install` and Homebrew no longer say that every
  repository is covered, and name what is not scanned.

## [0.5.1] - 2026-12-31

### Security

- When trufflehog blocked a commit, its report printed the full credential to the
  terminal. Only the detector, file and line are shown now. All earlier versions
  are affected: if one of your commits was blocked by trufflehog and the output
  was logged or shared, rotate that credential.
- A tracked symlink replaced by a regular file was not scanned, by the secret
  scan or the deny-list, when it was the change being committed. All earlier
  versions are affected.

### Changed

- `install`, `uninstall`, `check-conflicts` and the `denylist` commands reject
  unexpected arguments. Before, `sievehook uninstall --help` uninstalled.
- `SIEVEHOOK_DEEP_CONFLICT_SCAN` is removed; use `sievehook check-conflicts ~`.

## [0.5.0] - 2026-12-31

No change in how sievehook behaves.

### Changed

- The deny-list, hook conflict, release verification and releasing guides moved
  from the README to `docs/`.
- Release notes now come from this file.

## [0.4.0] - 2026-12-27

### Changed

- **Breaking:** shield is renamed to sievehook, and the old names are no longer
  read. To move over, run `shield uninstall`, then
  `brew uninstall chinmaymjog/homebrew-shield/shield` and
  `brew untap chinmaymjog/homebrew-shield`, and install sievehook. If you use the
  deny-list, move `~/.config/shield` to `~/.config/sievehook`, or the guard is
  silently off. Rename any `SHIELD_*`, `SOURCEGUARD_SHIELD_HOME` or `SG_SHIELD_*`
  variables, and update Husky hooks or `crontab` lines that mention `shield`.

[Unreleased]: https://github.com/chinmaymjog/sievehook/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/chinmaymjog/sievehook/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/chinmaymjog/sievehook/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/chinmaymjog/sievehook/releases/tag/v0.4.0
