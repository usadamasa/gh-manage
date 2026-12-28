# update-flake-lock

Nix を入れて `nix flake update` で `flake.lock` を上げ、差分があれば PR を作る。
同じブランチの PR が open なら、そのブランチを今の結果で置き換えて PR を更新する。
差分が無くなったブランチ (マージ済みを含む) は消す。
Node.js 20 を対象にした action は使わない。

Nix はこの action が入れるので、呼ぶ側で入れない。devShell と nix store の cache は使わない。

## 使い方

`actions/checkout` の後に置く。PR を作ったブランチで CI を走らせるなら、`token` に PAT を渡す
(`github.token` で作った PR と push では CI が走らない)。
`vYYYY.MMDD.N` は [actions の「呼び方」](../README.md#呼び方) に従って置き換える。

```yaml
"on":
  workflow_dispatch:
  schedule:
    - cron: "0 0 * * 1"

permissions:
  contents: read

jobs:
  lockfile:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7.0.1
      - uses: usadamasa/gh-manage/actions/update-flake-lock@vYYYY.MMDD.N
        with:
          token: ${{ secrets.GH_AUTOMATION_TOKEN }}
          pr-assignees: usadamasa
```

| input | 既定 | 意味 |
| --- | --- | --- |
| `token` | `github.token` | push と PR の作成に使うトークン |
| `commit-msg` | `chore(nix): flake.lock を更新する` | commit の題。本文は nix が書く更新した input の一覧 |
| `pr-title` | `chore(nix): flake.lock を更新する` | PR の題 |
| `pr-body` | この action へのリンクと commit の本文 | PR の本文 |
| `pr-assignees` | 空 | PR の assignee (カンマか改行で区切る) |
| `pr-labels` | 空 | PR に付けるラベル (カンマか改行で区切る)。リリースノートを `dependencies` で分けるリポジトリで渡す |
| `branch` | `update_flake_lock_action` | PR のブランチ |

`pr-body` の `{{ env.GIT_COMMIT_MESSAGE }}` は commit の本文に置き換わる。置き換えるのはこの綴りだけで、
テンプレートエンジンは通さない。

出力は `pull-request-number`、`pull-request-url`、`pull-request-operation` (`created` / `updated` / `closed` / `none`)。
