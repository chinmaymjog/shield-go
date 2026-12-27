# Security Policy

sievehook installs git hooks that scan commits for secrets, so integrity of the
binary and the hook installation matters.

What sievehook defends against, what it relies on, and its known gaps are in the
[threat model](docs/threat-model.md).

## Reporting a vulnerability

Please **do not open a public issue**. Use GitHub's private reporting:
<https://github.com/chinmaymjog/sievehook/security/advisories/new>

You can expect an initial response within a few days. Please include affected
version, reproduction steps, and impact.

## Supported versions

Only the latest release receives security fixes.
