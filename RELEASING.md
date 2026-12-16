# Releasing

A release is a pushed tag: `release.yml` runs the unit tests, then GoReleaser builds the zips for every platform,
the `SHA256SUMS` file, its GPG signature and the registry manifest, and attaches them to a GitHub release. Both
registries read the release from GitHub.

## Once: the signing key

The Terraform Registry checks that `SHA256SUMS` is signed by a key it knows. It takes RSA or DSA keys, **not the
default ECC** one that `gpg --gen-key` makes now.

1. Make an RSA key just for signing releases. It needs a passphrase; GitHub Actions gets both.

   ```bash
   gpg --full-generate-key
   ```

   Choose `(1) RSA and RSA`, 4096 bits, and an expiry (2 years is a good default; extend it later with `gpg
   --edit-key <id>`, `expire`).

2. Add two repository secrets (Settings → Secrets and variables → Actions):
   - `GPG_PRIVATE_KEY`: the output of `gpg --armor --export-secret-keys <key id>`
   - `PASSPHRASE`: its passphrase

3. Export the public key for the registries: `gpg --armor --export <key id>`.

## Once: the registries

The repository must be public, and there must be at least one release (tag `v0.1.0` first, then register).

- **Terraform Registry**: publishing goes through [HCP Terraform](https://app.terraform.io) now, and
  `registry.terraform.io` sends you there. Sign in, create an organization (a Personal one is enough), then in
  Registry → Public namespaces claim the namespace: Continue with GitHub installs the HCP Terraform GitHub App, give it
  this repository. In the namespace's Settings add the public key under GPG Keys, then Publish → Provider, pick this
  repository and a category. Every existing release is imported, and the app picks up every later one.
- **OpenTofu Registry**: two issues in [opentofu/registry](https://github.com/opentofu/registry), made through the
  web forms (not `gh issue create`: the automation reads the form's fields):
  - [Submit new Provider](https://github.com/opentofu/registry/issues/new?template=provider.yml), for
    `bruno-gelb/terraform-provider-turso`;
  - [Submit new Provider Signing Key](https://github.com/opentofu/registry/issues/new?template=provider_key.yml),
    namespace `bruno-gelb`, with the armored public key.

  OpenTofu checks GitHub for new releases on its own.

## Every release

1. Move the `Unreleased` section of `CHANGELOG.md` under the new version and today's date; commit.
2. Check that `main` is green in Actions.
3. Tag and push:

   ```bash
   git tag v0.1.0
   git push origin v0.1.0
   ```

4. Watch the Release workflow. The GitHub release appears with these files (for `v0.1.0`; the version in the
   names has no `v`), and the Terraform Registry shows the version within minutes:
   - 14 zips, `terraform-provider-turso_0.1.0_<os>_<arch>.zip`: darwin amd64/arm64; freebsd, linux and windows
     386/amd64/arm64; freebsd and linux arm; linux s390x. Each holds the binary
     `terraform-provider-turso_v0.1.0` (with the `v`), plus README, LICENSE and CHANGELOG;
   - `terraform-provider-turso_0.1.0_SHA256SUMS`, with a line for every zip and for the manifest;
   - `terraform-provider-turso_0.1.0_SHA256SUMS.sig`, its detached GPG signature;
   - `terraform-provider-turso_0.1.0_manifest.json`, a copy of `terraform-registry-manifest.json`.

   These are the names the Terraform Registry requires; a release without the `.sig` or the manifest is rejected.

Never change or replace a published version: users' lock files hold its checksums. Fix forward with a new version.

## Trying the release build locally

[GoReleaser](https://goreleaser.com/install/) can build everything without publishing or signing:

```bash
goreleaser release --snapshot --clean --skip=sign
```

The files land in `dist/`: the zips and `_SHA256SUMS`, no `.sig` (signing is skipped). The `_manifest.json` is
listed in `_SHA256SUMS` but isn't in `dist/`: GoReleaser attaches it to the GitHub release straight from the repo
root, so it only appears on a real release.

GoReleaser needs a git remote to know the repository (`origin` here). The build takes a few GB of Go cache; if
`/tmp` is a small tmpfs, point `GOCACHE` and `GOTMPDIR` at a folder on disk, or it fails with "disk quota exceeded".
