#!/usr/bin/env bash
# release に載せる claude-review のバイナリと checksum を作る。
# 同じ commit と同じ Go からは同じ byte 列になるように組む (release の job をやり直しても同じ物が載る)。
# usage: build-claude-review.sh <out-dir>
#   <out-dir>/claude-review-linux-amd64, claude-review-linux-arm64, claude-review-checksums.txt を作る
set -euo pipefail

if [ "$#" -ne 1 ]; then
  printf 'usage: build-claude-review.sh <out-dir>\n' >&2
  exit 2
fi
readonly OUT_DIR=$1
REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
readonly REPO_ROOT

mkdir -p "$OUT_DIR"
names=()
for arch in amd64 arm64; do
  name="claude-review-linux-$arch"
  # -trimpath と空の buildid で、作った場所を成果物に残さない。VCS の情報も入れない
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go -C "$REPO_ROOT" build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' \
    -o "$OUT_DIR/$name" ./cmd/claude-review
  names+=("$name")
done
(cd "$OUT_DIR" && sha256sum "${names[@]}") | tee "$OUT_DIR/claude-review-checksums.txt"
