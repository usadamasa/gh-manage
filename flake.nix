{
  description = "gh-manage の開発環境 (Go と lint・CI のツール)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    # tag は付け替えられるので、固定は flake.lock の commit に任せる
    go-arch-metrics.url = "github:usadamasa/go-arch-metrics";
    # package は nixpkgs の go_latest でビルドされる。vulncheck は自分をビルドした Go より新しい系列の
    # go 行のモジュールを測れないので、この flake の nixpkgs に揃えて go_1_27 に追いつかせる。
    # go_latest が 1.27.4 より古いあいだは、go-arch-metrics 側が下の patchGo と同じ配布バイナリでビルドする
    go-arch-metrics.inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs =
    { nixpkgs, go-arch-metrics, ... }:
    let
      systems = [
        "aarch64-darwin"
        "aarch64-linux"
        "x86_64-linux"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f system nixpkgs.legacyPackages.${system});
      # channel の Go が修正版に追いつくまでの差し替え。他のリポジトリも同じ定義を使う
      patchGo = import ./nix/patch-go;
    in
    {
      devShells = forAllSystems (
        system: pkgs: {
          default = pkgs.mkShellNoCC {
            packages = with pkgs; [
              # go.mod の go 行と同じ系列。ずれたら GOTOOLCHAIN=local で即座に失敗させる
              (patchGo pkgs pkgs.go_1_27)
              go-task
              gotools
              git
              golangci-lint
              go-arch-lint
              gosec
              govulncheck
              yamllint
              check-jsonschema
              # tests/ のスクリプトのテスト
              bats
              jq
              # analyze-modularity、analyze-arch-lint、vulncheck。実行時の go・git・go-arch-lint は上の PATH から使う
              go-arch-metrics.packages.${system}.default
            ];
            env.GOTOOLCHAIN = "local";
          };
        }
      );
    };
}
