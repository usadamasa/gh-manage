# gh-manage

自分が保有する GitHub リポジトリの設定を、宣言的な YAML から構成管理する stateless な reconciler。
Terraform のような state ファイルは持たず、毎回 GitHub API から live の設定を読んで差分を出し、変わった分だけ適用する。

## 管理するもの

| 対象 | 内容 |
| --- | --- |
| 一般設定 | delete_branch_on_merge、wiki / projects / issues の有効・無効、merge 方式、visibility、description、topics |
| セキュリティ設定 | secret scanning、push protection、private vulnerability reporting、Dependabot alerts / security updates、CodeQL の default setup |
| Dependabot の runner | Dependabot のジョブを動かす runner (標準の GitHub-hosted runner か、ラベルで選ぶ runner) |
| ruleset | default branch の保護 (削除・force push の禁止、PR 必須、required status checks) |
| Actions policy | workflow を動かせるイベントと actor の制限 (workflow execution protections) |
| variables / secrets | Actions の variable と secret、Dependabot の secret を指定したリポジトリへ配布 |
| labels | issue / PR の label (color と description)。`labels` を書いたリポジトリだけを比べる |
| リポジトリ作成 | 宣言があって GitHub に無いリポジトリを作る |

削除と archive は行わない。

## 設定ファイル

```text
settings/
  schema.json        # エディタ補完用の JSON Schema
  base.yaml          # 全リポジトリ共通
  repos/<name>.yaml  # リポジトリごとの差分。ファイルがある = 管理対象
```

overlay は base に deep merge する。

- map は再帰的に merge する
- `null` を書くと base のキーを削除する (`secrets: {FOO: null}` で base の secret FOO を外す)
- list は丸ごと置き換える。ruleset の `rules` に 1 つ足すときも、overlay で list 全体を書き直す
- list の要素の中の `null` は削除でなく値として残す (`code_coverage` の `minimum_coverage: null` など)。
  API は null を受けないので、apply は rule の parameters の null のキーを送らない
- `labels` はラベル名をキーに merge する。base のラベルは全リポジトリに入り、overlay は足す・color と description を上書きする・`null` で外す
- `prune` も同じ規則で解決する。既定は false で、base → overlay の順に上書きする
- `managed_topic` の topic は plan が desired の topics に足す (`topics` を宣言していないリポジトリは live の topics に足す)。
  `render` と snapshot の overlay には出ない

定義に無いキーは読み込みでエラーにする (typo を apply の前に止める)。
`repository.name` は rename を防ぐため受け付けない。
合成結果は `gh-manage render [name]` で確認できる。

`settings/schema.json` は各ファイル先頭の `# yaml-language-server: $schema=...` から参照する (snapshot も書き出す)。
1 ファイル単位の写しで、正は Go 側の検証にある。両者のずれは `internal/config/schema_json_test.go` が検出する。

```yaml
# settings/base.yaml
prune:                      # 宣言していないリソースを消すか。既定 false (残す)
  rulesets: false
  actions_policies: false
  variables: false
  secrets: false
  dependabot_secrets: false
  labels: false
managed_topic: gh-managed   # 管理下のリポジトリに必ず付ける topic。GitHub 側で管理対象を見分けるための印
repository:                 # PATCH /repos/{owner}/{repo} のフィールドをそのまま書く
  visibility: public
  has_wiki: false
  has_projects: false
  delete_branch_on_merge: true
security:                   # true で有効、false で無効。private で使えるのは dependabot_* だけで、ほかを書くとエラーになる
  secret_scanning: true
  secret_scanning_push_protection: true
  private_vulnerability_reporting: true
  dependabot_alerts: true
  dependabot_security_updates: true
  codeql_default_setup: true  # 言語は GitHub の自動検出に任せる
dependabot_runner: standard # Dependabot のジョブを動かす runner。standard か runner のラベル 1 つ (ラベルは private だけ)
rulesets:                   # キーが ruleset の名前。名前で upsert する
  main:
    target: branch
    enforcement: active
    conditions:
      ref_name:
        include: ["~DEFAULT_BRANCH"]
        exclude: []
    rules:                  # REST API の rules[] をそのまま書く
      - type: deletion
      - type: non_fast_forward
actions_policies:           # キーが policy の名前。名前で upsert する
  allow-pull-request-target:
    enforcement: active
    conditions:             # 省くと全 workflow が対象
      workflow_path:
        include: [.github/workflows/review.yml]
        exclude: []
    rules:                  # REST API の rules[] をそのまま書く。allowed_events は allowlist
      - type: restrict_action_events
        parameters:
          allowed_events: [pull_request_target]
topics: [go, cli]           # PUT /repos/{owner}/{repo}/topics で丸ごと置き換える
variables:                  # Actions の variable。値は平文か from_env (plan / apply のときに環境変数から読む) で書く
  GO_VERSION: "1.24"
  TAGPR_CLIENT_ID:
    from_env: TAGPR_CLIENT_ID
secrets:                    # 値は環境変数から読む。受け付けるのは from_env だけで、平文の値は読み込みで弾く
  TAGPR_PRIVATE_KEY:
    from_env: TAGPR_PRIVATE_KEY
dependabot_secrets:         # Dependabot の secret。書き方は secrets と同じ
  NPM_TOKEN:
    from_env: NPM_TOKEN
labels:                     # キーが label の名前。名前で upsert する
  bug:
    color: "d73a4a"         # # を付けない 6 桁の 16 進。数字だけの色が整数に読まれないよう引用符で囲む
    description: "Something isn't working"
  "priority: high":         # : を含む名前は引用符で囲む
    color: "b60205"
```

```yaml
# settings/repos/agents-config.yaml
repository:
  visibility: private
security: null              # base の宣言をまとめて外す
data:                       # 管理しないが存在を前提にするもの (Terraform の data source)
  secrets: [DEPLOY_TOKEN]   # 作らず消さず、live に無ければ plan がエラー。種類は prune と同じ 6 つ
```

## インストール

```bash
go install github.com/usadamasa/gh-manage/cmd/gh-manage@latest
```

## コマンド

| コマンド | 役割 |
| --- | --- |
| `gh-manage render [name]` | base と overlay を合成した desired state を表示する。name を省くと全リポジトリを名前の順に出す |
| `gh-manage plan [--format text\|json]` | live を読んで差分を出す。exit 0 = 差分なし、2 = 差分あり、1 = エラー |
| `gh-manage apply [--yes] [--allow-publish]` | plan を表示し、確認のうえ適用する。`--yes` で確認を省く (CI 用) |
| `gh-manage snapshot [--repo name] [--minimize]` | live を `settings/repos/<name>.yaml` に書き出す (管理下に入れるとき)。既存のファイルは上書きする |

各コマンドの細かい挙動と plan の差分の読み方は skill
[running-gh-manage](.claude/skills/running-gh-manage/SKILL.md) にある。

## 認証

fine-grained PAT 1 本で動く。作り方は [docs/setup-token.md](docs/setup-token.md)。

- ローカル: `GH_TOKEN` 環境変数か `gh auth token`
- GitHub Actions: secret `GH_MANAGE_TOKEN`

## 運用 (GitOps)

| トリガー | 動作 |
| --- | --- |
| `settings/**` を変える PR | `plan` を実行し、差分を PR に出す |
| main への push | `apply` を実行する |
| 毎週 | `plan` を実行し、手で変えた drift があれば失敗する |

workflow は `.github/workflows/settings.yaml`。
secret の置き場所と job の詳細は [docs/setup-token.md](docs/setup-token.md#github-actions-で使う)。

## 共有の composite action

管理下のリポジトリが共通で使う composite action は `actions/` に置く。
一覧と呼び方は [actions/README.md](actions/README.md)。

## PR のラベル同期

`.github/workflows/sync-pr-labels.yaml` は、PR が閉じる issue の種類 (`bug` など) と `area: *` のラベルを
PR へ写す reusable workflow。fork と dependabot の PR は飛ばす。スクリプト (`scripts/sync-pr-labels.sh`) は
呼ばれた workflow と同じ commit の gh-manage から取るので、呼び出し側に写さない。

呼び出し側は次の形で置く。呼ばれた workflow は呼び出し側の権限を狭められるだけで広げられないため、
`permissions` は呼び出し側の job に書く。

```yaml
# .github/workflows/pr-labels.yaml
name: pr-labels

"on":
  pull_request:
    types: [opened, edited, reopened, synchronize]

permissions: {}

jobs:
  sync:
    permissions:
      contents: read
      issues: read
      pull-requests: write
    uses: usadamasa/gh-manage/.github/workflows/sync-pr-labels.yaml@vYYYY.MMDD.N
    # with:
    #   copy-pattern: '^(bug|enhancement|area: .+)$'  # 既定は種類と area: *
```

`vYYYY.MMDD.N` の決め方と Dependabot での上げ方は [actions/README.md](actions/README.md#呼び方) と同じ。

gh-actions-lock は別リポジトリの reusable workflow を固定しない
([github/gh-actions-lock#179](https://github.com/github/gh-actions-lock/issues/179))。
呼び出し側の lockfile には `[]` と載るだけなので、実行内容は `uses:` のタグだけで決まる。

## 開発

### 前提

- flakes を有効にした [Nix](https://nixos.org/)
- [direnv](https://direnv.net/) + [nix-direnv](https://github.com/nix-community/nix-direnv) (任意)

Go と lint・CI のツールは `flake.nix` の devShell で揃える。版は `flake.lock` が固定する nixpkgs で決まり、
CI も同じ flake を使う。nixpkgs に無い analyze-* と vulncheck は go-arch-metrics の flake を input にして取る。

### セットアップ

```bash
direnv allow
```

ツールの版を上げるときは `task nix:update` で `flake.lock` を更新する。
nixpkgs の Go が脆弱性の修正版より古いあいだは、[nix/patch-go](nix/patch-go/README.md) が go.dev の配布バイナリに差し替える。
Dependabot も `flake.lock`・`go.mod`・workflow の action を週次で上げる (`.github/dependabot.yml`)。

### コマンド

```bash
task build    # bin/gh-manage をビルド
task test     # テスト
task lint     # yamllint, golangci-lint, go-arch-lint, analyze-*, govulncheck, gosec
task vulncheck         # govulncheck (symbol モード)。task lint が呼ぶ
task vulncheck:module  # govulncheck (module モード)。合否には使わない
task metrics  # analyze-modularity でパッケージメトリクス (Ca/Ce/A/I/D) を表示
task format   # go mod tidy, goimports, go fmt
task ci       # format + lint + test + build
```

コードが変わらなくても新しく公開された脆弱性を拾うため、`.github/workflows/vulncheck.yaml` が
`task vulncheck` を週次で回す。module モードは修正版の無い advisory (golang.org/x/crypto の GO-2026-5932) で
常に落ちるので、同じ workflow で結果を job summary に出すだけにしている。

### リリース

main へ push すると [tagpr](https://github.com/Songmu/tagpr) がリリース PR を作る (`.github/workflows/tagpr.yaml`)。
リリース PR は `ci-status-check` が通ると自動でマージされ、タグと GitHub Release が付く。人の操作は要らない。

Release には、共有の action claude-review が使うバイナリ (`claude-review-linux-amd64`、`claude-review-linux-arm64`) と
`claude-review-checksums.txt` (sha256) を載せる。公開した Release は書き換えられない設定なので、tagpr は Release を draft で作り、
同じ workflow の `release-assets` job が `scripts/build-claude-review.sh` で作った物を載せてから公開する。
この job が落ちると Release は draft のまま残る (タグは付いている)。job をやり直せば、同じタグの draft に載せ直して公開する。

タグは calver の `vYYYY.MMDD.N`。月日は 4 桁にゼロ埋めし (1 月 5 日は `v2027.0105.0`)、`N` は同じ日の何本目かを 0 から数える。
日付はリリース PR がマージされた時点の UTC になる。

## なぜ自作か

stateless で個人アカウントに対応し、一般設定・ruleset・secret を扱えて、
base + overlay で書ける OSS が無かった (2026-09 時点)。

| 候補 | 見送った理由 |
| --- | --- |
| Terraform / OpenTofu / Pulumi | state ファイルを持つ。secret が state に平文で残る |
| github/safe-settings, eclipse-csi/otterdog | organization 専用 |
| repository-settings/app (Probot Settings) | ruleset と secret を扱えない |
| noirbizarre/gh-settings | secret を扱えない |
| Vivswan/github-settings-as-code | 機能は揃うが OSI 準拠でないライセンス、開始 2 か月・メンテナー 1 人 (動作は試していない) |

## License

MIT License - see [LICENSE](LICENSE) for details.
