#!/usr/bin/env bash
# 開いている PR を全て調べ、条件 (decide.jq) を満たすものから、マージする 1 本を GITHUB_OUTPUT へ書く。
# 見た目が変わる low の PR には、ラベル hold を付ける。PR ごとの結果は GITHUB_STEP_SUMMARY に書く。
# 1 本に絞るのは、次の PR を、前のマージの後の main の CI を見てから入れるため。
# 読み取りに 1 つでも失敗したら、何もマージさせずに失敗で終える。
#
# 入力 (env): MODE (on / dry-run。ほかの値では何もしない), REPO (owner/name), AUTHOR (対象の PR の作者), BASE (マージ先),
#             VISUAL_PATHS (見た目が変わるパスの正規表現。改行区切り), WORK_DIR (絶対パス), GITHUB_OUTPUT, GITHUB_STEP_SUMMARY
#             CLAUDE_REVIEW_BIN (claude-review の fetch-bin.sh が置いたバイナリ。MODE が on か dry-run のときに要る)
# 出力 (GITHUB_OUTPUT): merge-number, merge-sha (対象が無いとき、dry-run のときは空)
set -euo pipefail

: "${REPO:?}" "${AUTHOR:?}" "${BASE:?}" "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}" "${GITHUB_STEP_SUMMARY:?}"
readonly MODE=${MODE:-}
readonly VISUAL_PATHS=${VISUAL_PATHS:-}
if [[ "$WORK_DIR" != /* ]]; then
  printf 'sweep: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly SCRIPT_DIR

finish() {
  printf 'merge-number=%s\nmerge-sha=%s\n' "$1" "$2" >> "$GITHUB_OUTPUT"
}

if [ "$MODE" != on ] && [ "$MODE" != dry-run ]; then
  printf '自動マージは止まっている (mode: %s)\n' "${MODE:-なし}" >> "$GITHUB_STEP_SUMMARY"
  finish "" ""
  exit 0
fi

: "${CLAUDE_REVIEW_BIN:?}"
readonly REVIEW_DIR="$SCRIPT_DIR/../claude-review"
mkdir -p "$WORK_DIR"

# 全ページを読み、ページの配列を 1 つの配列にする
get_all() {
  gh api --paginate --slurp "$1" > "$WORK_DIR/pages.json"
  jq 'add // []' "$WORK_DIR/pages.json"
}

get_check_runs() {
  gh api "repos/$REPO/commits/$1/check-runs?check_name=ci-status-check&filter=latest" > "$WORK_DIR/checks.json"
  jq '.check_runs' "$WORK_DIR/checks.json"
}

# .github/ に触れる PR の差分が、gh-manage の固定先を進めるだけかを出す (true / false)。引数は base と head の SHA。
# 差分は調べた head の SHA に固定して取る。取れなければ false にし、その PR だけを止める
pins_verified() {
  if ! gh api -H 'Accept: application/vnd.github.diff' "repos/$REPO/compare/$1...$2" > "$WORK_DIR/pr.diff"; then
    printf 'false\n'
    return
  fi
  DIFF_FILE="$WORK_DIR/pr.diff" "$REVIEW_DIR/verify-pins.sh"
}

get_all "repos/$REPO/pulls?state=open&base=$BASE&per_page=100" > "$WORK_DIR/pulls.json"
jq -r --arg author "$AUTHOR" --arg repo "$REPO" '
  [.[] | select(.user.login == $author and .head.repo.full_name == $repo) | .number] | sort[]
' "$WORK_DIR/pulls.json" > "$WORK_DIR/numbers.txt"

{
  printf '### 低リスクの PR の自動マージ (%s)\n\n' "$MODE"
  printf '| PR | 結果 | 欠けている条件 |\n| --- | --- | --- |\n'
} >> "$GITHUB_STEP_SUMMARY"

get_check_runs "$BASE" > "$WORK_DIR/main-check-runs.json"

merge_number=""
merge_sha=""
while IFS= read -r number; do
  gh api "repos/$REPO/pulls/$number" > "$WORK_DIR/pull.json"
  sha=$(jq -r '.head.sha' "$WORK_DIR/pull.json")
  # 新しい順に返るので、最初のページだけを読む
  gh api "repos/$REPO/commits/$sha/statuses?per_page=100" > "$WORK_DIR/statuses.json"
  get_check_runs "$sha" > "$WORK_DIR/check-runs.json"
  get_all "repos/$REPO/pulls/$number/reviews?per_page=100" > "$WORK_DIR/reviews.json"
  get_all "repos/$REPO/pulls/$number/files?per_page=100" > "$WORK_DIR/files.json"
  get_all "repos/$REPO/issues/$number/timeline?per_page=100" > "$WORK_DIR/timeline.json"
  pins=false
  if jq -e 'any(.[]; .filename, (.previous_filename // empty) | startswith(".github/"))' "$WORK_DIR/files.json" > /dev/null; then
    pins=$(pins_verified "$(jq -r '.base.sha' "$WORK_DIR/pull.json")" "$sha")
  fi

  jq -n --slurpfile pull "$WORK_DIR/pull.json" --slurpfile statuses "$WORK_DIR/statuses.json" \
    --slurpfile reviews "$WORK_DIR/reviews.json" --slurpfile check_runs "$WORK_DIR/check-runs.json" \
    --slurpfile files "$WORK_DIR/files.json" --slurpfile timeline "$WORK_DIR/timeline.json" \
    --slurpfile main_check_runs "$WORK_DIR/main-check-runs.json" \
    --argjson pins_verified "$pins" \
    '{pull: $pull[0], statuses: $statuses[0], reviews: $reviews[0], check_runs: $check_runs[0], files: $files[0],
      timeline: $timeline[0], main_check_runs: $main_check_runs[0], pins_verified: $pins_verified}' > "$WORK_DIR/facts.json"
  jq --arg base "$BASE" --arg visual_paths "$VISUAL_PATHS" -f "$SCRIPT_DIR/decide.jq" "$WORK_DIR/facts.json" \
    > "$WORK_DIR/decision.json"

  action=$(jq -r '.action' "$WORK_DIR/decision.json")
  reasons=$(jq -r '.reasons | join("、")' "$WORK_DIR/decision.json")
  case "$action" in
    merge)
      if [ -z "$merge_number" ]; then
        merge_number=$number
        merge_sha=$sha
        result="マージする"
      else
        result="次の回で調べ直す"
      fi
      ;;
    hold)
      result="hold を付ける"
      if [ "$MODE" = on ]; then
        gh api --method POST "repos/$REPO/issues/$number/labels" -f "labels[]=hold" > /dev/null
      fi
      ;;
    stop) result="止める" ;;
    *)
      printf 'sweep: unexpected action: %s\n' "$action" >&2
      exit 1
      ;;
  esac
  printf '| #%s | %s | %s |\n' "$number" "$result" "$reasons" >> "$GITHUB_STEP_SUMMARY"
done < "$WORK_DIR/numbers.txt"

if [ "$MODE" = on ]; then
  finish "$merge_number" "$merge_sha"
else
  finish "" ""
fi
