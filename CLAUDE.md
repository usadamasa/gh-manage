# CLAUDE.md

gh-manage は、自分 (usadamasa) が保有する GitHub リポジトリの設定を宣言的に管理する stateless な reconciler。
設計の背景と決定事項は README.md、各コマンドの挙動と plan の読み方は skill `running-gh-manage`、
作業中の計画は PLAN.md (gitignore 対象) にある。

## 構成

```
.
├── cmd/gh-manage/      # エントリポイント (main)
├── cmd/claude-review/  # 共有の action claude-review の script が呼ぶコマンド (標準ライブラリだけ)
├── internal/
│   ├── claudereview/   # claude-review の判定 (高リスクパスの照合、判定の JSON の組み立て、PR に書くコメントの本文)。標準ライブラリだけを使う
│   ├── cli/            # cobra のコマンド定義
│   ├── config/         # settings/ の定義どおりの読み込み (decodeStrict と validate)、base + overlay の合成、snapshot の差分
│   ├── github/         # GitHub REST API クライアント (go-github)。token の探索は go-gh
│   ├── reconcile/      # desired と live の差分 (plan)
│   └── version/        # バージョン解決
├── nix/patch-go/      # nixpkgs の Go が修正版より古いあいだの差し替え。他のリポジトリも flake の input で読む
├── settings/           # 管理対象の宣言 (base.yaml + repos/<name>.yaml)。repos/<name>.yaml は snapshot で作る
├── docs/               # セットアップ手順
└── Taskfile.yaml
```

## コマンド

```bash
task build    # bin/gh-manage をビルド
task test     # テスト (race + cover)
task lint     # yamllint, golangci-lint, go-arch-lint, analyze-*, govulncheck, gosec
task vulncheck         # govulncheck (symbol)。.github/workflows/vulncheck.yaml が週次でも回す
task vulncheck:module  # govulncheck (module)。週次で表示だけ (README の「開発」の「コマンド」)
task metrics  # analyze-modularity でパッケージメトリクス (Ca/Ce/A/I/D) を表示
task format   # go mod tidy, goimports, go fmt
task ci       # format + lint + test + build
```

ツールは `flake.nix` の devShell で固定する。`.envrc` (nix-direnv の `use flake`) が PATH を通す。
依存の更新は `.github/dependabot.yml` (gomod・github-actions・nix を週次)。

## コード規約

- 標準出力へ書くのは `cmd/` と `internal/cli/` だけ。他のパッケージは値を返し、`fmt.Print*` は forbidigo が止める
  (テストは対象外)
- GitHub API の呼び出しは `internal/github` に閉じる。他のパッケージからの go-github と go-gh の import は depguard が止める
- パッケージの依存方向は `.go-arch-lint.yml` で宣言する。新しいパッケージを足したら component も足す
- しきい値 (認知的複雑度 20、関数 100 行、nestif の複雑度 5、保守性指数 20) は `.golangci.yml`
- テストは table-driven を基本にする。`httptest.NewServer` は sandbox で bind できないので使わない。
  HTTP は `http.RoundTripper` を注入してモックする

## 進め方

- 1 issue = 1 PR
- PR の本文に、閉じる issue を `Closes #N` で 1 行ずつ書く。pr-labels workflow が issue の種類のラベルを PR へ写し、
  `.github/release.yml` がリリースノートの分類に使う
- issue を閉じない PR は、`gh pr create --label` で種類のラベルを付けて作る。選び方は `github-ops:labeling-github-issues` skill
- TDD: テストを書いて失敗を確認してから実装する
- 完了報告の前に `task ci` を通す
