# Fork operations

This fork (`rossigee/LocalAI`) tracks `mudler/LocalAI` master and adds our own
changes. This file is the operator's reference. The manifest that drives it is
`.github/fork/branches.yml`.

## Branch model

| Branch | Meaning |
| --- | --- |
| `upstream/master` | Upstream mudler/LocalAI master. Never committed to. |
| `fix/*`, `feat/*` | Our PR branches, each listed in `.github/fork/branches.yml`. |
| `develop-ci` | CI overlay: only the workflow and tooling commits that must not be upstream. It is kept on top of upstream/master. |
| `develop` | Integration branch and default branch. Its image is `ghcr.io/rossigee/localai:develop`. |

Invariant: `develop` = `upstream/master` + each PR branch in manifest order + the
`develop-ci` overlay. The overlay is applied as one commit. A file listed under
`overlay_landed` in the manifest keeps upstream's copy, because upstream now
carries the fork's change.

There is **no** `develop-next` staging branch in the operator procedure. Do not
push `develop-next`, do not build `:next-<sha>` tags, and do not leave dated
`develop-next-*` branches around. Rebuild goes straight onto `develop`.

A PR branch that has landed upstream is skipped automatically. Its `upstream_pr`
field in the manifest says where to check.

## Scripts

- `scripts/fork/status.sh [--json]`: read-only report of upstream, develop, the
  overlay and each PR branch (open or landed, drift).
- `scripts/fork/rebuild-develop.sh`: builds the candidate in a temporary
  worktree. Dry run by default. `--push` backup-tags the current `develop` tip,
  then force-updates `origin/develop` with `--force-with-lease`. On a conflict it
  stops, prints the files, and pushes nothing.

## Workflows

- `.github/workflows/upstream-watch.yml`: runs daily at 06:17 UTC, or by hand.
  Runs `status.sh` on `develop` and writes the report to the open issue labelled
  `fork-status`, creating it if needed. It never pushes to a branch.
- `.github/workflows/rebuild-develop.yml`: started by hand only. Runs
  `rebuild-develop.sh --push`. It does **not** rebase the PR branches.

## LocalAI agents

The `localai-fork-status`, `localai-fork-triage` and `localai-fork-reviewer`
agents report on and triage the fork. None of them rebases or rebuilds; that is
the operator's job, following this file.

The agents learn the procedure from the `localai-fork-branching` skill, kept with
their definitions in our private GitOps configuration. Change that skill whenever
the branch model or a procedure here changes.

## Procedures

### Rebuild develop

1. Rebase every manifest PR tip onto `upstream/master` (stacked branches with
   `rebase --onto`). Force-push those tips to origin with `--force-with-lease`.
2. `scripts/fork/rebuild-develop.sh`. Check the printed log.
3. `scripts/fork/rebuild-develop.sh --push`. That writes
   `backup/develop-YYYYMMDD-<shortsha>`, updates `origin/develop`, and triggers
   `develop-image.yml` (`:develop` and `:develop-<sha>`).
4. Optionally annotate the tip as `develop/<date>-<upstream7>` with the upstream
   and PR-branch SHAs in the tag message.
5. Redeploy via the Argo Image Updater track of `develop-<40hex>` into
   `flux-itx-master` `50-applications/localai/values.yaml`.

### Add a PR branch

1. Add an entry to `.github/fork/branches.yml`, in the order it must merge.
2. Run `status.sh`, then a dry-run rebuild.

### A PR branch lands upstream

`status.sh` shows it as `landed`. Remove it from the manifest, then rebuild.
Nothing else changes.

### Upstream moves ahead

`status.sh` shows `develop` behind. Rebuild. A conflict means a PR branch needs a
rebase on upstream first (do that on its own branch, then rebuild).

### Conflicts

The rebuild exits 1 and names the files. Fix the PR branch, not `develop`. Never
resolve a conflict by editing `develop`.

## Rules

- Force-update `develop` only via `rebuild-develop.sh --push` (backup tag +
  `--force-with-lease`). Never push a `develop-next` remote branch.
- Never delete or force-push `develop-ci`. Its branch protection disables both.
  Change it through a pull request.
- Keep `backup/*` snapshots until a promoted tag has been verified.
- No AI attribution in commits or PRs.
- Every build passes the Go build with the tags `nosqlite,purego_utp`, plus
  `make protogen-go` and the React UI build first. A bare `go build ./...` fails.

## Tokens and secrets

- `FORK_PUSH_TOKEN` (fine-grained PAT: contents and workflows) pushes `develop`
  and dispatches workflows. The built-in token cannot change
  `.github/workflows/*`, and its pushes do not start other workflows.
- The image build uses `GITHUB_TOKEN` with `packages: write`.

## Known constraints

- Scheduled workflows run only from the default branch. The default is `develop`.
  Upstream's scheduled workflows also run there, so they are disabled in this fork
  (`gh workflow disable`).
- A new GHCR package is private until made public, and it must be linked to this
  repository.
