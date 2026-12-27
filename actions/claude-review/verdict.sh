#!/usr/bin/env bash
# prepare.sh と Claude の結果から、レビューとリスクをまとめた 1 行の JSON を標準出力へ出す。
# リスクは既定を high にし、自己変更パスに触れず、schema の検証を通った Claude の low だけを low にする (fail-closed)。
# 高リスクパスは paths に載せるだけで、リスクは Claude の判定に従う。自己変更パスに触れても、Claude のレビュー (要約と指摘) は残す。
#
# 入力 (env): FORCED_PATHS (自己変更パス。改行区切り), HIGH_RISK_PATHS (高リスクパス。改行区切り),
#             LIMIT_REASON (レビューの回数の上限で止めた理由。空なら止めていない), SKIP_REASON, CLAUDE_OUTCOME (steps.<id>.outcome),
#             STRUCTURED_OUTPUT_FILE (claude-code-action の structured_output を書いたファイル。ファイルで受ける理由は action.yml),
#             EXECUTION_FILE (claude-code-action の execution_file。SDK のメッセージの配列)
# 出力: {"risk": "low"|"high", "source": "path"|"claude"|"limit"|"error", "risk_reason": str,
#        "claude_risk": "low"|"high"|null, "summary": str, "findings": [...], "paths": [...], "review_error": str,
#        "cost_usd": num|null, "num_turns": num|null, "duration_ms": num|null, "model": str|null}
#   source はリスクの出どころ。path は自己変更パス、claude は Claude の判定、limit は回数の上限で Claude を呼ばなかったこと、
#   error は Claude のレビューを得られなかったこと。
#   review_error はレビューを得られなかった理由で、得られたときは空。
#   cost_usd などは execution_file の result と init の行から取る。Claude が失敗しても費用はかかるので取る
set -euo pipefail

readonly FORCED_PATHS=${FORCED_PATHS:-}
readonly HIGH_RISK_PATHS=${HIGH_RISK_PATHS:-}
readonly LIMIT_REASON=${LIMIT_REASON:-}
readonly SKIP_REASON=${SKIP_REASON:-}
readonly CLAUDE_OUTCOME=${CLAUDE_OUTCOME:-}
: "${STRUCTURED_OUTPUT_FILE:?}"
# export しない。子のプロセスの環境に載せると、環境変数の上限で jq が起動できなくなる
structured_output=$(< "$STRUCTURED_OUTPUT_FILE")
readonly structured_output
readonly EXECUTION_FILE=${EXECUTION_FILE:-}

# 費用は記録のためだけに使う。読めないときは null にし、判定は止めない
readonly USAGE_NULL='{"cost_usd":null,"num_turns":null,"duration_ms":null,"model":null}'
usage=$USAGE_NULL
if [ -n "$EXECUTION_FILE" ] && [ -r "$EXECUTION_FILE" ]; then
  if ! usage=$(jq -c '
      def num: if type == "number" then . else null end;
      def str: if type == "string" then . else null end;
      ([.[] | objects | select(.type == "result")] | last) as $result
      | ([.[] | objects | select(.type == "system" and .subtype == "init")] | first) as $init
      | {cost_usd: ($result.total_cost_usd | num), num_turns: ($result.num_turns | num),
         duration_ms: ($result.duration_ms | num), model: ($init.model | str)}
    ' "$EXECUTION_FILE" 2>&1); then
    printf '::warning::failed to read the execution file, record the cost as null: %s\n' "$usage" >&2
    usage=$USAGE_NULL
  fi
fi
readonly usage

# schema.json と同じ制約を jq で確かめる。Claude Code の schema 検証に頼り切らない
readonly VALID='
  def nonempty: type == "string" and length > 0;
  def finding:
    type == "object"
    and ((keys - ["aspect", "severity", "path", "line", "problem", "suggestion"]) | length) == 0
    and (.aspect | IN("correctness", "design", "readability", "testing", "security", "documentation"))
    and (.severity | IN("must", "should", "nit"))
    and (.path | nonempty)
    and (.problem | nonempty)
    and (.suggestion | nonempty)
    and ((has("line") | not) or (.line | type == "number" and . == floor and . >= 1));
  type == "object"
  and ((keys - ["summary", "findings", "risk", "risk_reason"]) | length) == 0
  and (.summary | nonempty)
  and (.findings | type == "array" and all(.[]; finding))
  and (.risk | IN("low", "high"))
  and (.risk_reason | nonempty)
'

# Claude のレビューを確かめ、使えないなら理由を review_error に入れる
review='null'
review_error=""
if [ -n "$LIMIT_REASON" ]; then
  review_error=$LIMIT_REASON
elif [ -n "$SKIP_REASON" ]; then
  review_error=$SKIP_REASON
elif [ "$CLAUDE_OUTCOME" != success ]; then
  review_error="Claude の step が成功しなかった (outcome: ${CLAUDE_OUTCOME:-なし})"
elif [ -z "$structured_output" ]; then
  review_error="Claude の structured_output が空"
elif ! err=$(printf '%s' "$structured_output" | jq empty 2>&1); then
  review_error="Claude の structured_output が JSON として読めない: $err"
elif ! printf '%s' "$structured_output" | jq -e "$VALID" > /dev/null; then
  review_error="Claude の structured_output が schema に合わない"
else
  review=$(printf '%s' "$structured_output" | jq -c .)
fi
readonly review review_error

# review は標準入力で渡す。引数 1 つにも環境変数と同じ 128 KiB の上限が掛かる
printf '%s' "$review" | jq -c --arg review_error "$review_error" --arg limit "$LIMIT_REASON" --arg forced "$FORCED_PATHS" \
  --arg paths "$HIGH_RISK_PATHS" \
  --argjson usage "$usage" '
  . as $review
  | ($paths | split("\n") | map(select(. != ""))) as $paths
  | (if $limit != "" then
       {risk: "high", source: "limit", risk_reason: $limit}
     elif $forced != "" then
       {risk: "high", source: "path", risk_reason: "claude-review 自身の判定を決めるファイルに触れている"}
     elif $review == null then
       {risk: "high", source: "error", risk_reason: $review_error}
     else
       {risk: $review.risk, source: "claude", risk_reason: $review.risk_reason}
     end)
  + {
      claude_risk: ($review.risk // null),
      summary: ($review.summary // ""),
      findings: ($review.findings // []),
      paths: $paths,
      review_error: $review_error
    }
  + $usage
'
