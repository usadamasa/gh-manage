#!/usr/bin/env bash
# build.sh が作ったファイルを draft の Release へ載せ、公開する。
# usage: upload.sh <out-dir>
#   TAG       Release のタグ
#   CHECKSUMS checksum のファイル名 (既定は checksums.txt)。載せる物の一覧として読む
#   CREATE    true なら、タグの Release が無いときに draft で作る (TARGET の commit にタグを打つ)
#   TARGET    CREATE で作る Release のタグを打つ commit
#   PUBLISH   false なら draft のまま残す (既定は true)
#   GH_TOKEN、GITHUB_REPOSITORY  gh が読む
# 公開した Release は書き換えられない設定なので、載せ終えてから公開する。
# 途中で落ちると draft が残る。やり直せば、同じタグの draft に載せ直して公開する。
set -euo pipefail

die() {
  printf 'release-go-binaries: %s\n' "$1" >&2
  exit 1
}

if [ "$#" -ne 1 ] || [ -z "$1" ]; then
  printf 'usage: upload.sh <out-dir>\n' >&2
  exit 2
fi
readonly OUT_DIR=$1
readonly CHECKSUMS=${CHECKSUMS:-checksums.txt}
[ -n "${TAG:-}" ] || die "TAG が空"
[ -n "${GITHUB_REPOSITORY:-}" ] || die "GITHUB_REPOSITORY が空"
[ -f "$OUT_DIR/$CHECKSUMS" ] || die "checksum のファイルが無い: $OUT_DIR/$CHECKSUMS"

files=("$OUT_DIR/$CHECKSUMS")
while read -r _ name; do
  [ -n "$name" ] || continue
  [ -f "$OUT_DIR/$name" ] || die "checksum にあるファイルが無い: $OUT_DIR/$name"
  files+=("$OUT_DIR/$name")
done <"$OUT_DIR/$CHECKSUMS"
[ "${#files[@]}" -gt 1 ] || die "載せる物が無い: $OUT_DIR/$CHECKSUMS"

if [ "${CREATE:-false}" = true ] && ! gh release view "$TAG" --repo "$GITHUB_REPOSITORY" >/dev/null 2>&1; then
  [ -n "${TARGET:-}" ] || die "CREATE には TARGET が要る"
  gh release create "$TAG" --repo "$GITHUB_REPOSITORY" --draft --target "$TARGET" --title "$TAG" --generate-notes
fi

gh release upload "$TAG" --repo "$GITHUB_REPOSITORY" --clobber "${files[@]}"
if [ "${PUBLISH:-true}" != false ]; then
  gh release edit "$TAG" --repo "$GITHUB_REPOSITORY" --draft=false
fi
