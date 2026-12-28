#!/usr/bin/env bats
# 共有の action release-go-binaries の script を検証する。
#
# build.sh が作る名前と checksum は、呼び出し側が手元の plugin から Release の物を取るときの約束になる。
# upload.sh は公開の後に物を載せられないので、載せる順と、載せる物の欠けを見る。

bats_require_minimum_version 1.5.0

setup() {
  ACTION_DIR="$(cd "$BATS_TEST_DIRNAME/.." && pwd)/actions/release-go-binaries"
  export TEST_TMPDIR="$BATS_TEST_TMPDIR"
  MODULE="$TEST_TMPDIR/module"
  mkdir -p "$MODULE/cmd/hello" "$TEST_TMPDIR/bin"
  # PATH の Go と同じ版を go.mod に書き、toolchain を取りに行かせない
  local version
  version=$(go env GOVERSION)
  printf 'module example.com/hello\n\ngo %s\n' "${version#go}" >"$MODULE/go.mod"
  printf 'package main\n\nfunc main() { println("hello") }\n' >"$MODULE/cmd/hello/main.go"
  cd "$MODULE"
  unset PACKAGES PLATFORMS LDFLAGS EXTRA_FILES CHECKSUMS TAG CREATE TARGET PUBLISH
}

# fake_gh は gh の代役を PATH に置く。呼び出しを gh.calls へ記録し、`release view` は GH_STUB_VIEW_EXIT で終わる。
fake_gh() {
  cat >"$TEST_TMPDIR/bin/gh" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >>"$TEST_TMPDIR/gh.calls"
if [ "$1 $2" = "release view" ]; then
  exit "${GH_STUB_VIEW_EXIT:-0}"
fi
EOF
  chmod +x "$TEST_TMPDIR/bin/gh"
  export PATH="$TEST_TMPDIR/bin:$PATH"
  export GITHUB_REPOSITORY=usadamasa/example
}

@test "build: 名前と platform ごとのバイナリと、追加のファイルを checksum に並べる" {
  printf 'stamp\n' >"$TEST_TMPDIR/hello.inputs"
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-amd64 darwin-arm64' EXTRA_FILES="$TEST_TMPDIR/hello.inputs" \
    run --separate-stderr "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 0 ]
  [ "$(awk '{print $2}' "$TEST_TMPDIR/out/checksums.txt" | tr '\n' ' ')" = "hello-linux-amd64 hello-darwin-arm64 hello.inputs " ]
  (cd "$TEST_TMPDIR/out" && sha256sum --check --quiet checksums.txt)
}

@test "build: 置き場が違っても同じ byte 列になる" {
  cp -R "$MODULE" "$TEST_TMPDIR/elsewhere"
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-arm64' "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out1"
  cd "$TEST_TMPDIR/elsewhere"
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-arm64' "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out2"
  cmp "$TEST_TMPDIR/out1/checksums.txt" "$TEST_TMPDIR/out2/checksums.txt"
}

@test "build: go.mod の Go の版が patch まで無ければ止まる" {
  printf 'module example.com/hello\n\ngo 1.27\n' >go.mod
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-amd64' run --separate-stderr "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 1 ]
  [[ "$stderr" == *"patch まで書く"* ]]
}

@test "build: 名前にパスの区切りがあれば止まる" {
  PACKAGES='../hello=./cmd/hello' PLATFORMS='linux-amd64' run --separate-stderr "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 1 ]
  [[ "$stderr" == *"名前に使えない文字"* ]]
  [ ! -e "$TEST_TMPDIR/out" ]
}

@test "upload: 物を載せてから公開する" {
  fake_gh
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-amd64' "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  TAG=1.2.3 run --separate-stderr "$ACTION_DIR/upload.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 0 ]
  [ "$(cat "$TEST_TMPDIR/gh.calls")" = "release upload 1.2.3 --repo usadamasa/example --clobber $TEST_TMPDIR/out/checksums.txt $TEST_TMPDIR/out/hello-linux-amd64
release edit 1.2.3 --repo usadamasa/example --draft=false" ]
}

@test "upload: checksum にある物が欠けていれば、何も載せずに止まる" {
  fake_gh
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-amd64' "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  rm "$TEST_TMPDIR/out/hello-linux-amd64"
  TAG=1.2.3 run --separate-stderr "$ACTION_DIR/upload.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 1 ]
  [ ! -e "$TEST_TMPDIR/gh.calls" ]
}

@test "upload: CREATE=true で Release が無ければ draft で作り、あれば作らない" {
  fake_gh
  PACKAGES='hello=./cmd/hello' PLATFORMS='linux-amd64' "$ACTION_DIR/build.sh" "$TEST_TMPDIR/out"
  GH_STUB_VIEW_EXIT=1 TAG=hello-1.2.3 CREATE=true TARGET=abc123 PUBLISH=false \
    run --separate-stderr "$ACTION_DIR/upload.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 0 ]
  grep -qx 'release create hello-1.2.3 --repo usadamasa/example --draft --target abc123 --title hello-1.2.3 --generate-notes' "$TEST_TMPDIR/gh.calls"
  # PUBLISH=false では draft のまま残す
  run ! grep -q '^release edit' "$TEST_TMPDIR/gh.calls"

  rm "$TEST_TMPDIR/gh.calls"
  GH_STUB_VIEW_EXIT=0 TAG=hello-1.2.3 CREATE=true TARGET=abc123 run --separate-stderr "$ACTION_DIR/upload.sh" "$TEST_TMPDIR/out"
  [ "$status" -eq 0 ]
  run ! grep -q '^release create' "$TEST_TMPDIR/gh.calls"
}
