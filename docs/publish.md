# Publish / release

Ship a verified feature worktree: land on main, bump `VERSION.txt`, tag, sign Firefox, publish the GitHub release, then remove the worktree.

Steps 1–3 land the code: merge the feature branch, bump `VERSION.txt`, commit, push, and create the git tag. This only updates the git branch/tag and does **not** create a GitHub Release or upload release assets.

Step 4 publishes release assets: sign the Firefox extension and run `script/github/release` to create the GitHub Release and upload the platform binaries and hydrate archives.

## Credentials

Steps 1–3 only need git/`wrk`; Step 4 requires two gitignored credential files in the **main checkout root**. Neither file is present in a fresh clone, so recreate them before Step 4.

### Firefox AMO signing

Create `.firefox-secretes.txt` (note the spelling `secretes`) in the main checkout root, or point `BROWSER_AGENT_FIREFOX_SECRETS` at it. Get an API key from https://addons.mozilla.org/en-US/developers/addon/api/key/.

```text
jwt_issuer=user:12345678:123
jwt_secret=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

`go run ./script/browser-agent/firefox/sign` is blocking: it builds the extension, uploads it to AMO, waits for validation/approval, downloads the signed xpi, and stages it into `browseragent/embedded/firefox-xpi/browser-agent.xpi`. Do not run `script/github/release` until `sign` exits successfully. If AMO reports `pending`, wait and rerun `go run ./script/browser-agent/firefox/sign --status` / `sign`; if signing returns 403 asking you to accept the Firefox Add-on Distribution Agreement, accept it on the AMO API-key page first.

### GitHub release upload

Create `.upload-credentials.json` in the main checkout root:

```json
{"token":"ghp_...","owner":"xhd2015","repo":"browser-agent"}
```

The token must be allowed to create/upload GitHub Release assets.

Both files are listed in `.gitignore`; keep their real values out of commits.

## Steps

| # | cwd | Command |
|---|-----|---------|
| 1 | Feature worktree | `wrk --add-all --commit -m "<summary>" --merge-back` |
| 2 | Main | `cd "$(wrk --main --where)" && go run ./script/bump-version` |
| 3 | Main | `wrk --add-all --commit -m "bump version X -> Y" --push --tag-next --sync` |
| 4 | Main | `go run ./script/browser-agent/firefox/sign && go run ./script/github/release` |
| 5 | Feature worktree | `wrk --done` |

- **Step 2:** patch bump by default; `--minor` / `--major` / `--dry-run` available. Does not commit, tag, or sign.
- **Step 3:** replace `X` / `Y` with the versions printed by bump. Pushing the tag alone does not create a GitHub Release; `gh release view <tag>` returns `release not found` until Step 4 runs.
- **Step 4:** Firefox AMO sign may take **minutes to hours** — wait for it before relying on the release. `firefox/sign` blocks until AMO returns a signed xpi; an interrupted/pending sign or missing `.firefox-secretes.txt` / `.upload-credentials.json` stops asset publishing. Asset publishing also requires HEAD to be the exact `v*` tag from Step 3, a clean worktree, and `VERSION.txt` matching the signed Firefox xpi. Hydrate/archives detail: [assets-hydrate.md](./assets-hydrate.md).
- **Step 5:** only after land + release look good; do not `--done` with unmerged work still only on the worktree.

## Example

```bash
# feature worktree
wrk --add-all --commit -m "session page: clearer extension upgrade callout" --merge-back

cd "$(wrk --main --where)"
go run ./script/bump-version
# e.g. 1.0.15 → 1.0.16

wrk --add-all --commit -m "bump version 1.0.15 -> 1.0.16" --push --tag-next --sync
# code + git tag only — no GitHub Release or assets yet
go run ./script/browser-agent/firefox/sign
go run ./script/github/release

# feature worktree
wrk --done
```
