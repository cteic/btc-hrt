# Publishing @cteic/btc-hrt

The `Release` workflow (`.github/workflows/release.yml`) publishes with npm trusted publishing (OIDC) and provenance. It holds no npm token. Before it can run, foundry must release the packages this one depends on, and an owner must do the one-time steps below once.

Nothing here has been run. Each step is for the owner to do by hand, in order.

## What must happen in foundry first

`@cteic/btc-hrt` depends on `@cteic/go-wasm` (`^1.0.0`) at runtime and on `@cteic/install-policy` (`1.0.0`) in development. Neither is on npm yet. Until they are, local development installs them from tarballs that `npm/scripts/vendor.sh` packs, through the `overrides` block in `npm/pnpm-workspace.yaml`. The release workflow refuses to publish while that block exists.

1. Merge foundry's `feat/go-toolchain` branch to foundry's `dev`. It holds `packages/go-wasm`, its seven `major` changesets and `.github/workflows/go-checks.yml`.
2. Merge foundry's version PR, then its `dev` to `main` release PR. Follow foundry's `docs/publishing.md` for the first publish of `@cteic/go-wasm` and `@cteic/install-policy`: both need a hand publish and a trusted publisher, like every foundry package.
3. Confirm both are on npm:

   ```sh
   npm view @cteic/go-wasm version        # expect 1.0.0
   npm view @cteic/install-policy version # expect 1.0.0
   ```

   If `@cteic/go-wasm` comes out at another version, change the range in `npm/package.json` to match.

4. Copy the full commit SHA of foundry's default branch that contains `go-checks.yml`:

   ```sh
   gh api repos/cteic/foundry/commits/dev --jq .sha
   ```

## Switch this repo to the published packages

5. In `npm/`, delete the `overrides` block at the end of `pnpm-workspace.yaml`, delete `scripts/vendor.sh` and the `vendor` script in `package.json`, then reinstall and run the gate:

   ```sh
   cd npm
   rm -rf vendor scripts/vendor.sh
   pnpm install
   pnpm wasm && pnpm format:check && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm size && pnpm test:pack
   ```

6. In `.github/workflows/ci.yml`, replace both `0000000000000000000000000000000000000000 # FOUNDRY_REF` with the SHA from step 4, followed by `# dev`. Run `actionlint`.
7. Commit steps 5 and 6 together: `chore(npm): use the published @cteic packages`.

## Create the repository

The Go module path is `github.com/cteic/btc-hrt` and `npm/package.json` names `cteic/btc-hrt` as its repository, so the repo must be exactly that.

8. Create the repository and push. npm provenance needs a public repository, so create it public, or make it public before the first workflow publish:

   ```sh
   gh repo create cteic/btc-hrt --public --description "Human-readable Bitcoin and Lightning"
   git remote add origin git@github.com:cteic/btc-hrt.git
   git push origin main
   git push origin main:dev
   gh repo edit cteic/btc-hrt --default-branch dev
   git push origin feat/npm-package
   gh pr create --repo cteic/btc-hrt --base dev --head feat/npm-package --title "feat(npm): publish the decoder as @cteic/btc-hrt"
   ```

9. Protect `main` and `dev` on the repository's Settings, Branches page: require the `CI` checks and a pull request.
10. Merge the PR once CI is green. On `dev`, the `Release` workflow opens a `chore: version packages` PR that sets the version to `0.1.0`. Merge it.

## First publish, by hand

npm sets trusted publishers on a package's settings page, which suggests the package must exist first. Foundry's `docs/publishing.md` makes the same assumption. **Unverified.** If npm lets you add a trusted publisher before the package exists, skip step 11.

11. From a clean checkout of `dev` after step 10, with 2FA ready:

    ```sh
    cd npm
    pnpm install --frozen-lockfile
    pnpm wasm && pnpm build && pnpm test:pack
    pnpm publish --access public
    ```

    `publishConfig.provenance` is `true`, and provenance only works inside a CI provider. If the hand publish fails on provenance, run it as `NPM_CONFIG_PROVENANCE=false pnpm publish --access public`. **Unverified** which of the two pnpm 11.5.2 needs.

12. Open <https://www.npmjs.com/package/@cteic/btc-hrt/access> and add a trusted publisher:

    | Field             | Value          |
    | ----------------- | -------------- |
    | Provider          | GitHub Actions |
    | Organisation      | `cteic`        |
    | Repository        | `btc-hrt`      |
    | Workflow filename | `release.yml`  |
    | Environment       | leave empty    |

13. On the same page, require 2FA and disallow tokens, so only the workflow can publish.

npm does not check the trusted publisher when you save it, and foundry's notes say the setup expires if no publish uses it within 2 days. If it expires, add it again.

## Every release after that

14. Open a PR to `dev` with a changeset: `cd npm && pnpm changeset`.
15. Merge it. The workflow opens or updates the version PR. Merge that.
16. Open a `dev` to `main` PR and merge it. The `publish` job builds the wasm with the Go that `go.mod` pins, runs every gate including the size budget and the pack test, and runs `changeset publish`, which skips versions already on npm.
17. Check the result:

    ```sh
    npm view @cteic/btc-hrt version
    npm view @cteic/btc-hrt dist.attestations --json   # provenance present
    ```
