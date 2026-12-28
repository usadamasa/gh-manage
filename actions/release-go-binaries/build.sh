#!/usr/bin/env bash
# Release に載せる Go のバイナリと checksum を作る。
# 同じ commit と同じ Go からは同じ byte 列になるように組む (release の job をやり直しても同じ物が載る)。
# usage: build.sh <out-dir>
#   PACKAGES    1 行に 1 つ、`<名前>=<package のパス>` (例: `writing-gate=./cmd/writing-gate`)。空行と # の行は読み飛ばす
#   PLATFORMS   空白か改行で区切った `<GOOS>-<GOARCH>` (例: `linux-amd64 darwin-arm64`)
#   LDFLAGS     `-s -w -buildid=` の後ろへ足す ldflags (任意)
#   EXTRA_FILES 1 行に 1 つ、一緒に載せるファイルのパス (任意)。<out-dir> へ同じ名前で写す
#   CHECKSUMS   checksum のファイル名 (既定は checksums.txt)
# <out-dir> に <名前>-<GOOS>-<GOARCH>、EXTRA_FILES の写し、checksum のファイルを作る。
# go は呼び出したディレクトリの module で動かす。
set -euo pipefail

die() {
  printf 'release-go-binaries: %s\n' "$1" >&2
  exit 1
}

if [ "$#" -ne 1 ] || [ -z "$1" ]; then
  printf 'usage: build.sh <out-dir>\n' >&2
  exit 2
fi
readonly OUT_DIR=$1
readonly CHECKSUMS=${CHECKSUMS:-checksums.txt}
readonly NAME_RE='^[A-Za-z0-9][A-Za-z0-9._-]*$'
readonly PLATFORM_RE='^[a-z0-9]+-[a-z0-9]+$'

[[ "$CHECKSUMS" =~ $NAME_RE ]] || die "CHECKSUMS はファイル名で渡す: $CHECKSUMS"

names=()
packages=()
while IFS= read -r line; do
  line="${line#"${line%%[![:space:]]*}"}"
  line="${line%"${line##*[![:space:]]}"}"
  case "$line" in
    "" | "#"*) continue ;;
  esac
  [[ "$line" == *=* ]] || die "PACKAGES の行は <名前>=<package> で書く: $line"
  name=${line%%=*}
  package=${line#*=}
  [[ "$name" =~ $NAME_RE ]] || die "名前に使えない文字がある: $name"
  [ -n "$package" ] || die "package が空: $line"
  names+=("$name")
  packages+=("$package")
done <<<"${PACKAGES:-}"
[ "${#names[@]}" -gt 0 ] || die "PACKAGES が空"

read -r -d '' -a platforms <<<"${PLATFORMS:-}" || true
[ "${#platforms[@]}" -gt 0 ] || die "PLATFORMS が空"
for platform in "${platforms[@]}"; do
  [[ "$platform" =~ $PLATFORM_RE ]] || die "PLATFORMS は <GOOS>-<GOARCH> で書く: $platform"
done

# Go の版を go.mod のもの (toolchain 行、無ければ go 行) に固定する。PATH の Go が新しくても古くても同じ版で作るので、
# 呼び出し側のリポジトリに置いた sha256 と突き合わせられる。版が違えば go が取ってくる。
if ! toolchain=$(go mod edit -json | jq -er '.Toolchain // ("go" + .Go)'); then
  die "go.mod から Go の版を読めない: $PWD"
fi
[[ "$toolchain" =~ ^go[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "go.mod の Go の版は patch まで書く: $toolchain"
export GOTOOLCHAIN=$toolchain

mkdir -p "$OUT_DIR"
assets=()

# add_asset NAME は載せる名前の重複を止める (後の物が先の物を黙って上書きしないように)。
add_asset() {
  local asset
  for asset in ${assets[@]+"${assets[@]}"}; do
    [ "$asset" != "$1" ] || die "載せる名前が重なる: $1"
  done
  [ "$1" != "$CHECKSUMS" ] || die "載せる名前が checksum のファイルと重なる: $1"
  assets+=("$1")
}

for i in "${!names[@]}"; do
  for platform in "${platforms[@]}"; do
    asset="${names[i]}-$platform"
    add_asset "$asset"
    # -trimpath と空の buildid で、作った場所を成果物に残さない。VCS の情報も入れない
    CGO_ENABLED=0 GOOS=${platform%%-*} GOARCH=${platform#*-} \
      go build -trimpath -buildvcs=false -ldflags="-s -w -buildid= ${LDFLAGS:-}" \
      -o "$OUT_DIR/$asset" "${packages[i]}"
  done
done

while IFS= read -r file; do
  [ -n "$file" ] || continue
  [ -f "$file" ] || die "EXTRA_FILES のファイルが無い: $file"
  asset=$(basename "$file")
  [[ "$asset" =~ $NAME_RE ]] || die "名前に使えない文字がある: $asset"
  add_asset "$asset"
  cp "$file" "$OUT_DIR/$asset"
done <<<"${EXTRA_FILES:-}"

(cd "$OUT_DIR" && sha256sum "${assets[@]}") | tee "$OUT_DIR/$CHECKSUMS"
