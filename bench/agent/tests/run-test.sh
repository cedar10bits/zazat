#!/bin/bash
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/zazat-test.XXXXXX")
export GOPROXY=off GOTOOLCHAIN=local
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/py/asyncio" "$tmp/py/test"
printf 'def broken(:\n' > "$tmp/py/test/broken.py"
printf 'def good(): pass\n' > "$tmp/py/asyncio/good.py"
python3 -I "$W/truthgen/pydump.py" "$tmp/py" asyncio | jq -se 'map(.File) == ["asyncio/good.py"]' > /dev/null
cp "$tmp/py/test/broken.py" "$tmp/py/asyncio/broken.py"
if python3 -I "$W/truthgen/pydump.py" "$tmp/py" asyncio > /dev/null 2> "$tmp/error"; then exit 1; fi
grep -q 'asyncio/broken.py' "$tmp/error"

mkdir -p "$tmp/repos/md" "$tmp/out space" "$tmp/help"
git -C "$tmp/repos/md" init -q
cat > "$tmp/claude" <<'MOCK'
#!/bin/bash
printf '%s' "$2" > "$PROMPT_FILE"
printf '%s\n' "$PWD" "$@" > "$PROMPT_FILE.args"
printf '%s\n' '{"type":"result","result":"answer","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":1},"num_turns":1,"permission_denials":[],"total_cost_usd":0,"duration_api_ms":1}'
exit "${MOCK_RC:-0}"
MOCK
chmod +x "$tmp/claude"
export CLAUDE_BIN="$tmp/claude" REPOS_DIR="$tmp/repos" PROMPT_FILE="$tmp/prompt"
MODEL=mock-model "$W/run.sh" guide "$tmp/out space" new m1 1
[[ $(head -1 "$tmp/prompt.args") = "$tmp/repos/md" ]]
grep -qx mock-model "$tmp/prompt.args"
[[ $(cat "$tmp/out space/.mode") = guide ]]
[[ $(cat "$tmp/out space/new-m1-1.ans") = answer ]]
grep -q '\.markdown \.md' "$tmp/prompt"
"$W/run.sh" guide "$tmp/out space" old m1 1
if grep -q '\.markdown' "$tmp/prompt"; then exit 1; fi
if "$W/run.sh" help "$tmp/out space" new m1 1; then exit 1; fi
if "$W/drive.sh" help "$tmp/out space"; then exit 1; fi
if "$W/run.sh" help "$tmp/missing" new m1 1; then exit 1; fi
"$W/run.sh" help "$tmp/help" new m1 1
grep -q 'zazat --help' "$tmp/prompt"
"$W/run.sh" guide "$tmp/out space" r m1 1
if grep -q 'zazat --help' "$tmp/prompt"; then exit 1; fi

export MOCK_RC=7
if "$W/run.sh" guide "$tmp/out space" new m1 2; then exit 1; fi
[[ $(jq -r .rc "$tmp/out space/new-m1-2.time") = 7 ]]
unset MOCK_RC
"$W/run.sh" guide "$tmp/out space" new m1 2
[[ $(jq -r .rc "$tmp/out space/new-m1-2.time") = 0 ]]
(cd "$tmp" && CLAUDE_BIN=./claude "$W/run.sh" guide "$tmp/out space" new m1 3)
"$W/summarize.sh" "$tmp/out space"
[[ $(jq -s 'length' "$tmp/out space/summary.jsonl") = 5 ]]

export MOCK_RC=7
if "$W/run.sh" guide "$tmp/out space" new m1 4; then exit 1; fi
rm "$tmp/out space/new-m1-4.ans"
: > "$tmp/out space/new-m1-4.jsonl"
"$W/summarize.sh" "$tmp/out space"
jq -se 'map(select(.a == "new" and .r == "4")) | .[0] | .rc == 7 and .fn > 0 and .fp == 0 and (.ok|not)' "$tmp/out space/summary.jsonl" > /dev/null

mkdir "$tmp/self"
for truth in "$W/tasks/"*.truth; do
  id=$(basename "$truth" .truth)
  cp "$truth" "$tmp/self/new-$id-1.ans"
  cp "$tmp/out space/new-m1-1.jsonl" "$tmp/self/new-$id-1.jsonl"
  cp "$tmp/out space/new-m1-1.time" "$tmp/self/new-$id-1.time"
done
sed -E 's/^([^.]+)\.(.+)$/func (receiver *\1) \2()/; s/^/1. /' "$W/tasks/g2.truth" > "$tmp/self/new-g2-2.ans"
cp "$tmp/self/new-g2-1.jsonl" "$tmp/self/new-g2-2.jsonl"
cp "$tmp/self/new-g2-1.time" "$tmp/self/new-g2-2.time"
"$W/summarize.sh" "$tmp/self"
jq -se 'length == 18 and all(.ok)' "$tmp/self/summary.jsonl" > /dev/null

{ printf 'Here is the requested list:\n'; cat "$W/tasks/g2.truth"; printf 'This completes the requested list.\n'; } > "$tmp/self/new-g2-2.ans"
"$W/summarize.sh" "$tmp/self"
jq -se 'map(select(.t == "g2" and .r == "2")) | .[0] | .ok and .fn == 0 and .fp == 0' "$tmp/self/summary.jsonl" > /dev/null
printf 'extraName\n' >> "$tmp/self/new-g2-2.ans"
"$W/summarize.sh" "$tmp/self"
jq -se 'map(select(.t == "g2" and .r == "2")) | .[0] | (.ok|not) and .fn == 0 and .fp == 1' "$tmp/self/summary.jsonl" > /dev/null

jq -se -f "$W/report.jq" "$tmp/self/summary.jsonl" > /dev/null
jq -nc '["r","old","new"][] as $arm | ["g1","g2"][] as $task |
  {a:$arm,t:$task,calls:(if $arm == "r" then 1 elif $arm == "new" then 2
                       elif $task == "g1" then 2 else 8 end)}' |
  jq -s -f "$W/ratio.jq" |
  jq -e '.[0] | .lang == "Go" and .medians.old.calls == 5 and
    (.ratios["old/r"].calls - 4 | fabs < 1e-9) and
    (.ratios["new/r"].calls - 2 | fabs < 1e-9) and
    (.ratios["new/old"].calls - 0.5 | fabs < 1e-9)' > /dev/null

unset MOCK_RC
mkdir "$tmp/repos/go"
git -C "$tmp/repos/go" init -q
REPS=0 "$W/drive.sh" guide "$tmp/warm"
[[ ! -s "$tmp/warm/summary.jsonl" ]]
for arm in r old new; do
  [[ -s "$tmp/warm/warmup/$arm-g5-w.ans" ]]
done

mkdir -p "$tmp/setup/bench/agent" "$tmp/shims" "$tmp/corpus"
cp "$W/setup.sh" "$tmp/setup/bench/agent/setup.sh"
for repo in go py ts md; do
  mkdir "$tmp/corpus/$repo"
  git -C "$tmp/corpus/$repo" init -q
  printf '%s\n' "$repo" > "$tmp/corpus/$repo/file"
  git -C "$tmp/corpus/$repo" add file
  git -C "$tmp/corpus/$repo" -c user.name=Test -c user.email=test@example.invalid commit -qm fixture
done
cat > "$tmp/shims/go" <<'MOCK'
#!/bin/bash
if [[ ${FAIL_BUILD:-} = 1 && $PWD = */new ]]; then exit 1; fi
printf '#!/bin/bash\n' > "$3"
chmod +x "$3"
MOCK
cat > "$tmp/shims/git" <<'MOCK'
#!/bin/bash
if [[ $1 = -C && $3 = archive && $2 = */corpus/* ]]; then
  printf '%s\n' "$2" >> "$CORPUS_ARCHIVES"
  [[ ${FAIL_CORPUS:-} != "${2##*/}" ]] || exit 1
  exec "$REAL_GIT" "$@"
elif [[ $1 = -C && $3 = archive && $2 = */setup/bench/agent/../.. ]]; then
  printf '%s\n' "$2" >> "$ARCHIVES"
  tar -cf - --files-from /dev/null
else
  exec "$REAL_GIT" "$@"
fi
MOCK
chmod +x "$tmp/shims/go" "$tmp/shims/git"
export REAL_GO=$(command -v go) REAL_GIT=$(command -v git) ARCHIVES="$tmp/archives" CORPUS_ARCHIVES="$tmp/corpus-archives"
export PATH="$tmp/shims:$PATH" CORPUS_REPOS="$tmp/corpus"
if FAIL_BUILD=1 "$tmp/setup/bench/agent/setup.sh"; then exit 1; fi
if FAIL_CORPUS=py "$tmp/setup/bench/agent/setup.sh"; then exit 1; fi
[[ -d "$tmp/setup/bench/agent/repos/go/.git" && ! -e "$tmp/setup/bench/agent/repos/py" ]]
"$tmp/setup/bench/agent/setup.sh"
[[ $(wc -l < "$ARCHIVES" | tr -d ' ') = 3 ]]
[[ $(grep -c '/go$' "$CORPUS_ARCHIVES") = 1 ]]
"$tmp/setup/bench/agent/setup.sh"
[[ $(wc -l < "$ARCHIVES" | tr -d ' ') = 3 ]]
[[ $(grep -c '/go$' "$CORPUS_ARCHIVES") = 1 ]]
for repo in go py ts md; do [[ -d "$tmp/setup/bench/agent/repos/$repo/.git" ]]; done

command="zazat a | timeout 5 zazat b; bash -c 'zazat c'; echo zazat; /tmp/zazat; zazat_extra; myzazat"
jq -n --arg command "$command" '{type:"assistant",message:{content:[{type:"tool_use",name:"Bash",input:{command:$command}}]}}' > "$tmp/self/new-g2-3.jsonl"
cp "$tmp/self/new-g2-1.ans" "$tmp/self/new-g2-3.ans"
cp "$tmp/self/new-g2-1.time" "$tmp/self/new-g2-3.time"
"$W/summarize.sh" "$tmp/self"
jq -se 'map(select(.t == "g2" and .r == "3")) | .[0].zz == 4' "$tmp/self/summary.jsonl" > /dev/null

mkdir -p "$tmp/fixtures/go" "$tmp/fixtures/py/pkg" "$tmp/fixtures/ts"
printf 'package fixture\ntype T struct { Ready bool }\nfunc (T) Run() { go Run() }\nfunc Run() {}\n' > "$tmp/fixtures/go/f.go"
printf 'class C:\n    def f(self):\n        raise ValueError()\n' > "$tmp/fixtures/py/pkg/f.py"
printf 'interface C { optional?: string; required: string }\nfunction f() {}\n' > "$tmp/fixtures/ts/f.ts"
(cd "$W/truthgen/godump" && GOCACHE="$tmp/go-cache" "$REAL_GO" build -o "$tmp/godump" .)
"$tmp/godump" "$tmp/fixtures/go" | jq -se 'any(.[]; .Kind == "field" and .Name == "Ready" and .Type == "bool") and any(.[]; .Name == "Run" and .Recv == "T" and (.Body | index("go")))' > /dev/null
python3 -I "$W/truthgen/pydump.py" "$tmp/fixtures/py" pkg | jq -se 'any(.[]; .Name == "f" and .Recv == "C" and (.Body | index("raise")))' > /dev/null
if (cd "$W/truthgen" && NODE_PATH="$W/src/node/node_modules" node -e 'require.resolve(process.env.TYPESCRIPT_PATH || "typescript")' > /dev/null 2>&1); then
  NODE_PATH="$W/src/node/node_modules" node "$W/truthgen/tsdump.js" "$tmp/fixtures/ts" | jq -se 'any(.[]; .Name == "optional" and .Recv == "C" and .Opt) and any(.[]; .Name == "f" and .Kind == "func")' > /dev/null
else
  printf '%s\n' 'TypeScript tests skipped. Run the following in bench/agent to enable them:' 'npm install --prefix src/node --no-save --package-lock=false typescript@6.0.3 marked@18.4.1' >&2
fi

cat > "$tmp/fixtures/py/pkg/uses.py" <<'PY'
class Sample:
    flag = True
    def run(self, needle):
        self.value = needle
        def nested():
            self.hidden = 1
    def ignored(self):
        """needle"""
        pass
async def call():
    return object().needle
PY
python3 -I "$W/truthgen/pyuses.py" "$tmp/fixtures/py" pkg needle > "$tmp/actual"
printf 'Sample.run\ncall\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/actual"
python3 -I "$W/truthgen/pymembers.py" "$tmp/fixtures/py/pkg/uses.py" Sample > "$tmp/actual"
printf 'field flag\nfield value\nmethod ignored\nmethod run\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/actual"

mkdir "$tmp/fixtures/md"
cat > "$tmp/fixtures/md/ch1.md" <<'MD'
# Outer
intro phrase
## Inner
```sh
# fake
phrase
```
end
# Next
phrase
MD
cat > "$tmp/md.jsonl" <<'JSON'
{"File":"ch1.md","Text":"Outer","Start":1,"End":8}
{"File":"ch1.md","Text":"Inner","Start":3,"End":8}
{"File":"ch1.md","Text":"Next","Start":9,"End":10}
JSON
python3 -I "$W/truthgen/mdlines.py" "$tmp/fixtures/md" '^ch' phrase > "$tmp/actual"
printf 'ch1.md:2\nch1.md:6\nch1.md:10\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/actual"
python3 -I "$W/truthgen/mdresolve.py" "$tmp/md.jsonl" < "$tmp/actual" > "$tmp/resolved"
printf 'Inner\nNext\nOuter\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/resolved"
python3 -I "$W/truthgen/mdpick.py" "$tmp/md.jsonl" "$tmp/fixtures/md" '^ch' 3 2 1 > "$tmp/picks"
[[ $(wc -l < "$tmp/picks" | tr -d ' ') = 5 ]]
[[ $(grep -Ec '^ch1\.md:[5-8]$' "$tmp/picks") = 3 ]]

cat > "$tmp/defs.jsonl" <<'JSON'
{"File":"f.go","Kind":"func","Name":"first","Recv":"","Start":1,"End":8,"Body":["select"]}
{"File":"f.go","Kind":"method","Name":"second","Recv":"T","Start":10,"End":16,"Body":[]}
{"File":"f_test.go","Kind":"func","Name":"test","Recv":"","Start":1,"End":8,"Body":["select"]}
JSON
python3 -I "$W/truthgen/picklines.py" "$tmp/defs.jsonl" 'go$' select 1 1 1 > "$tmp/picks"
[[ $(wc -l < "$tmp/picks" | tr -d ' ') = 2 ]]
python3 -I "$W/truthgen/resolve.py" "$tmp/defs.jsonl" < "$tmp/picks" > "$tmp/actual"
printf 'T.second\nfirst\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/actual"
python3 -I "$W/truthgen/resolve.py" "$tmp/defs.jsonl" select < "$tmp/picks" > "$tmp/actual"
printf 'first\n' > "$tmp/expected"
diff -u "$tmp/expected" "$tmp/actual"

if "$W/truthgen/gen.sh" --invalid > /dev/null 2> "$tmp/error"; then exit 1; fi
grep -q 'usage: gen.sh' "$tmp/error"

if (cd "$W/truthgen" && NODE_PATH="$W/src/node/node_modules" node -e 'require.resolve(process.env.TYPESCRIPT_PATH || "typescript")' > /dev/null 2>&1); then
  cat > "$tmp/fixtures/ts/uses.ts" <<'TS'
class Sample {
  run() { return needle; }
  ignored() { return "needle"; }
}
const call = () => needle;
TS
  NODE_PATH="$W/src/node/node_modules" node "$W/truthgen/tsuses.js" "$tmp/fixtures/ts" uses.ts needle > "$tmp/actual"
  printf 'Sample.run\ncall\n' > "$tmp/expected"
  diff -u "$tmp/expected" "$tmp/actual"
fi
if (cd "$W/truthgen" && NODE_PATH="$W/src/node/node_modules" node -e 'require.resolve(process.env.MARKED_PATH || "marked")' > /dev/null 2>&1); then
  NODE_PATH="$W/src/node/node_modules" node "$W/truthgen/mddump.js" "$tmp/fixtures/md" | jq -se 'length == 3 and .[0].Text == "Outer" and .[0].End == 8 and .[1].Text == "Inner" and .[1].Parent == "Outer" and .[1].End == 8 and .[2].Start == 9' > /dev/null
else
  printf '%s\n' 'marked tests skipped. Run the following in bench/agent to enable them:' 'npm install --prefix src/node --no-save --package-lock=false typescript@6.0.3 marked@18.4.1' >&2
fi
