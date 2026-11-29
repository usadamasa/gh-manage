#!/usr/bin/env bash
# prepare.sh と Claude の結果から、レビューとリスクをまとめた 1 行の JSON を標準出力へ出す。
# リスクは既定を high にし、固定パスに触れず、schema の検証を通った Claude の low だけを low にする (fail-closed)。
# 固定パスに触れても、Claude のレビュー (要約と指摘) は残す。
#
# 入力 (env): FORCED_PATHS (改行区切り), SKIP_REASON, CLAUDE_OUTCOME (steps.<id>.outcome), STRUCTURED_OUTPUT
# 出力: {"risk": "low"|"high", "source": "path"|"claude"|"error", "risk_reason": str,
#        "claude_risk": "low"|"high"|null, "summary": str, "findings": [...], "paths": [...], "review_error": str}
#   source はリスクの出どころ。path は固定パス、claude は Claude の判定、error は Claude のレビューを得られなかったこと。
#   review_error はレビューを得られなかった理由で、得られたときは空
set -euo pipefail

readonly FORCED_PATHS=${FORCED_PATHS:-}
readonly SKIP_REASON=${SKIP_REASON:-}
readonly CLAUDE_OUTCOME=${CLAUDE_OUTCOME:-}
readonly STRUCTURED_OUTPUT=${STRUCTURED_OUTPUT:-}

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
if [ -n "$SKIP_REASON" ]; then
  review_error=$SKIP_REASON
elif [ "$CLAUDE_OUTCOME" != success ]; then
  review_error="Claude の step が成功しなかった (outcome: ${CLAUDE_OUTCOME:-なし})"
elif [ -z "$STRUCTURED_OUTPUT" ]; then
  review_error="Claude の structured_output が空"
elif ! err=$(printf '%s' "$STRUCTURED_OUTPUT" | jq empty 2>&1); then
  review_error="Claude の structured_output が JSON として読めない: $err"
elif ! printf '%s' "$STRUCTURED_OUTPUT" | jq -e "$VALID" > /dev/null; then
  review_error="Claude の structured_output が schema に合わない"
else
  review=$(printf '%s' "$STRUCTURED_OUTPUT" | jq -c .)
fi
readonly review review_error

jq -cn --argjson review "$review" --arg review_error "$review_error" --arg paths "$FORCED_PATHS" '
  ($paths | split("\n") | map(select(. != ""))) as $paths
  | (if ($paths | length) > 0 then
       {risk: "high", source: "path", risk_reason: "レビューに委ねない固定パスに触れている"}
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
'
