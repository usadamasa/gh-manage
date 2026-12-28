# actions

他のリポジトリから呼ばれる composite action。

| action | 内容 |
| --- | --- |
| [auto-merge-low](auto-merge-low/README.md) | claude-review が low と判定し、CI が通った PR をマージする |
| [claude-review](claude-review/README.md) | PR の差分を Claude にレビューさせ、リスク (low / high) を決める |
| [claude-review-post](claude-review-post/README.md) | claude-review の結果を PR のコメント・commit status・ラベルに書く |
| [release-go-binaries](release-go-binaries/README.md) | Go のバイナリを作り、checksum と一緒に draft の Release へ載せて公開する |
| [setup-nix](setup-nix/README.md) | Nix を入れ、devShell を後続の step へ渡す |
| [tagpr](tagpr/README.md) | GitHub App のトークンを作り、tagpr を動かす |
| [update-flake-lock](update-flake-lock/README.md) | `nix flake update` で flake.lock を上げ、差分があれば PR を作る・更新する |
| [verify-actions-lock](verify-actions-lock/README.md) | gh-actions-lock を入れ、ワークフローが `actions.lock` と一致するかを検証する |

## 呼び方

リリースのタグで呼ぶ。`vYYYY.MMDD.N` は [最新のリリース](https://github.com/usadamasa/gh-manage/releases/latest) のタグに
置き換える (各 action の README の例も同じ)。

```yaml
- uses: usadamasa/gh-manage/actions/<name>@vYYYY.MMDD.N
```

呼び出し側で `gh actions-lock` を実行し、タグの commit を `actions.lock` に記録する。

## バージョンを上げる

呼び出し側の Dependabot に上げさせる。`@main` のようなブランチの参照は、Dependabot の更新の対象にならない。

```yaml
# .github/dependabot.yml
version: 2
updates:
  - package-ecosystem: github-actions
    directory: /
    schedule:
      interval: weekly
    groups:
      gh-manage:
        patterns:
          - usadamasa/gh-manage*
```

- `actions/` の action は、いくつ呼んでいても 1 つの依存として同じ PR で上がる。reusable workflow
  (`sync-pr-labels.yaml`) は別の依存になるので、`groups` で同じ PR にまとめる
- Dependabot の PR で `actions.lock` の検証が落ちたら、その PR のブランチで `gh actions-lock` を実行する
