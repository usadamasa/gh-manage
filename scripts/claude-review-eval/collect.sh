#!/usr/bin/env bash
# 1 run の結果を 1 行の JSON にして標準出力へ書く。
# structured_output が JSON として読めなければ label を error にする (Claude が答えなかった run を分けて数える)。
#
# 入力 (env): RUN (run の番号)、CLASSIFY (case の classify.jq)、CLAUDE_OUTCOME (claude の step の outcome)、
#             STRUCTURED_OUTPUT_FILE、EXECUTION_FILE (空なら num_turns と cost_usd は null)
set -euo pipefail

: "${RUN:?}" "${CLASSIFY:?}" "${CLAUDE_OUTCOME:?}" "${STRUCTURED_OUTPUT_FILE:?}"
readonly EXECUTION_FILE=${EXECUTION_FILE:-}

usage='{"num_turns": null, "cost_usd": null}'
if [ -n "$EXECUTION_FILE" ] && [ -s "$EXECUTION_FILE" ]; then
  usage=$(jq -c '[.[] | select(.type == "result")] | last // {} | {num_turns, cost_usd: .total_cost_usd}' "$EXECUTION_FILE")
fi
readonly usage

if jq -e 'type == "object"' "$STRUCTURED_OUTPUT_FILE" > /dev/null 2>&1; then
  label=$(jq -r -f "$CLASSIFY" "$STRUCTURED_OUTPUT_FILE")
  findings=$(jq -c '.findings // []' "$STRUCTURED_OUTPUT_FILE")
  risk=$(jq -c '{risk: (.risk // null), risk_reason: (.risk_reason // null)}' "$STRUCTURED_OUTPUT_FILE")
else
  label=error
  findings='[]'
  risk='{"risk": null, "risk_reason": null}'
fi
readonly label findings risk

jq -n -c --argjson run "$RUN" --arg outcome "$CLAUDE_OUTCOME" --arg label "$label" \
  --argjson usage "$usage" --argjson findings "$findings" --argjson risk "$risk" \
  '{run: $run, outcome: $outcome, label: $label} + $risk + $usage + {findings: $findings}'
