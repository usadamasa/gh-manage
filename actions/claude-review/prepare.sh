#!/usr/bin/env bash
# PR の差分を base.sha...head.sha の compare API で取り、Claude を呼ぶかと、呼ぶときの prompt を GITHUB_OUTPUT へ書く。
# 差分は event の SHA に固定して取る (レビューと status を同じ head SHA に結びつける)。
#
# 入力 (env): REPO, BASE_SHA, HEAD_SHA, HAS_CLAUDE_TOKEN (true / false), WORK_DIR (絶対パス), GITHUB_OUTPUT
#             CLAUDE_REVIEW_BIN (fetch-bin.sh が置いた claude-review のバイナリ。高リスクパスの照合に使う)
#             MAX_FILES (既定 300。compare API が返す files の上限), MAX_DIFF_BYTES (既定 110000)
#             EXTRA_HIGH_RISK_PATHS (high-risk-paths.txt に足すパターン。改行区切り), REVIEW_INSTRUCTIONS (prompt に足す指示)
# 出力 (GITHUB_OUTPUT): call-claude (true / false), skip-reason, forced-paths, high-risk-paths, prompt, schema
#
# high-risk-paths は当たった高リスクパスで、一覧を prompt に渡して変更の内容を Claude に判定させる。
# forced-paths はそのうちの自己変更パス (self-paths.txt)。触れても Claude のレビューは呼ぶ (high に固定するのは claude-review verdict)。
# Claude を呼べない理由は skip-reason に書き、exit 0 で終える。
set -euo pipefail

: "${REPO:?}" "${BASE_SHA:?}" "${HEAD_SHA:?}" "${HAS_CLAUDE_TOKEN:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}"
: "${CLAUDE_REVIEW_BIN:?}"
readonly MAX_FILES=${MAX_FILES:-300}
readonly MAX_DIFF_BYTES=${MAX_DIFF_BYTES:-110000}
# claude-code-action は全ての input を JSON にした環境変数 (ALL_INPUTS) も作る。Linux は環境変数 1 つを 128 KiB (131072 bytes)
# までに限るので、prompt 以外の input の分として 8 KiB を空ける
readonly MAX_PROMPT_JSON_BYTES=122880
readonly EXTRA_HIGH_RISK_PATHS=${EXTRA_HIGH_RISK_PATHS:-}
readonly REVIEW_INSTRUCTIONS=${REVIEW_INSTRUCTIONS:-}

if [[ "$WORK_DIR" != /* ]]; then
  printf 'prepare: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
readonly SCRIPT_DIR
readonly COMPARE_PATH="repos/$REPO/compare/$BASE_SHA...$HEAD_SHA"

# ファイル一覧を取れた後に決まる。取れる前に終えるときは空のまま書く
forced_paths=""
high_risk_paths=""

# 複数行の値を、値に現れない区切りで GITHUB_OUTPUT へ書く
write_output() {
  local -r name=$1 value=$2
  local delim
  delim="CLAUDE_REVIEW_EOF_$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
  printf '%s<<%s\n%s\n%s\n' "$name" "$delim" "$value" "$delim" >> "$GITHUB_OUTPUT"
}

finish() {
  local -r out_call_claude=$1 out_skip_reason=$2 out_prompt=$3
  local schema
  schema=$(jq -c . "$SCRIPT_DIR/schema.json")
  printf 'call-claude=%s\n' "$out_call_claude" >> "$GITHUB_OUTPUT"
  write_output skip-reason "$out_skip_reason"
  write_output forced-paths "$forced_paths"
  write_output high-risk-paths "$high_risk_paths"
  write_output prompt "$out_prompt"
  write_output schema "$schema"
  exit 0
}

mkdir -p "$WORK_DIR"

if ! gh api "$COMPARE_PATH" > "$WORK_DIR/compare.json"; then
  finish false "差分のファイル一覧を compare API から取得できなかった" ""
fi
if ! jq -e '.files | type == "array"' "$WORK_DIR/compare.json" > /dev/null; then
  finish false "compare API の応答に files の配列が無い" ""
fi

jq -r '.files[] | .filename, (.previous_filename // empty)' "$WORK_DIR/compare.json" > "$WORK_DIR/files.txt"
# 共通の高リスクパスに、自己変更パスと、呼び出し側のリポジトリ固有のパターンを足して照合する。パターンの誤りは claude-review match-paths が
# exit 非 0 で止め、set -e でこの script も止まる (照合を飛ばして low 側へ通さない)
cat "$SCRIPT_DIR/high-risk-paths.txt" "$SCRIPT_DIR/self-paths.txt" > "$WORK_DIR/high-risk-paths.txt"
printf '\n%s\n' "$EXTRA_HIGH_RISK_PATHS" >> "$WORK_DIR/high-risk-paths.txt"
high_risk_paths=$("$CLAUDE_REVIEW_BIN" match-paths "$WORK_DIR/high-risk-paths.txt" < "$WORK_DIR/files.txt")
readonly high_risk_paths
forced_paths=$("$CLAUDE_REVIEW_BIN" match-paths "$SCRIPT_DIR/self-paths.txt" < "$WORK_DIR/files.txt")
readonly forced_paths

file_count=$(jq '.files | length' "$WORK_DIR/compare.json")
readonly file_count
if [ "$file_count" -ge "$MAX_FILES" ]; then
  finish false "変更ファイルが ${file_count} 件で、compare API の一覧が上限 ${MAX_FILES} 件で切れうる" ""
fi

if ! gh api -H 'Accept: application/vnd.github.diff' "$COMPARE_PATH" > "$WORK_DIR/pr.diff"; then
  finish false "差分の本文を compare API から取得できなかった" ""
fi
diff_bytes=$(wc -c < "$WORK_DIR/pr.diff" | tr -d ' ')
readonly diff_bytes
if [ "$diff_bytes" -gt "$MAX_DIFF_BYTES" ]; then
  finish false "差分が ${diff_bytes} bytes で、上限 ${MAX_DIFF_BYTES} bytes を超える" ""
fi

if [ "$HAS_CLAUDE_TOKEN" != true ]; then
  finish false "secret CLAUDE_CODE_OAUTH_TOKEN が未設定で、Claude を呼べない" ""
fi

# 差分と、PR の側が決められるファイル名の一覧は、run ごとに乱数の名前 (128 bit) を付けた <diff-...> と
# <high-risk-paths-...> の要素に入れる。PR の側は名前を当てられないので、要素を閉じて続きを指示として読ませることはできない
nonce=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
readonly nonce
readonly tag="diff-$nonce" paths_tag="high-risk-paths-$nonce"
prompt="$(sed -e "s/<diff>/<${tag}>/g" -e "s/<high-risk-paths>/<${paths_tag}>/g" "$SCRIPT_DIR/prompt.md")"
if [ -n "$REVIEW_INSTRUCTIONS" ]; then
  prompt="$prompt

## このリポジトリ固有の指示

$REVIEW_INSTRUCTIONS"
fi
prompt="$prompt

<${paths_tag}>
${high_risk_paths:-なし}
</${paths_tag}>

<${tag}>
$(cat "$WORK_DIR/pr.diff")
</${tag}>"
readonly prompt
prompt_json_bytes=$(printf '%s' "$prompt" | jq -Rs . | wc -c | tr -d ' ')
readonly prompt_json_bytes
if [ "$prompt_json_bytes" -gt "$MAX_PROMPT_JSON_BYTES" ]; then
  finish false "prompt が JSON にすると ${prompt_json_bytes} bytes で、環境変数で渡せる上限 ${MAX_PROMPT_JSON_BYTES} bytes を超える (差分は ${diff_bytes} bytes)" ""
fi
finish true "" "$prompt"
