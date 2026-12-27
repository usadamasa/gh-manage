{
  description = "nixpkgs の Go が脆弱性の修正版より古いあいだ、go.dev の配布バイナリに差し替える関数";

  # input を持たない。利用側の flake.lock に載るのはこの flake だけになり、差し替えの元の nixpkgs は利用側が渡す
  outputs = _: {
    lib.patchGo = import ./.;
  };
}
