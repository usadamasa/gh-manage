#!/usr/bin/env bash
# 差分が gh-manage の固定先を進めるだけで、新しい commit が全て gh-manage の main に入っていれば true、
# そうでなければ false を標準出力へ出す。差分の行の形は claude-review pins (cmd/claude-review) が見る。
# gh-manage は public で、fork の commit も usadamasa/gh-manage@<sha> で引けるため、main に入っているかを確かめる。
# compare の status が ahead か identical なら、main はその commit を含む。API の失敗は、確かめられなかったものとして扱う。
# auto-merge-low の sweep.sh も呼ぶ。
#
# 入力 (env): DIFF_FILE (差分の本文。空なら取れなかった), CLAUDE_REVIEW_BIN, GH_TOKEN (compare API を読む。コマンドには見せない)
set -euo pipefail

: "${CLAUDE_REVIEW_BIN:?}"
readonly PIN_REPO=usadamasa/gh-manage

pin_commits=$(env -u GH_TOKEN -u GITHUB_TOKEN DIFF_FILE="${DIFF_FILE:-}" "$CLAUDE_REVIEW_BIN" pins)
readonly pin_commits
verified=false
if [[ -n "$pin_commits" ]]; then
  verified=true
  while IFS= read -r commit; do
    pin_status=$(gh api "repos/$PIN_REPO/compare/$commit...main" --jq .status) || pin_status=unavailable
    if [[ "$pin_status" != ahead && "$pin_status" != identical ]]; then
      verified=false
    fi
  done <<< "$pin_commits"
fi
printf '%s\n' "$verified"
