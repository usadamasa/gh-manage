# verify-actions-lock

[gh-actions-lock](https://github.com/github/gh-actions-lock) を入れ、`gh actions-lock --verify` で
ワークフローの `uses:` が `.github/workflows/actions.lock` と一致するかを検証する。
拡張のバージョンはこの action が固定する。
バージョンを上げると、schema のバージョンが同じでも verify の判定が変わることがある。
この action を上げる PR で呼ぶ側の検証が落ちたら、そのブランチで `gh actions-lock` を実行して記録し直す。
`incomplete-lockfile` が残るときだけ `--relock` を付ける。

## 使い方

`actions/checkout` の後に置く。入力は無い。`vYYYY.MMDD.N` は [actions の「呼び方」](../README.md#呼び方) に従って置き換える。

```yaml
jobs:
  actions-lock:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7.0.1
      - uses: usadamasa/gh-manage/actions/verify-actions-lock@vYYYY.MMDD.N
```

## private な action に依存するリポジトリ

`GH_TOKEN` は `github.token` 固定なので、private な action に依存するリポジトリではこの action を使えない
(`github.token` は呼んだリポジトリの外にある private なリポジトリを読めない)。
そのリポジトリでは検証を workflow に直接書き、private な action を読める token (GitHub App token など) を
別のステップで作って `gh actions-lock --verify` の `GH_TOKEN` に渡す。
