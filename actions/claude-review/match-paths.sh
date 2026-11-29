#!/usr/bin/env bash
# 標準入力のパス (1 行 1 つ) のうち、パターンファイルのどれかに当たるものを、重複を除いて整列して出す。
# usage: match-paths.sh <patterns-file>
set -euo pipefail

if [ "$#" -ne 1 ]; then
  printf 'usage: match-paths.sh <patterns-file>\n' >&2
  exit 2
fi
readonly PATTERNS_FILE=$1

patterns=$(grep -Ev '^[[:space:]]*(#|$)' "$PATTERNS_FILE" || [ "$?" -eq 1 ])
if [ -z "$patterns" ]; then
  printf 'match-paths: no pattern in %s\n' "$PATTERNS_FILE" >&2
  exit 2
fi
readonly patterns

# 大文字小文字を区別しない。macOS の既定のファイルシステムでは .Claude/ も .claude/ として読まれる。
# grep は当たる行が無いと exit 1 を返す。それ以外 (2 以上) はパターンの誤りなので止める
matched=$(grep -Ei -e "$patterns" || [ "$?" -eq 1 ])
if [ -n "$matched" ]; then
  printf '%s\n' "$matched" | LC_ALL=C sort -u
fi
