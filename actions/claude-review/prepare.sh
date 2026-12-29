#!/usr/bin/env bash
# PR の差分を base.sha...head.sha の compare API で取り、Claude を呼ぶかと、呼ぶときの prompt を GITHUB_OUTPUT へ書く。
# 差分は event の SHA に固定して取る (レビューと status を同じ head SHA に結びつける)。
# この script は compare API を読むだけで、高リスクパスの照合、Claude を呼ぶかの判断、prompt の組み立ては
# claude-review prepare (cmd/claude-review) が行う。コマンドには token を見せない。
#
# 入力 (env): REPO, BASE_SHA, HEAD_SHA, HAS_CLAUDE_TOKEN (true / false), WORK_DIR (絶対パス), GITHUB_OUTPUT
#             CLAUDE_REVIEW_BIN (fetch-bin.sh が置いた claude-review のバイナリ)
#             MAX_FILES (既定 300。compare API が返す files の上限), MAX_DIFF_BYTES (既定 110000)
#             EXTRA_HIGH_RISK_PATHS (high-risk-paths.txt に足すパターン。改行区切り), REVIEW_INSTRUCTIONS (prompt に足す指示)
# 出力 (GITHUB_OUTPUT): call-claude (true / false), skip-reason, forced-paths, high-risk-paths, prompt, schema
#
# high-risk-paths は当たった高リスクパスで、一覧を prompt に渡して変更の内容を Claude に判定させる。
# forced-paths はそのうちの自己変更パス (self-paths.txt)。触れても Claude のレビューは呼ぶ (high に固定するのは claude-review verdict)。
# gh-manage の固定先を進めるだけの差分で、新しい commit が gh-manage の main に入っていれば、forced-paths は空になる。
# Claude を呼べない理由は skip-reason に書き、exit 0 で終える。パターンの誤りは exit 非 0 で止める (照合を飛ばして low 側へ通さない)。
#
# 差分の上限 (110,000 bytes) の理由: claude-code-action は全ての input を JSON にした環境変数も作る。Linux は環境変数 1 つを
# 128 KiB までに限るので、prompt を JSON にした大きさが 122,880 bytes を超えるときも Claude を呼ばない
set -euo pipefail

: "${REPO:?}" "${BASE_SHA:?}" "${HEAD_SHA:?}" "${HAS_CLAUDE_TOKEN:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}"
: "${CLAUDE_REVIEW_BIN:?}"
readonly MAX_FILES=${MAX_FILES:-300}
readonly PIN_REPO=usadamasa/gh-manage

if [[ "$WORK_DIR" != /* ]]; then
  printf 'prepare: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
readonly SCRIPT_DIR
readonly COMPARE_PATH="repos/$REPO/compare/$BASE_SHA...$HEAD_SHA"

mkdir -p "$WORK_DIR"

# 取れなかったものは、ファイルの名前を空にしてコマンドへ渡す。理由はコマンドが skip-reason に書く。
# ファイル一覧が上限で切れうるか、応答に files の配列が無いときは、差分の本文を取りに行かない
compare_file=""
diff_file=""
if gh api "$COMPARE_PATH" > "$WORK_DIR/compare.json"; then
  compare_file="$WORK_DIR/compare.json"
  if jq -e --argjson max "$MAX_FILES" '.files | type == "array" and length < $max' "$compare_file" > /dev/null \
    && gh api -H 'Accept: application/vnd.github.diff' "$COMPARE_PATH" > "$WORK_DIR/pr.diff"; then
    diff_file="$WORK_DIR/pr.diff"
  fi
fi
readonly compare_file diff_file

# gh-manage の固定先を進めるだけの差分なら、新しい commit が全て gh-manage の main に入っているかを確かめる
# (gh-manage は public で、fork の commit も usadamasa/gh-manage@<sha> で引けるため)。
# compare の status が ahead か identical なら、main はその commit を含む。API の失敗は、確かめられなかったものとして扱う
pin_commits=$(env -u GH_TOKEN -u GITHUB_TOKEN DIFF_FILE="$diff_file" "$CLAUDE_REVIEW_BIN" pins)
readonly pin_commits
pins_verified=false
if [[ -n "$pin_commits" ]]; then
  pins_verified=true
  while IFS= read -r commit; do
    pin_status=$(gh api "repos/$PIN_REPO/compare/$commit...main" --jq .status) || pin_status=unavailable
    if [[ "$pin_status" != ahead && "$pin_status" != identical ]]; then
      pins_verified=false
    fi
  done <<< "$pin_commits"
fi
readonly pins_verified

env -u GH_TOKEN -u GITHUB_TOKEN COMPARE_FILE="$compare_file" DIFF_FILE="$diff_file" ACTION_DIR="$SCRIPT_DIR" \
  MAX_FILES="$MAX_FILES" PINS_VERIFIED="$pins_verified" "$CLAUDE_REVIEW_BIN" prepare
