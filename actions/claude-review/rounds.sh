#!/usr/bin/env bash
# Claude を呼ぶ前に、claude-review がこの PR に書いたレビューを読み、上限 (MAX_ROUNDS) に達していれば呼ばせない。
# この script は reviews API を読むだけで、数えて決めるのは claude-review rounds (cmd/claude-review)。コマンドには token を見せない。
# 数え方は claude-review comment の round と揃える (この action の bot が書き、本文がマーカーで始まるレビュー。隠したものも数える)。
# 上限の知らせは別のマーカーで始まるので、数に入らない。
#
# run の再実行 (RUN_ATTEMPT が 2 以上) は、人が上限の後に追加で回す操作として扱い、数えずに通す。
# ラベルの付け直しは新しい run になるので、必ず数える。
#
# 入力 (env): REPO, PR_NUMBER, MAX_ROUNDS, RUN_ATTEMPT, WORK_DIR (絶対パス), GITHUB_OUTPUT,
#             CLAUDE_REVIEW_BIN (fetch-bin.sh が置いた claude-review のバイナリ)
# 出力 (GITHUB_OUTPUT): proceed (true / false), limit-reason (上限に達したときの理由), skip-reason (数えられなかったときの理由)
#   数えられないときも呼ばせない (fail-closed)。理由はどちらも 1 行で、exit 0 で終える。
#   MAX_ROUNDS か RUN_ATTEMPT が 1 以上の整数でなければ、何も出さずに exit 非 0。
set -euo pipefail

: "${REPO:?}" "${PR_NUMBER:?}" "${MAX_ROUNDS:?}" "${RUN_ATTEMPT:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}" "${CLAUDE_REVIEW_BIN:?}"
if [[ "$WORK_DIR" != /* ]]; then
  printf 'rounds: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi

# 読めなかったときは REVIEWS_FILE を空にして渡し、コマンドに止めさせる。再実行では数えないので読まない
reviews_file=""
if [ "$RUN_ATTEMPT" = 1 ]; then
  mkdir -p "$WORK_DIR"
  # public なら contents: read の token でも読める。private では pull-requests: read が要る
  if gh api --paginate --slurp "repos/$REPO/pulls/$PR_NUMBER/reviews?per_page=100" > "$WORK_DIR/rounds.json"; then
    reviews_file="$WORK_DIR/rounds.json"
  fi
fi
readonly reviews_file

env -u GH_TOKEN -u GITHUB_TOKEN REVIEWS_FILE="$reviews_file" "$CLAUDE_REVIEW_BIN" rounds
