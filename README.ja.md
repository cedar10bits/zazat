# zazat

[English](https://github.com/cedar10bits/zazat/blob/main/README.md)

ソースコードの定義（関数・メソッド・型・フィールド・定数・変数）と Markdown の見出しを、ディレクトリ横断で一覧・検索する CLI。コーディングエージェントや人が、grep してファイル全体を読む代わりに、定義を探して必要な範囲だけを読むために使い、往復と読む量が減る。対応言語は Go、Python、TypeScript、JavaScript、Markdown。

[zat](https://github.com/bglgwyng/zat)（LLM コーディングエージェント向けのコードアウトラインビューア）に着想を得た。zazat は独自のパーサを持つ別個の Go 製プログラム。

## インストール

[GitHub Releases](https://github.com/cedar10bits/zazat/releases) からお使いの OS・CPU 向けのアーカイブをダウンロードし、展開した `zazat` を PATH の通った場所に置く。

ソースからビルドするには、Go 1.27 以上で、リポジトリを clone して次を実行する。

```sh
go install .
```

## 出力と走査

出力は既定では 1 定義 1 行の `path:start-end  [container] signature`。

- PATH がファイル 1 つならパスを省き、1 行の定義は `start` のみを出す。
- ディレクトリは再帰的に走査し、`.gitignore` と `.git/info/exclude` に従う。`--no-ignore` で無効にする（`--hidden` は含まない）。
- 走査中の symlink は飛ばす。辿るには symlink を PATH に指定する。
- `-g GLOB` は表示されるパスではなく、各 PATH からの相対パスに照合する glob で絞り込む（`zazat internal -g 'cli/*.go'`）。先頭が `!` なら除外。
- 隠しファイルは `--hidden` で含める。
- 走査中は平均行長が 1000 バイト以上の JavaScript・TypeScript ファイルを飛ばし、`--include-minified` で含める。

## 名前から探す

```sh
zazat internal --name '^Extract' -k function,method
```

- 正規表現は部分一致で、アンカーは自分で付ける。
- `-i` は大文字小文字を区別せず、`-F` はパターンを文字列そのものとして扱い、`-w` は単語の境界でだけ一致させる。`--name`、`-Q`、`--sig`、`--grep` に効く。
- `--exported` は公開の定義だけ、`--unexported` はそれ以外だけを出す。同時に指定すると 2 で終わる。JS/TS の `protected` は非公開側、CommonJS の `module.exports` は使わない（CommonJS のトップレベル定義は `--unexported` にすべて出る）、Markdown の見出しは常に公開、Python は `__all__` がモジュール直下の公開・非公開を決める。
- `-k` を省くとフィールドは出ない。出すには `-k field`。
- 関数本体の中のローカル定義は、外から名前で参照できないので出ない。ファイル全体を IIFE で囲んだ JS は何も出ない。
- Python のメソッド内で代入される `self.x` は、`-k field` でクラスのフィールドとして表示できる。
- 出力は 16000 バイトまで。超えると、続きを出す `--skip N` が stderr に出る。`--limit N` は件数の上限で、`--no-limit` は予算を外す。
- 本文は出さない。`--body` で付ける。

## 一致行から定義を読む

```sh
zazat internal --grep 'Malformed'
```

一致した行を、行番号付きでそれを囲む最も内側の定義の下に出す。字面だけを照合し、コメントも対象になる。

- 定義の外にある一致行は出ない。
- 一致行は出力の予算の中で、定義ごとに 10 行以上を配分する。予算を外すには `--no-limit`。1000 バイトを超える行は、目印を含めても短くなるなら最初の一致の周りを残して切る。長さは `--max-columns N` で変え、`--max-columns 0` で切らない。
- フィールドは `-k field` か `--in` を指定したときだけ、一致行の帰属先になる。それ以外では型に帰属する。
- 一致した定義の本文を読むには、次の節を使う。

## 定義の本文を読む

定義の本文は `PATH:LINE[-END]` で読む。行番号には `--grep` の出力のものを使える。

```sh
zazat internal/python/pyparse/parse.go:84 --body
```

- `--body` も出力の予算に収める。予算より大きい定義は `... lines N-M omitted (--no-limit)` の行で終わる。1000 バイトを超える行は、目印を含めても短くなるなら先頭を残して切る。`--max-columns 0` で切らない。
- Python の docstring は要約行だけ。`--doc` で全文を出し、範囲の開始も先頭の doc コメントに移す。

## 型の全メンバーを見る

```sh
zazat internal/python/pyparse --in File
```

- `--in` は container の完全一致。入れ子は `Outer.Inner`。
- `-k` を省くとフィールドを含む全種別が出る。メソッドだけなら `-k method`。
- 継承やトレイトを経由したメンバーは対象外。

## 機械可読な出力と終了コード

`--json` は JSON Lines で、1 定義を 1 オブジェクトにして出す。キーは `kind`、`subkind`、`name`、`container`、`qualified_name`、`signature`、`exported`、`language`、`path`、`start_line`、`end_line`、`doc_start_line`。次が加わる。

- `declared_type`: 型注釈のあるフィールド・定数・変数。
- `body`: `--body` のとき。`--max-columns` を超える行から省いたバイト数があれば `body_bytes_omitted` も。定義が出力の予算より大きいときは、省いた行数を `body_lines_omitted` に入れる。予算を超えた後の定義には `body` を付けない。
- `matches`: `--grep` のとき。`matches_omitted` は出力の予算で省いた一致行の数、一致行の `text_bytes_omitted` はその `text` から省いたバイト数。

`jq` に渡すときは `--no-limit` を付ける。

| 終了コード | 意味 |
| --- | --- |
| 0 | 成功 |
| 1 | 一致なし。stderr に `zazat: no definitions found`、`--grep` では `zazat: no definitions with matching lines`、`--skip` が全件を飛ばしたときは `zazat: --skip N skips all M definitions`、1 件だけを飛ばしたときは `zazat: --skip N skips the only definition` |
| 2 | 使い方の誤り（空の PATH を含む）、読めない PATH、不正な行範囲。走査中に読めないファイルやディレクトリがあった場合も 2 で、他の結果を出力した後に stderr にエラーを出す |

## コーディングエージェントから使う

`AGENTS.md` や `CLAUDE.md` などのエージェント向け指示ファイルに貼る。

````markdown
- When the goal is locating a specific definition or getting a structural
  overview, outline first, then Read only the ranges you need. For `.cjs
  .cts .go .js .jsx .markdown .md .mjs .mts .py .pyi .ts .tsx`, search with
  `zazat`, which lists definitions with line ranges, in place of grep:
  `zazat [PATH[:LINE[-END]]...] [--in TYPE] [-k function,method,type,field,constant,variable,heading] [--name RE] [--sig RE] [--exported] [--max-depth N] [--body|--numbered-body|--grep RE] [--no-limit]`
  PATH is a file or directory (walked recursively; default `.`), and
  `PATH:LINE` returns the definition enclosing that line. `-k` takes a
  comma-separated list and `--in` an exact name; fields are listed only with
  `-k field`, or `--in` without `-k`. Narrow with `--name` when you know the
  definition's name, adding `--in` when you also know its container type. To
  find a token inside definitions, use `--grep` instead of printing their
  bodies. Answer from the `--grep` headers and matching lines when they are
  evidence enough; read the relevant range only when conditions or
  surrounding context are missing. When you need source, add `--body`
  (`--numbered-body` to cite lines) in the first query, and never copy its
  `... omitted` marker lines (docstrings and cut bodies, in any indent), or a
  line cut with a `[... N bytes omitted (--max-columns 0)]` marker, into an
  edit. Read `zazat --help` only when you need something the synopsis
  lacks. Skip this when the whole file must be read anyway.
````

## ベンチマーク

出典は[エージェントのベンチマーク](https://github.com/cedar10bits/zazat/blob/main/bench/agent/README.md)（再現手順つき）。Claude Code の `claude-sonnet-5-5` に 17 課題のソース探索をツールの組み合わせごとに 5 回ずつ解かせた。zazat を使える条件では、プロンプトにその使い方を含めた。Apple M2 で 2026-12-12 に開始。コーパスは Go 1.27.5 の標準ライブラリ、CPython v3.15.3 の `Lib/`、TypeScript v6.0.3 のコンパイラ、rust-lang/book（`nostarch-third-printing`）。回答が構文木（Markdown は字句解析器）から求めた正解と一致し、終了コードが 0 の試行を正答とする。

| ツール | 正答 | 呼び出し | 入力トークン | 実時間（秒） | 費用（USD） |
| --- | ---: | ---: | ---: | ---: | ---: |
| rg、grep | 75/85 | 477 | 5,598,986 | 2,157 | 5.96 |
| rg、grep、zazat `ccb9fb0` | 85/85 | 277 | 3,527,391 | 851 | 2.60 |

全課題の合計で、誤答の試行も含む。言語別では、zazat を加えた費用は rg・grep だけの場合に比べ、4 つのコーパスすべてでおよそ 0.5〜0.7 倍だった。単一モデルの測定で、課題ごとの反復数は少ない。

## ライセンス

MIT。リリースのアーカイブには、依存ライブラリと Go 自体のライセンスを集めた `THIRD_PARTY_LICENSES` を同梱する。
