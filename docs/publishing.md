# Publishing @cteic/btc-hrt

`@cteic/btc-hrt` is not yet published. `npm view @cteic/btc-hrt version` returned 404 on 23 December 2026. This page lists what is in place, the steps an owner must take once for the first release, and the flow for every release after it.

## What is in place

| Piece              | State                                                                                                                                                 |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository         | `cteic/btc-hrt` is public, which npm provenance needs. `dev` is the default branch, `main` is the release branch                                      |
| Dependencies       | `@cteic/go-wasm` (`^1.0.0`, runtime) and `@cteic/install-policy` (development) install from npm. The lockfile holds no tarball or `file:` override    |
| `CI` workflow      | Calls foundry's reusable `go-checks.yml` and `checks.yml`, both pinned to one full commit SHA of foundry's `dev`. Runs on every pull request          |
| `Release` workflow | On `dev`, opens a version PR when a changeset is pending. On `main`, builds, runs every gate and publishes with npm trusted publishing and provenance |
| Pending changeset  | `npm/.changeset/first-release.md` is a `minor` bump, so the first version PR sets `0.1.0`                                                             |
| npm token          | None. The `publish` job uses OIDC (`id-token: write`), so no secret is stored in the repository                                                       |

## What each merge does

- A pull request runs `CI`, `Commit check` and `CodeRabbit config`. `Release` does not run on pull requests.
- A merge to `dev` runs `Release`. Its `version` job opens or updates a `chore: version packages` pull request. It publishes nothing.
- A merge to `main` runs `Release`. Its `publish` job runs `changeset publish`, which publishes each version npm does not have yet. Until the trusted publisher in step 5 exists, the job has no npm credentials, so it fails at the publish step and nothing is published.

## First release, once

1. Protect `main` and `dev` on the repository's Settings, Branches page: require a pull request and the `CI` checks.
2. On the Settings, Actions, General page, allow GitHub Actions to create pull requests. The `version` job needs it.
3. Merge the `chore: version packages` pull request that `Release` opens on `dev`. It sets the version to `0.1.0` and writes `npm/CHANGELOG.md`.
4. Publish `0.1.0` by hand from a clean checkout of `dev`, with npm 2FA ready. npm sets a trusted publisher on a package's settings page, so the package has to exist first:

   ```sh
   cd npm
   pnpm install --frozen-lockfile
   pnpm wasm && pnpm build && pnpm test:pack
   pnpm publish --access public
   ```

   `publishConfig.provenance` is `true`, and npm creates provenance only inside a CI provider. If the hand publish fails on provenance, run it as `NPM_CONFIG_PROVENANCE=false pnpm publish --access public`. Which of the two pnpm 11.5.2 needs has not been tested. Every later release comes from the workflow and carries provenance.

5. Open <https://www.npmjs.com/package/@cteic/btc-hrt/access> and add a trusted publisher:

   | Field             | Value          |
   | ----------------- | -------------- |
   | Provider          | GitHub Actions |
   | Organisation      | `cteic`        |
   | Repository        | `btc-hrt`      |
   | Workflow filename | `release.yml`  |
   | Environment       | leave empty    |

6. On the same page, require 2FA and disallow tokens, so only the workflow can publish.
7. Open a `dev` to `main` pull request and merge it. `changeset publish` skips `0.1.0`, which npm already has, so this run proves the workflow without publishing.
8. Change "not yet published" in `README.md` and `npm/README.md`, and the first line of this page.

Steps 4 to 6 have not been run for this package. They follow foundry's `docs/publishing.md`, which describes the same first publish for the foundry packages.

## Every release after that

1. Open a pull request to `dev` with a changeset: `cd npm && pnpm changeset`.
2. Merge it. `Release` opens or updates the version pull request. Merge that.
3. Open a `dev` to `main` pull request and merge it. The `publish` job builds the WebAssembly module with the Go that `go.mod` pins, runs the Go gate, the size budget, format, lint, typecheck, tests, build and the pack test, then runs `changeset publish`.
4. Check the result:

   ```sh
   npm view @cteic/btc-hrt version
   npm view @cteic/btc-hrt dist.attestations --json   # provenance present
   ```

## Moving the foundry pin

`.github/workflows/ci.yml` names one foundry commit twice. To take a newer `go-checks.yml` or `checks.yml`, replace both with the same full SHA and run `actionlint`:

```sh
gh api repos/cteic/foundry/commits/dev --jq .sha
```
