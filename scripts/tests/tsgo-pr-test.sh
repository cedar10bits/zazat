#!/bin/bash
set -euo pipefail
S=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/zazat-tsgo-test.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/bin"
cat > "$tmp/bin/gh" <<'MOCK'
#!/bin/bash
set -eu
echo "$*" >> "$GH_LOG"
if [[ $1 == pr && $2 == list ]]; then
    echo "${PR_NUMBER:-}"
fi
MOCK
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH" GH_LOG="$tmp/gh.log"
git init --bare "$tmp/origin.git"
git init -b main "$tmp/repo"
cd "$tmp/repo"
git config user.name test
git config user.email test@example.com
git remote add origin "$tmp/origin.git"
mkdir tscshim
version() {
    printf 'module example.com/test\n\nrequire github.com/microsoft/TypeScript/tsc %s\n' "$1" > tscshim/go.mod
    cp tscshim/go.mod go.mod
}
version v0.0.0-20261218193212-111111111111
touch go.sum tscshim/go.sum
git add .
git commit -m initial
git push origin main
"$S/tsgo-pr.sh"
[[ ! -e $GH_LOG ]]
[[ -z $(git ls-remote --heads origin refs/heads/deps/tsgo) ]]

version v0.0.0-20261218193212-222222222222
"$S/tsgo-pr.sh"
grep -q '^pr create .*222222222222' "$GH_LOG"
first=$(git rev-parse HEAD)
git switch main
version v0.0.0-20261218193212-222222222222
rm "$GH_LOG"
"$S/tsgo-pr.sh"
[[ ! -e $GH_LOG ]]
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$first" ]]

git switch main
echo 'unrelated change' > README.md
git add README.md
git commit -m unrelated
git push origin main
version v0.0.0-20261218193212-222222222222
"$S/tsgo-pr.sh"
[[ ! -e $GH_LOG ]]
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$first" ]]

git switch main
version v0.0.0-20261218193212-333333333333
export PR_NUMBER=42
"$S/tsgo-pr.sh"
grep -q '^pr edit 42 .*333333333333' "$GH_LOG"
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$(git rev-parse HEAD)" ]]

git switch main
version v1.2.3-rc.1
unset PR_NUMBER
rm "$GH_LOG"
"$S/tsgo-pr.sh"
grep -Fq 'pr create --head deps/tsgo --base main --title build: bump tsgo to v1.2.3-rc.1 --body https://github.com/microsoft/TypeScript/compare/111111111111...v1.2.3-rc.1' "$GH_LOG"
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$(git rev-parse HEAD)" ]]

last=$(git rev-parse HEAD)
git switch main
rm "$GH_LOG"
printf 'module example.com/test\n' > tscshim/go.mod
if "$S/tsgo-pr.sh" 2>"$tmp/err"; then exit 1; fi
grep -Fq 'Could not determine the new tsgo version' "$tmp/err"
[[ ! -e $GH_LOG ]]
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$last" ]]

git add tscshim/go.mod
git commit -m 'missing old requirement'
version v1.2.3
if "$S/tsgo-pr.sh" 2>"$tmp/err"; then exit 1; fi
grep -Fq 'Could not determine the old tsgo version' "$tmp/err"
[[ ! -e $GH_LOG ]]
[[ $(git ls-remote origin refs/heads/deps/tsgo | cut -f1) == "$last" ]]
