#!/usr/bin/env bash
# claude-review verdict (cmd/claude-review) の判定を、PR のレビューのコメント (event は COMMENT) と head SHA の commit status に書く。
# 続けて、リスクのラベル (risk: low / risk: high) を付けて反対側を外し、起点のラベル (TRIGGER_LABEL) を外し、
# claude-review が前に書いたレビューを OUTDATED で隠す。ラベルを付け直せば、同じ PR をもう一度レビューできる。
# 上限で Claude を呼ばなかった判定 (source が limit) では、レビューの代わりに短い知らせを書き、
# 最後のレビューの指摘は隠さない。status とラベルは high のほかの判定と同じに書く。
# approve も request changes もしない。status の context は claude-review で、必須の check にはしない。
#
# この script は GitHub への読み書きだけをする。verdict の形の検査、round の数え、本文の描画、隠すレビューの選び出しは
# claude-review comment (cmd/claude-review) が行う。コマンドには token を見せない。
# コマンドを取れなかったとき (CLAUDE_REVIEW_BIN が空か実行できない) は、決まった文の error の high を書き、最後に失敗で終える。
#
# 入力 (env): REPO (owner/name), PR_NUMBER, HEAD_SHA, RUN_URL, WORK_DIR (絶対パス), TRIGGER_LABEL,
#             VERDICT_FILE (claude-review verdict の出力を書いたファイル。中身が空なら error の high),
#             CLAUDE_REVIEW_BIN (fetch-bin.sh が置いた claude-review のバイナリ),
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
# コマンドを取れなかったときの本文の先頭に置く。claude-review comment が書く上限の知らせのマーカーと同じにする。
# レビューのマーカーで始まらないので、レビューの回数に入らず (取得の一時的な失敗で回数を減らさない)、最新のレビューを読む側にも拾われない。
# 次のレビューと次の知らせは、このコメントを隠す
readonly NOTICE_MARKER='<!-- claude-review:limit -->'
# GitHub のレビューの本文の上限 (文字数)。action の input には出さず、テストが切り方を小さな値で確かめるのに使う
readonly MAX_BODY_CHARS=${MAX_BODY_CHARS:-65536}
if [[ ! "$MAX_BODY_CHARS" =~ ^[1-9][0-9]*$ ]]; then
  printf 'post: MAX_BODY_CHARS must be a positive integer: %s\n' "$MAX_BODY_CHARS" >&2
  exit 2
fi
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

# 本文を WORK_DIR/review.md に書かせ、書き込みに使う値 (risk, source, 隠すレビューの ID) を受け取る。
# round は今回を含めた番号で、隠したレビューも数える。前のレビューを読めなかったときは REVIEWS_FILE を空にし、round を null にさせる。
# verdict は環境変数に載せない (環境変数の上限で gh が起動できなくなる)
if [ "$reviews_read" = true ]; then
  reviews_file="$WORK_DIR/reviews.json"
else
  reviews_file=""
fi
readonly reviews_file
bin_ready=true
if [ -x "${CLAUDE_REVIEW_BIN:-}" ]; then
  plan=$(env -u GH_TOKEN -u GITHUB_TOKEN REVIEWS_FILE="$reviews_file" BODY_FILE="$WORK_DIR/review.md" \
    MAX_ROUNDS="$MAX_ROUNDS" MAX_BODY_CHARS="$MAX_BODY_CHARS" "$CLAUDE_REVIEW_BIN" comment)
else
  bin_ready=false
  printf '%s\n' "$NOTICE_MARKER" \
    "### claude-review · error · [\`${HEAD_SHA:0:7}\`](https://github.com/$REPO/pull/$PR_NUMBER/commits/$HEAD_SHA) · [run]($RUN_URL)" \
    '' '> [!CAUTION]' '> claude-review のコマンドを用意できず、レビューの結果を書けなかった。risk は high にした。' '' \
    "<!-- claude-review:agent レビューを得られなかった。ラベル ${TRIGGER_LABEL//>/} を付け直さず、run の失敗を報告する。 -->" \
    > "$WORK_DIR/review.md"
  plan='{"risk":"high","source":"error","outdated":[]}'
fi
readonly bin_ready plan
risk=$(jq -r .risk <<< "$plan")
source=$(jq -r .source <<< "$plan")
readonly risk source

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
# 上限の知らせを書いたときは、前の知らせだけを隠し、最後のレビューの指摘を残す (選ぶのは claude-review comment)
# shellcheck disable=SC2016 # GraphQL の変数で、shell の展開ではない
readonly MINIMIZE_MUTATION='mutation($id: ID!) { minimizeComment(input: {subjectId: $id, classifier: OUTDATED}) { minimizedComment { isMinimized } } }'
if [ "$bin_ready" != true ]; then
  printf 'post: the claude-review command is not available, so the verdict is not written and the previous reviews are not hidden\n' >&2
  exit 1
fi
if [ "$reviews_read" != true ]; then
  printf 'post: failed to read the previous reviews, so the round is unknown and they are not hidden\n' >&2
  exit 1
fi
# 今回のレビューは、読んだ一覧に入っていても隠さない
jq -r --arg new "$new_review_id" '.outdated[] | select(. != $new)' <<< "$plan" > "$WORK_DIR/outdated-reviews.txt"
while IFS= read -r review_id; do
  gh api graphql -f query="$MINIMIZE_MUTATION" -f id="$review_id" > /dev/null
done < "$WORK_DIR/outdated-reviews.txt"
