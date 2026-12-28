#!/usr/bin/env bash
# actions/claude-review/binary.txt の版と sha256 を、gh-manage の Release のタグに合わせて書き換える。
# sha256 はその Release の claude-review-checksums.txt から取る。
# usage: pin-claude-review.sh <tag>   (例: pin-claude-review.sh v2026.1228.16)
set -euo pipefail

if [ "$#" -ne 1 ] || [[ ! "$1" =~ ^v[0-9]{4}\.[0-9]{4}\.[0-9]+$ ]]; then
  printf 'usage: pin-claude-review.sh <tag>  (vYYYY.MMDD.N)\n' >&2
  exit 2
fi
readonly TAG=$1
REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
readonly REPO_ROOT
readonly PIN_FILE="$REPO_ROOT/actions/claude-review/binary.txt"

checksums=$(curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
  "https://github.com/usadamasa/gh-manage/releases/download/$TAG/claude-review-checksums.txt")
readonly checksums

lines=()
for platform in linux-amd64 linux-arm64; do
  sha256=$(awk -v name="claude-review-$platform" '$2 == name { print $1; exit }' <<< "$checksums")
  if [[ ! "$sha256" =~ ^[0-9a-f]{64}$ ]]; then
    printf 'pin-claude-review: no sha256 for %s in the checksums of %s\n' "$platform" "$TAG" >&2
    exit 1
  fi
  lines+=("$platform $sha256")
done

# 先頭のコメントは残し、固定の 3 行だけを入れ替える
header=$(grep '^#' "$PIN_FILE")
readonly header
printf '%s\n' "$header" "version $TAG" "${lines[@]}" > "$PIN_FILE"
