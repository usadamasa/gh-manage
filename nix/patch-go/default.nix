# patchGo pkgs base: base (pkgs.go_1_27 など) が下の version より古ければ go.dev の配布バイナリを、
# そうでなければ base をそのまま返す。使い方と上げ方は README.md にある。
#
# 1.27.4 以前には net/http と encoding/json の脆弱性
# (GO-2026-7038、GO-2026-7049、GO-2026-7051、GO-2026-7052) が残る。
# ソースからビルドすると binary cache に無く、flake を変えた PR の CI で devShell の準備に数分かかるので、
# 配布バイナリを使う。
pkgs: base:
let
  version = "1.27.5";
  # https://go.dev/dl/?mode=json&include=all の sha256
  sha256 = {
    darwin-arm64 = "fc3e42ad253316ca380b8c79650e5949a2070035240bcba14020400eef19d2b0";
    linux-amd64 = "174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91";
    linux-arm64 = "6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb";
  };
  platform = with pkgs.stdenvNoCC.hostPlatform.go; "${GOOS}-${GOARCH}";
in
if pkgs.lib.versionOlder base.version version then
  pkgs.stdenvNoCC.mkDerivation {
    pname = "go-bin";
    inherit version;
    src = pkgs.fetchurl {
      url = "https://go.dev/dl/go${version}.${platform}.tar.gz";
      sha256 = sha256.${platform};
    };
    # strip は darwin の署名を壊す。配布物をそのまま置く
    dontFixup = true;
    installPhase = ''
      mkdir -p $out/share $out/bin
      cp -r . $out/share/go
      ln -s $out/share/go/bin/go $out/share/go/bin/gofmt $out/bin/
    '';
    # buildGoModule が go の属性として読む
    passthru = { inherit (base) GOOS GOARCH CGO_ENABLED; };
    meta = { inherit (base.meta) platforms; };
  }
else
  base
