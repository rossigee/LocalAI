#!/bin/sh
# Rebuild develop from upstream + PR branches + the develop-ci overlay.
#
# Usage:
#   scripts/fork/rebuild-develop.sh            dry run (default): build locally, print plan
#   scripts/fork/rebuild-develop.sh --push     backup-tag current develop, then force-update origin/develop
#
# There is no develop-next staging branch. --push updates develop directly so
# develop-image.yml builds :develop / :develop-<sha> once. Do not push
# develop-next or create :next-<sha> tags.
#
# On any merge conflict the script stops, prints the conflicting files, removes
# the temporary worktree and exits 1. It never pushes a partial result.

set -eu
. "$(dirname "$0")/lib.sh"

PUSH=0
[ "${1:-}" = "--push" ] && PUSH=1

UP=$(upstream_ref)
UP_REMOTE=$(manifest_get "d['upstream']['remote']")
OVERLAY=$(resolve_ref "$(overlay_branch)")

git fetch --quiet "$UP_REMOTE" || die "fetch $UP_REMOTE failed"
[ -z "$(git status --porcelain --untracked-files=no)" ] || die "working tree has tracked changes; commit or stash first"

# Never leave dated develop-next-* branches behind; the temp name is deleted in cleanup.
WORK=$(mktemp -d "${TMPDIR:-/tmp}/rebuild-develop.XXXXXX")
BRANCH="rebuild-tmp-$(date -u +%Y%m%d%H%M%S)"
cleanup() {
    git worktree remove --force "$WORK" 2>/dev/null || true
    git branch -D "$BRANCH" 2>/dev/null || true
    rm -rf "$WORK"
}
trap cleanup EXIT INT TERM

git worktree add --quiet -b "$BRANCH" "$WORK" "$UP" || die "could not create worktree"
git -C "$WORK" config rerere.enabled true

cd "$WORK"
UP_SHA=$(git rev-parse HEAD)
echo "base: $UP ($UP_SHA)"

# 1. PR branches, in manifest order. Read from a file, not a pipe, so exit 1 stops the script.
PRS_FILE="$WORK.prs"
pr_branches > "$PRS_FILE"
while IFS="$(printf '\t')" read -r name _pr; do
    ref=$(resolve_ref "$name")
    if git merge-base --is-ancestor "$ref" "$UP_SHA"; then
        echo "skip  $name (already in upstream)"
        continue
    fi
    echo "merge $name ($ref)"
    if ! git merge --no-edit --no-ff -m "Merge PR branch '$name' into develop" "$ref" >/dev/null 2>&1; then
        echo "CONFLICT merging $name:" >&2
        git diff --name-only --diff-filter=U >&2 || true
        git merge --abort 2>/dev/null || true
        rm -f "$PRS_FILE"
        exit 1
    fi
done < "$PRS_FILE"
rm -f "$PRS_FILE"

# 2. develop-ci overlay: its net change above upstream, as one commit. Its
#    commits are not replayed one by one: develop-ci has merged pull requests,
#    and a linear replay loses their conflict resolutions.
OVERLAY_BASE=$(git merge-base "$OVERLAY" "$UP")
set -- .
for f in $(manifest_get "' '.join(d.get('overlay_landed') or [])"); do
    echo "skip  $f (fork change already in upstream)"
    set -- "$@" ":(exclude)$f"
done
echo "apply $OVERLAY ($(git rev-parse --short=9 "$OVERLAY"))"
if ! git diff --binary "$OVERLAY_BASE" "$OVERLAY" -- "$@" | git apply --3way --index; then
    echo "CONFLICT applying $OVERLAY:" >&2
    git diff --name-only --diff-filter=U >&2
    exit 1
fi
git commit --quiet -m "ci(fork): apply the $(overlay_branch) overlay ($(git rev-parse --short=9 "$OVERLAY"))"

RESULT=$(git rev-parse HEAD)
echo
echo "develop: $RESULT"
git log --oneline "$UP_SHA..HEAD" | cat

if [ "$PUSH" = 1 ]; then
    git fetch --quiet origin develop || die "fetch origin/develop failed"
    OLD=$(git rev-parse refs/remotes/origin/develop)
    SHORT=$(git rev-parse --short=9 "$OLD")
    DAY=$(date -u +%Y%m%d)
    TAG="backup/develop-${DAY}-${SHORT}"
    if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
        TAG="backup/develop-${DAY}b-${SHORT}"
    fi
    git tag -a "$TAG" "$OLD" -m "backup of develop ${OLD} before rebuild to ${RESULT}"
    git push origin "refs/tags/$TAG"
    echo "backup tag $TAG -> $OLD"
    git push --force-with-lease=refs/heads/develop:"$OLD" origin "HEAD:refs/heads/develop"
    echo "pushed origin/develop ($RESULT)"
else
    echo "dry run: not pushed (use --push)"
fi
