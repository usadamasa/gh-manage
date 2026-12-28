#!/usr/bin/env bash
# binary.txt が固定した版の claude-review のバイナリを gh-manage の Release から取り、sha256 を確かめて WORK_DIR/bin に置く。
# sha256 が合わない物は置かず、exit 非 0 で止める (確かめていない物を token のある job で動かさない)。
# Release は public なので token は要らない。この script を呼ぶ step には token を渡さない。
#
# 入力 (env): WORK_DIR (絶対パス), GITHUB_OUTPUT
# 出力 (GITHUB_OUTPUT): bin (置いたバイナリの絶対パス)
set -euo pipefail

: "${WORK_DIR:?}" "${GITHUB_OUTPUT:?}"
if [[ "$WORK_DIR" != /* ]]; then
  printf 'fetch-bin: WORK_DIR must be absolute: %s\n' "$WORK_DIR" >&2
  exit 2
fi
SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
readonly SCRIPT_DIR
readonly PIN_FILE="$SCRIPT_DIR/binary.txt"
readonly RELEASES_URL='https://github.com/usadamasa/gh-manage/releases/download'

os=$(uname -s)
machine=$(uname -m)
readonly os machine
case "$os/$machine" in
  Linux/x86_64) platform=linux-amd64 ;;
  Linux/aarch64 | Linux/arm64) platform=linux-arm64 ;;
  *)
    printf 'fetch-bin: no claude-review binary for %s/%s\n' "$os" "$machine" >&2
    exit 1
    ;;
esac
readonly platform

# binary.txt の、名前が一致する行の値 (2 つ目の欄)
pin_value() {
  awk -v name="$1" '$1 == name { print $2; exit }' "$PIN_FILE"
}

version=$(pin_value version)
sha256=$(pin_value "$platform")
readonly version sha256
if [[ ! "$version" =~ ^v[0-9]{4}\.[0-9]{4}\.[0-9]+$ ]]; then
  printf 'fetch-bin: %s has no valid version: %s\n' "$PIN_FILE" "$version" >&2
  exit 1
fi
if [[ ! "$sha256" =~ ^[0-9a-f]{64}$ ]]; then
  printf 'fetch-bin: %s has no valid sha256 for %s: %s\n' "$PIN_FILE" "$platform" "$sha256" >&2
  exit 1
fi

readonly BIN_DIR="$WORK_DIR/bin"
readonly BIN="$BIN_DIR/claude-review"
readonly DOWNLOADED="$BIN_DIR/claude-review.download"
mkdir -p "$BIN_DIR"
rm -f "$BIN" "$DOWNLOADED"

readonly URL="$RELEASES_URL/$version/claude-review-$platform"
if ! curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
  --retry 3 --max-time 120 --output "$DOWNLOADED" "$URL"; then
  rm -f "$DOWNLOADED"
  printf 'fetch-bin: failed to download %s\n' "$URL" >&2
  exit 1
fi
if ! printf '%s  %s\n' "$sha256" "$DOWNLOADED" | sha256sum --check --status; then
  rm -f "$DOWNLOADED"
  printf 'fetch-bin: sha256 of %s does not match %s\n' "$URL" "$PIN_FILE" >&2
  exit 1
fi
chmod +x "$DOWNLOADED"
mv "$DOWNLOADED" "$BIN"
printf 'bin=%s\n' "$BIN" >> "$GITHUB_OUTPUT"
