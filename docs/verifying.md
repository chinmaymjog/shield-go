# Verifying a release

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
[threat model](threat-model.md).
