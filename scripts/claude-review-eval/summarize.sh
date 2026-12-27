#!/usr/bin/env bash
# collect.sh が書いた run ごとの結果を集計し、step summary 向けの Markdown を標準出力へ書く。
#
# 引数: 結果の JSON ファイル (1 つ以上)
# 入力 (env): CASE_NAME、PROMPT_REF
set -euo pipefail

: "${CASE_NAME:?}" "${PROMPT_REF:?}"
if [ "$#" -eq 0 ]; then
  printf 'summarize: 結果のファイルが無い\n' >&2
  exit 1
fi

jq -s -r --arg case_name "$CASE_NAME" --arg prompt_ref "$PROMPT_REF" '
  sort_by(.run) as $runs
  | ([$runs[].num_turns | numbers]) as $turns
  | "## claude-review eval: \($case_name) @ \($prompt_ref)",
    "",
    "run \($runs | length) 回、num_turns \($turns | sort | map(tostring) | join(", "))、費用の合計 \([$runs[].cost_usd | numbers] | add // 0) USD",
    "",
    "| label | runs |",
    "| --- | --- |",
    ($runs | group_by(.label) | map("| \(.[0].label) | \(length) |") | .[]),
    "",
    "### リスクと指摘",
    "",
    ($runs[] | "- run \(.run): \(.label) (outcome \(.outcome), num_turns \(.num_turns // "-"))",
      (if .risk == null then empty else "  - risk \(.risk): \(.risk_reason // "-" | gsub("\n"; " "))" end),
      (.findings[] | "  - \(.severity) `\(.path)\(if .line == null then "" else ":\(.line)" end)` \(.problem | gsub("\n"; " "))"))
' "$@"
