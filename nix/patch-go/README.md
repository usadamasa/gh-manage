# patch-go

nixpkgs の Go が脆弱性の修正版に追いつくまでの間だけ、go.dev の配布バイナリに差し替える関数。
差し替える版と sha256 はここだけに書き、各リポジトリの `flake.nix` は input で読む。

## 使い方

```nix
{
  inputs.patch-go.url = "github:usadamasa/gh-manage?dir=nix/patch-go";

  # devShell に入れる Go
  # patch-go.lib.patchGo pkgs pkgs.go_1_27
}
```

第 2 引数の Go が `default.nix` の `version` 以上なら、その Go がそのまま返る。
`buildGoModule` の `go` にも渡せる。

## Go の修正版が出たとき

1. `default.nix` の `version`・`sha256`・脆弱性の番号を書き換える。sha256 は <https://go.dev/dl/?mode=json&include=all> にある
2. 各リポジトリは、`flake.lock` の `patch-go` を上げると新しい版になる

nixpkgs が追いついた後は差し替えが働かなくなるだけなので、消す作業は要らない。
