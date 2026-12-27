#!/usr/bin/env bash
# Claude を呼ぶ前に、claude-review がこの PR に書いたレビューを数え、上限 (MAX_ROUNDS) に達していれば呼ばせない。
# 数え方は claude-review-post/post.sh の round と揃える (この action の bot が書き、本文がマーカーで始まるレビュー。隠したものも数える)。
# post.sh の上限の知らせは別のマーカーで始まるので、数に入らない。
#
# run の再実行 (RUN_ATTEMPT が 2 以上) は、人が上限の後に追加で回す操作として扱い、数えずに通す。
# ラベルの付け直しは新しい run になるので、必ず数える。
#
# 入力 (env): REPO, PR_NUMBER, MAX_ROUNDS, RUN_ATTEMPT, WORK_DIR (絶対パス), GITHUB_OUTPUT
# 出力 (GITHUB_OUTPUT): proceed (true / false), limit-reason (上限に達したときの理由), skip-reason (数えられなかったときの理由)
#   数えられないときも呼ばせない (fail-closed)。理由はどちらも 1 行で、exit 0 で終える。
set -euo pipefail

: "${REPO:?}" "${PR_NUMBER:?}" "${MAX_ROUNDS:?}" "${RUN_ATTEMPT:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}"
if [[ "$WORK_DIR" != /* ]]; then
  printf 'rounds: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi
if [[ ! "$MAX_ROUNDS" =~ ^[1-9][0-9]*$ ]]; then
  printf 'rounds: MAX_ROUNDS must be a positive integer: %s\n' "$MAX_ROUNDS" >&2
  exit 2
fi
if [[ ! "$RUN_ATTEMPT" =~ ^[1-9][0-9]*$ ]]; then
  printf 'rounds: RUN_ATTEMPT must be a positive integer: %s\n' "$RUN_ATTEMPT" >&2
  exit 2
fi
readonly MARKER='<!-- claude-review -->'
readonly AUTHOR='github-actions[bot]'

finish() {
  local -r proceed=$1 limit_reason=$2 skip_reason=$3
  printf 'proceed=%s\nlimit-reason=%s\nskip-reason=%s\n' "$proceed" "$limit_reason" "$skip_reason" >> "$GITHUB_OUTPUT"
  exit 0
}

if [ "$RUN_ATTEMPT" -gt 1 ]; then
  finish true "" ""
fi

mkdir -p "$WORK_DIR"
# public なら contents: read の token でも読める。private では pull-requests: read が要る
if ! gh api --paginate --slurp "repos/$REPO/pulls/$PR_NUMBER/reviews?per_page=100" > "$WORK_DIR/rounds.json"; then
  finish false "" "レビューの回数を数えられなかった (private のリポジトリでは judge の job に pull-requests: read が要る)"
fi
if ! count=$(jq -e --arg marker "$MARKER" --arg author "$AUTHOR" '
    [.[][] | select(.user.login == $author and (.body | startswith($marker)))] | length
  ' "$WORK_DIR/rounds.json"); then
  finish false "" "レビューの回数を数えられなかった (reviews API の応答の形が想定と違う)"
fi
readonly count
if [ "$count" -ge "$MAX_ROUNDS" ]; then
  finish false "レビューの回数が上限 (${MAX_ROUNDS} 回) に達しているので、Claude を呼ばなかった" ""
fi
finish true "" ""
