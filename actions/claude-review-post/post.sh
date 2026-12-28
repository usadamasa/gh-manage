#!/usr/bin/env bash
# claude-review verdict (cmd/claude-review) の判定を、PR のレビューのコメント (event は COMMENT) と head SHA の commit status に書く。
# 続けて、リスクのラベル (risk: low / risk: high) を付けて反対側を外し、起点のラベル (TRIGGER_LABEL) を外し、
# claude-review が前に書いたレビューを OUTDATED で隠す。ラベルを付け直せば、同じ PR をもう一度レビューできる。
# 上限で Claude を呼ばなかった判定 (source が limit) では、レビューの代わりに短い知らせ (limit.jq) を書き、
# 最後のレビューの指摘は隠さない。status とラベルは high のほかの判定と同じに書く。
# approve も request changes もしない。status の context は claude-review で、必須の check にはしない。
#
# 入力 (env): REPO (owner/name), PR_NUMBER, HEAD_SHA, RUN_URL, WORK_DIR (絶対パス), TRIGGER_LABEL,
#             VERDICT_FILE (claude-review verdict の出力を書いたファイル。中身が空なら error の high),
#             MAX_ROUNDS (レビューの回数の上限。既定 3)。verdict をファイルで受ける理由は action.yml
set -euo pipefail

: "${REPO:?}" "${PR_NUMBER:?}" "${HEAD_SHA:?}" "${RUN_URL:?}" "${WORK_DIR:?}" "${TRIGGER_LABEL:?}" "${VERDICT_FILE:?}"
if [[ "$WORK_DIR" != /* ]]; then
  printf 'post: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi
readonly MAX_ROUNDS=${MAX_ROUNDS:-3}
if [[ ! "$MAX_ROUNDS" =~ ^[1-9][0-9]*$ ]]; then
  printf 'post: MAX_ROUNDS must be a positive integer: %s\n' "$MAX_ROUNDS" >&2
  exit 2
fi
readonly CONTEXT=claude-review
# レビューの本文の先頭に置き、claude-review が書いたレビューを見分ける
readonly MARKER='<!-- claude-review -->'
# 上限の知らせの先頭に置く。MARKER で始まらないので、レビューの回数に入らず、最新のレビューを読む側にも拾われない
readonly LIMIT_MARKER='<!-- claude-review:limit -->'
# GitHub のレビューの本文の上限 (文字数)。action の input には出さず、テストが切り方を小さな値で確かめるのに使う
readonly MAX_BODY_CHARS=${MAX_BODY_CHARS:-65536}
if [[ ! "$MAX_BODY_CHARS" =~ ^[1-9][0-9]*$ ]]; then
  printf 'post: MAX_BODY_CHARS must be a positive integer: %s\n' "$MAX_BODY_CHARS" >&2
  exit 2
fi
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly SCRIPT_DIR

# export しない。子のプロセスの環境に載せると、環境変数の上限で jq や gh が起動できなくなる
verdict=$(< "$VERDICT_FILE")
readonly SHAPE='(.risk | IN("low", "high")) and (.risk_reason | type == "string") and (.summary | type == "string")
  and (.findings | type == "array") and (.paths | type == "array") and (.review_error | type == "string")
  and all(.paths[]; type == "string")
  and all(.findings[]; type == "object" and (.severity | IN("must", "should", "nit")) and (.aspect | type == "string")
    and (.path | type == "string") and (.problem | type == "string") and (.suggestion | type == "string")
    and (.line == null or (.line | type == "number" and . >= 1 and . == floor)))'
if [ -z "$verdict" ] || ! printf '%s' "$verdict" | jq -e "$SHAPE" > /dev/null; then
  verdict=$(jq -cn '"レビューの job から結果を受け取れなかった" as $why
    | {risk: "high", source: "error", risk_reason: $why, claude_risk: null, summary: "", findings: [], paths: [],
       review_error: $why}')
fi
readonly verdict

mkdir -p "$WORK_DIR"

# 前に書いたレビューを、今回を書く前に全てのページを読む。round の数えと、書いた後に隠す対象の両方に使う。
# 対象は、この token (viewer) が書き、本文がマーカーで始まるレビュー。PullRequestReview は Minimizable を実装する
# shellcheck disable=SC2016 # GraphQL の変数で、shell の展開ではない
readonly REVIEWS_QUERY='query($owner: String!, $name: String!, $number: Int!, $endCursor: String) { repository(owner: $owner, name: $name) { pullRequest(number: $number) { reviews(first: 100, after: $endCursor) { nodes { id viewerDidAuthor isMinimized body } pageInfo { hasNextPage endCursor } } } } }'
# 読めなくてもレビュー・status・ラベルは書く。round は null にして付け直しを止めさせ、最後に失敗で終える
reviews_read=true
if ! gh api graphql --paginate --slurp -f query="$REVIEWS_QUERY" -f owner="${REPO%%/*}" -f name="${REPO#*/}" \
  -F number="$PR_NUMBER" > "$WORK_DIR/reviews.json"; then
  reviews_read=false
  printf '[]' > "$WORK_DIR/reviews.json"
fi
readonly reviews_read
# round は今回を含めた番号。隠したレビューも数える
if [ "$reviews_read" = true ]; then
  round=$(jq --arg marker "$MARKER" '
    [.[].data.repository.pullRequest.reviews.nodes[] | select(.viewerDidAuthor and (.body | startswith($marker)))]
    | length + 1
  ' "$WORK_DIR/reviews.json")
else
  round=null
fi
readonly round

risk=$(printf '%s' "$verdict" | jq -r .risk)
source=$(printf '%s' "$verdict" | jq -r .source)
readonly risk source

if [ "$source" = limit ]; then
  jq -rn -f "$SCRIPT_DIR/limit.jq" --arg repo "$REPO" --arg pr "$PR_NUMBER" --arg sha "$HEAD_SHA" --arg run "$RUN_URL" \
    --arg marker "$LIMIT_MARKER" --arg reason "$(printf '%s' "$verdict" | jq -r .risk_reason)" --arg label "$TRIGGER_LABEL" \
    > "$WORK_DIR/review.md"
else
  printf '%s' "$verdict" | jq -r -f "$SCRIPT_DIR/render.jq" --arg repo "$REPO" --arg pr "$PR_NUMBER" \
    --arg sha "$HEAD_SHA" --arg run "$RUN_URL" --arg marker "$MARKER" --argjson limit "$MAX_BODY_CHARS" \
    --argjson round "$round" --argjson max_rounds "$MAX_ROUNDS" --arg label "$TRIGGER_LABEL" \
    > "$WORK_DIR/review.md"
fi

gh api --method POST "repos/$REPO/pulls/$PR_NUMBER/reviews" \
  -f event=COMMENT -f commit_id="$HEAD_SHA" -F body=@"$WORK_DIR/review.md" > "$WORK_DIR/new-review.json"
new_review_id=$(jq -r .node_id "$WORK_DIR/new-review.json")
readonly new_review_id

# high でも state は success にする。必須でない check でも failure は PR を赤く見せるため、risk は description で示す
gh api --method POST "repos/$REPO/statuses/$HEAD_SHA" \
  -f state=success -f context="$CONTEXT" -f description="risk: $risk ($source)" -f target_url="$RUN_URL" > /dev/null

# risk のラベルは gh-manage で宣言する。まだ無いリポジトリや付与・除去の失敗では warning だけにし、job を止めない
# (存在を先に確かめ、issues API に宣言の無いラベルを作らせない)。
# 反対側の除去は付与の成否に関わらず行う。high の PR に前の risk: low を残さない
risk_label="risk: $risk"
if [ "$risk" = low ]; then
  stale_label="risk: high"
else
  stale_label="risk: low"
fi
readonly risk_label stale_label
risk_path=$(jq -rn --arg label "$risk_label" '$label | @uri')
stale_path=$(jq -rn --arg label "$stale_label" '$label | @uri')
readonly risk_path stale_path
if ! out=$(gh api "repos/$REPO/labels/$risk_path" 2>&1); then
  printf '::warning::label %s is not available, skip adding it: %s\n' "$risk_label" "$out"
elif ! out=$(gh api --method POST "repos/$REPO/issues/$PR_NUMBER/labels" -f "labels[]=$risk_label" 2>&1); then
  printf '::warning::failed to add label %s: %s\n' "$risk_label" "$out"
fi
if ! out=$(gh api "repos/$REPO/issues/$PR_NUMBER/labels" 2>&1); then
  printf '::warning::failed to list labels of the pull request, skip removing %s: %s\n' "$stale_label" "$out"
elif printf '%s' "$out" | jq -e --arg label "$stale_label" 'any(.[]; .name == $label)' > /dev/null; then
  if ! out=$(gh api --method DELETE "repos/$REPO/issues/$PR_NUMBER/labels/$stale_path" 2>&1); then
    printf '::warning::failed to remove label %s: %s\n' "$stale_label" "$out"
  fi
fi

trigger_path=$(jq -rn --arg label "$TRIGGER_LABEL" '$label | @uri')
readonly trigger_path
gh api --method DELETE "repos/$REPO/issues/$PR_NUMBER/labels/$trigger_path" > /dev/null

# 前に書いたレビューと上限の知らせのうち、まだ隠していないものを隠し、最新の 1 件だけを見せる。
# 上限の知らせを書いたときは、前の知らせだけを隠し、最後のレビューの指摘を残す
# shellcheck disable=SC2016 # GraphQL の変数で、shell の展開ではない
readonly MINIMIZE_MUTATION='mutation($id: ID!) { minimizeComment(input: {subjectId: $id, classifier: OUTDATED}) { minimizedComment { isMinimized } } }'
if [ "$reviews_read" != true ]; then
  printf 'post: failed to read the previous reviews, so the round is unknown and they are not hidden\n' >&2
  exit 1
fi
jq -r --arg marker "$MARKER" --arg limit_marker "$LIMIT_MARKER" --arg source "$source" --arg new "$new_review_id" '
  .[].data.repository.pullRequest.reviews.nodes[]
  | select(.viewerDidAuthor and (.isMinimized | not) and .id != $new
      and (.body | startswith($limit_marker) or ($source != "limit" and startswith($marker))))
  | .id
' "$WORK_DIR/reviews.json" > "$WORK_DIR/outdated-reviews.txt"
while IFS= read -r review_id; do
  gh api graphql -f query="$MINIMIZE_MUTATION" -f id="$review_id" > /dev/null
done < "$WORK_DIR/outdated-reviews.txt"
