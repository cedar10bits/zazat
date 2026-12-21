#!/bin/bash
set -euo pipefail
files=(go.mod go.sum tscshim/go.mod tscshim/go.sum)
git diff --quiet HEAD -- "${files[@]}" && exit 0

module=github.com/microsoft/TypeScript/tsc
temp=$(mktemp -d "${TMPDIR:-/tmp}/zazat-tsgo-pr.XXXXXX")
trap 'rm -rf "$temp"' EXIT
git show HEAD:tscshim/go.mod > "$temp/go.mod"
version_ref() {
    local version
    if ! version=$(GOTOOLCHAIN=local go mod edit -json "$1" |
        jq -er --arg module "$module" '.Require[] | select(.Path == $module) | .Version') || [[ -z $version ]]; then
        return 1
    fi
    if [[ $version =~ [.-][0-9]{14}-([0-9a-f]{12})(\+incompatible)?$ ]]; then
        printf '%s\n' "${BASH_REMATCH[1]}"
    else
        printf '%s\n' "$version"
    fi
}
if ! old=$(version_ref "$temp/go.mod") || [[ -z $old ]]; then
    echo "Could not determine the old tsgo version" >&2
    exit 1
fi
if ! new=$(version_ref tscshim/go.mod) || [[ -z $new ]]; then
    echo "Could not determine the new tsgo version" >&2
    exit 1
fi
branch=deps/tsgo
title="build: bump tsgo to $new"
body="https://github.com/microsoft/TypeScript/compare/$old...$new"

git switch -C "$branch"
git add -- "${files[@]}"
git -c user.name='github-actions[bot]' -c user.email='41898282+github-actions[bot]@users.noreply.github.com' commit -m "$title"
remote_git=(git)
if [[ -n ${GH_TOKEN:-} && $(git remote get-url origin) == https://github.com/* ]]; then
    auth=$(printf 'x-access-token:%s' "$GH_TOKEN" | base64 | tr -d '\n')
    echo "::add-mask::$auth"
    remote_git+=(-c "http.https://github.com/.extraheader=AUTHORIZATION: basic $auth")
fi
remote_branch=$("${remote_git[@]}" ls-remote --heads origin "refs/heads/$branch")
if [[ -n $remote_branch ]]; then
    "${remote_git[@]}" fetch origin "$branch"
    if git diff --quiet HEAD FETCH_HEAD -- "${files[@]}"; then
        exit 0
    fi
fi
"${remote_git[@]}" push --force origin "$branch"
pr=$(gh pr list --head "$branch" --state open --json number --jq '.[0].number // empty')
if [[ -n $pr ]]; then
    gh pr edit "$pr" --title "$title" --body "$body"
else
    gh pr create --head "$branch" --base main --title "$title" --body "$body"
fi
