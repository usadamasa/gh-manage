#!/usr/bin/env bash
# 評価する prompt.md (PROMPT_FILE) を ACTION_DIR の写しに差し込み、その prepare.sh を case の固定した差分で動かす。
# compare API の代わりに gh-shim が case の差分を返すので、prompt は本番と同じ組み立てになる。
# 差分は case の pr.diff。case.json に head_sha があれば、先に compare API で base_sha...head_sha の差分を取って使う
# (大きな差分をリポジトリに置かない)。
# 評価する ref からは prompt.md だけを取る。その ref の script は secret を持つ job で動かさない
#
# 入力 (env): CASE_DIR (case.json を持つ)、ACTION_DIR (信頼できる actions/claude-review)、
#             PROMPT_FILE (評価する prompt.md)、WORK_DIR (絶対パス)、GITHUB_OUTPUT、GH_TOKEN (head_sha の case で使う)
# 出力 (GITHUB_OUTPUT): actions/claude-review/prepare.sh と同じ (call-claude、skip-reason、forced-paths、high-risk-paths、prompt、schema)
set -euo pipefail

: "${CASE_DIR:?}" "${ACTION_DIR:?}" "${PROMPT_FILE:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}"

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
readonly SCRIPT_DIR
readonly CASE_JSON="$CASE_DIR/case.json"

# 値が文字列でなければ止める (null を "null" として prompt に入れない)
case_field() {
  local -r name=$1
  if ! jq -e --arg name "$name" '.[$name] | type == "string"' "$CASE_JSON" > /dev/null; then
    printf 'prepare: %s に文字列の %s が無い\n' "$CASE_JSON" "$name" >&2
    exit 1
  fi
  jq -r --arg name "$name" '.[$name]' "$CASE_JSON"
}

base_sha=$(case_field base_sha)
readonly base_sha
high_risk_paths=$(case_field high_risk_paths)
readonly high_risk_paths
review_instructions=$(case_field review_instructions)
readonly review_instructions

rm -rf "$WORK_DIR/eval-action"
mkdir -p "$WORK_DIR/eval-bin" "$WORK_DIR/eval-action"
cp -R "$ACTION_DIR/." "$WORK_DIR/eval-action/"
cp "$PROMPT_FILE" "$WORK_DIR/eval-action/prompt.md"
cp "$SCRIPT_DIR/gh-shim" "$WORK_DIR/eval-bin/gh"
chmod +x "$WORK_DIR/eval-bin/gh"

if jq -e 'has("head_sha")' "$CASE_JSON" > /dev/null; then
  repo=$(case_field repo)
  head_sha=$(case_field head_sha)
  case_diff="$WORK_DIR/eval-case.diff"
  gh api -H 'Accept: application/vnd.github.diff' "repos/$repo/compare/$base_sha...$head_sha" > "$case_diff"
else
  case_diff="$CASE_DIR/pr.diff"
fi
readonly case_diff

# compare API の files を差分のヘッダから作る。削除したファイルは +++ が /dev/null なので --- の側を使う
awk '
  /^--- a\// { old = substr($0, 7) }
  /^\+\+\+ / { if ($2 == "/dev/null") { print old } else { print substr($0, 7) } }
' "$case_diff" | jq -R '{filename: .}' | jq -s '{files: .}' > "$WORK_DIR/eval-compare.json"

PATH="$WORK_DIR/eval-bin:$PATH" \
  EVAL_DIFF="$case_diff" EVAL_COMPARE="$WORK_DIR/eval-compare.json" \
  REPO=eval/case BASE_SHA="$base_sha" HEAD_SHA=0000000000000000000000000000000000000000 HAS_CLAUDE_TOKEN=true \
  EXTRA_HIGH_RISK_PATHS="$high_risk_paths" REVIEW_INSTRUCTIONS="$review_instructions" \
  "$WORK_DIR/eval-action/prepare.sh"
