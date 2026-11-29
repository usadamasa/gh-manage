# actions

他のリポジトリから呼ばれる composite action。

| action | 内容 |
| --- | --- |
| [claude-review](claude-review/README.md) | PR の差分を Claude にレビューさせ、リスク (low / high) を決める |
| [claude-review-post](claude-review-post/README.md) | claude-review の結果を PR のコメント・commit status・ラベルに書く |
| [setup-nix](setup-nix/README.md) | Nix を入れ、devShell を後続の step へ渡す |
| [tagpr](tagpr/README.md) | GitHub App のトークンを作り、tagpr を動かす |
| [update-flake-lock](update-flake-lock/README.md) | `nix flake update` で flake.lock を上げ、差分があれば PR を作る・更新する |
| [verify-actions-lock](verify-actions-lock/README.md) | gh-actions-lock を入れ、ワークフローが `actions.lock` と一致するかを検証する |

```yaml
- uses: usadamasa/gh-manage/actions/<name>@main
```
