#!/bin/bash
set -euo pipefail
W=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$W"/{repos,src,bin}
stage=$(mktemp -d "$W/src/setup.XXXXXX")
trap 'rm -rf "$stage"' EXIT
export GOCACHE="$W/src/go-cache"

build_arm() {
  local arm=$1 rev=$2
  [[ -x "$W/bin/$arm/zazat" ]] && return
  mkdir -p "$stage/$arm" "$W/bin/$arm"
  git -C "$W/../.." archive "$rev" | tar -xf - -C "$stage/$arm"
  (cd "$stage/$arm" && go build -o "$stage/zazat-$arm" .)
  mv "$stage/zazat-$arm" "$W/bin/$arm/zazat"
}

corpus() {
  local key=$1 url=$2 tag=$3 sub=$4
  local target="$W/repos/$1" tree="$stage/corpus-$1"
  [[ -d "$target/.git" ]] && return
  if [[ -e "$target" ]]; then
    echo "$target exists but is not a completed corpus" >&2
    return 1
  fi
  mkdir "$tree"
  if [[ -n ${CORPUS_REPOS:-} ]]; then
    git -C "$CORPUS_REPOS/$key" archive HEAD | tar -xf - -C "$tree"
  elif [[ $key = go && -n ${GO_SRC:-} ]]; then
    cp -R "$GO_SRC/." "$tree/"
  else
    git clone -q --depth 1 --branch "$tag" --filter=blob:none --no-checkout "$url" "$stage/$key"
    git -C "$stage/$key" sparse-checkout set "$sub"
    git -C "$stage/$key" checkout -q --detach
    cp -R "$stage/$key/$sub/." "$tree/"
  fi
  git -C "$tree" init -q
  git -C "$tree" add -f -- .
  git -C "$tree" -c user.name=Benchmark -c user.email=benchmark@example.invalid \
    -c commit.gpgsign=false commit -qm "$tag"
  mv "$tree" "$target"
}

build_arm old 5bdbcaf
build_arm new ccb9fb0
corpus go https://github.com/golang/go.git go1.27.5 src
corpus py https://github.com/python/cpython.git v3.15.3 Lib
corpus ts https://github.com/microsoft/TypeScript.git v6.0.3 src/compiler
corpus md https://github.com/rust-lang/book.git nostarch-third-printing src
