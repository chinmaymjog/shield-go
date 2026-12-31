# Changelog

Releases before 0.4.0 are described on the
[releases page](https://github.com/chinmaymjog/sievehook/releases).

## [Unreleased]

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

[Unreleased]: https://github.com/chinmaymjog/sievehook/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/chinmaymjog/sievehook/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/chinmaymjog/sievehook/releases/tag/v0.4.0
