# Changelog

## [v2027.0102.2](https://github.com/usadamasa/gh-manage/compare/v2027.0102.1...v2027.0102.2) - 2027-01-02

### Other
- chore(settings): Dependabot が作るラベルを宣言して apply で消えないようにする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/281

## [v2027.0102.1](https://github.com/usadamasa/gh-manage/compare/v2027.0102.0...v2027.0102.1) - 2027-01-02

### Other
- chore(settings): 残り 7 リポジトリの AUTO_MERGE_LOW を on にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/279

## [v2027.0102.0](https://github.com/usadamasa/gh-manage/compare/v2026.1231.0...v2027.0102.0) - 2027-01-02

### Features
- feat(claude-review): CI が突き合わせる checksum の値の更新を配布の変更に数えない by @usadamasa in https://github.com/usadamasa/gh-manage/pull/277

## [v2026.1231.0](https://github.com/usadamasa/gh-manage/compare/v2026.1229.6...v2026.1231.0) - 2026-12-31

### Bug Fixes
- setup-nix: flake の入力の取得を 3 回まで打ち直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/275

## [v2026.1229.6](https://github.com/usadamasa/gh-manage/compare/v2026.1229.5...v2026.1229.6) - 2026-12-29

### Features
- auto-merge-low が gh-manage の固定先だけの PR をマージの対象にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/273

## [v2026.1229.5](https://github.com/usadamasa/gh-manage/compare/v2026.1229.4...v2026.1229.5) - 2026-12-29

### Features
- feat: orm-discovery-mcp-go の自動マージを on にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/271

## [v2026.1229.4](https://github.com/usadamasa/gh-manage/compare/v2026.1229.3...v2026.1229.4) - 2026-12-29

### Features
- claude-review: gh-manage の固定先だけの PR を low にする (commit の確認とバイナリの更新) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/269

## [v2026.1229.3](https://github.com/usadamasa/gh-manage/compare/v2026.1229.2...v2026.1229.3) - 2026-12-29

### Features
- claude-review: gh-manage の固定先だけの差分を見分ける (low にする土台) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/267

## [v2026.1229.2](https://github.com/usadamasa/gh-manage/compare/v2026.1229.1...v2026.1229.2) - 2026-12-29

### Features
- feat: low にできる変更の決まりを 1 つにまとめ、画面表示の例外を統合する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/255

## [v2026.1229.1](https://github.com/usadamasa/gh-manage/compare/v2026.1229.0...v2026.1229.1) - 2026-12-29

### Refactoring
- feat: claude-review の prepare と rounds を、Release のバイナリに切り替える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/261

## [v2026.1229.0](https://github.com/usadamasa/gh-manage/compare/v2026.1228.22...v2026.1229.0) - 2026-12-29

### Features
- ktlo のラベルを全リポジトリへ足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/263

## [v2026.1228.22](https://github.com/usadamasa/gh-manage/compare/v2026.1228.21...v2026.1228.22) - 2026-12-28

### Refactoring
- feat: claude-review の prepare と rounds のコマンドを足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/260

## [v2026.1228.21](https://github.com/usadamasa/gh-manage/compare/v2026.1228.20...v2026.1228.21) - 2026-12-28

### Refactoring
- feat: claude-review-post の本文の描画を、Release のバイナリに切り替える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/257

## [v2026.1228.20](https://github.com/usadamasa/gh-manage/compare/v2026.1228.19...v2026.1228.20) - 2026-12-28

### Refactoring
- feat: claude-review のコメントの本文を作る comment コマンドを足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/256

## [v2026.1228.19](https://github.com/usadamasa/gh-manage/compare/v2026.1228.18...v2026.1228.19) - 2026-12-28

### Features
- feat(actions): Go のバイナリを Release へ載せる共有の action を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/253

## [v2026.1228.18](https://github.com/usadamasa/gh-manage/compare/v2026.1228.17...v2026.1228.18) - 2026-12-28

### Refactoring
- feat: claude-review の判定の組み立てを、Release のバイナリに切り替える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/251

## [v2026.1228.17](https://github.com/usadamasa/gh-manage/compare/v2026.1228.16...v2026.1228.17) - 2026-12-28

### Refactoring
- feat: claude-review の高リスクパスの照合を、Release のバイナリに切り替える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/248
- feat: claude-review の判定の組み立てを Go で足す (action はまだ使わない) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/249

## [v2026.1228.16](https://github.com/usadamasa/gh-manage/compare/v2026.1228.15...v2026.1228.16) - 2026-12-28

### Features
- feat: release に claude-review のバイナリと checksum を載せる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/246
### Refactoring
- feat: claude-review の高リスクパスの照合を Go で足す (action はまだ使わない) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/245
### Other
- test: 128 KiB の verdict のテストが 20 秒かかるのを直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/244

## [v2026.1228.15](https://github.com/usadamasa/gh-manage/compare/v2026.1228.14...v2026.1228.15) - 2026-12-28

### Documentation
- docs: auto-merge-low に入れていない対策を書く by @usadamasa in https://github.com/usadamasa/gh-manage/pull/242

## [v2026.1228.14](https://github.com/usadamasa/gh-manage/compare/v2026.1228.13...v2026.1228.14) - 2026-12-28

### Features
- setup-nix を macOS の runner で速くする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/238

## [v2026.1228.13](https://github.com/usadamasa/gh-manage/compare/v2026.1228.12...v2026.1228.13) - 2026-12-28

### Refactoring
- test: 複数行の YAML を raw string で書く by @usadamasa in https://github.com/usadamasa/gh-manage/pull/239

## [v2026.1228.12](https://github.com/usadamasa/gh-manage/compare/v2026.1228.11...v2026.1228.12) - 2026-12-28

### Features
- ci: main への push でも CI を動かす by @usadamasa in https://github.com/usadamasa/gh-manage/pull/236

## [v2026.1228.11](https://github.com/usadamasa/gh-manage/compare/v2026.1228.10...v2026.1228.11) - 2026-12-28

### Features
- feat: 自動マージを dry-run で 8 リポジトリへ広げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/232

## [v2026.1228.10](https://github.com/usadamasa/gh-manage/compare/v2026.1228.9...v2026.1228.10) - 2026-12-28

### Dependencies
- chore(deps): go.yaml.in/yaml を v3 から v4 へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/231

## [v2026.1228.9](https://github.com/usadamasa/gh-manage/compare/v2026.1228.8...v2026.1228.9) - 2026-12-28

### Dependencies
- chore(deps): go-github を v93 から v94 へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/230

## [v2026.1228.8](https://github.com/usadamasa/gh-manage/compare/v2026.1228.7...v2026.1228.8) - 2026-12-28

### Features
- feat: agents-daemon の自動マージを on にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/228

## [v2026.1228.7](https://github.com/usadamasa/gh-manage/compare/v2026.1228.6...v2026.1228.7) - 2026-12-28

### Features
- feat: agents-daemon の自動マージのスイッチを settings で宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/225

## [v2026.1228.6](https://github.com/usadamasa/gh-manage/compare/v2026.1228.5...v2026.1228.6) - 2026-12-28

### Dependencies
- build(deps): Bump peter-evans/create-pull-request from 8.1.3 to 8.1.4 in /actions/update-flake-lock by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/189

## [v2026.1228.5](https://github.com/usadamasa/gh-manage/compare/v2026.1228.4...v2026.1228.5) - 2026-12-28

### Dependencies
- build(deps): Bump golang.org/x/crypto from 0.61.0 to 0.62.0 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/186

## [v2026.1228.4](https://github.com/usadamasa/gh-manage/compare/v2026.1228.3...v2026.1228.4) - 2026-12-28

### Features
- low と判定した PR を自動でマージする共有 action を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/221

## [v2026.1228.3](https://github.com/usadamasa/gh-manage/compare/v2026.1228.2...v2026.1228.3) - 2026-12-28

### Features
- リリースノートを PR の種類で分け、依存更新のラベルの宣言を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/219

## [v2026.1228.2](https://github.com/usadamasa/gh-manage/compare/v2026.1228.1...v2026.1228.2) - 2026-12-28

- feat: claude-review が 110,000 bytes までの差分を Claude に読ませる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/217

## [v2026.1228.1](https://github.com/usadamasa/gh-manage/compare/v2026.1228.0...v2026.1228.1) - 2026-12-28

- build(deps): Bump nixpkgs from `f13cc22` to `23bf328` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/190

## [v2026.1228.0](https://github.com/usadamasa/gh-manage/compare/v2026.1227.9...v2026.1228.0) - 2026-12-28

- nix: Go の差し替えを他のリポジトリからも使える flake に切り出す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/214

## [v2026.1227.9](https://github.com/usadamasa/gh-manage/compare/v2026.1227.8...v2026.1227.9) - 2026-12-27

- build(deps): Bump actions/create-github-app-token from 3.4.0 to 3.5.0 in /actions/tagpr by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/210
- build(deps): Bump go-arch-metrics from `179a342` to `97f310f` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/209
- build(deps): Bump Songmu/tagpr from 1.22.0 to 1.22.1 in /actions/tagpr by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/211

## [v2026.1227.8](https://github.com/usadamasa/gh-manage/compare/v2026.1227.7...v2026.1227.8) - 2026-12-27

- ci: symbol で落ちた週も module の検査結果を残す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/207

## [v2026.1227.7](https://github.com/usadamasa/gh-manage/compare/v2026.1227.6...v2026.1227.7) - 2026-12-27

- docs: DEPENDABOT_AUTOMERGE_TOKEN の配布先の記述を直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/202

## [v2026.1227.6](https://github.com/usadamasa/gh-manage/compare/v2026.1227.5...v2026.1227.6) - 2026-12-27

- settings: twigpui と apigap の必須チェックを base に揃える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/204
- build(deps): Bump anthropics/claude-code-action in / by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/188

## [v2026.1227.5](https://github.com/usadamasa/gh-manage/compare/v2026.1227.4...v2026.1227.5) - 2026-12-27

- ci: 低リスクの Dependabot PR に auto-merge を予約する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/201

## [v2026.1227.4](https://github.com/usadamasa/gh-manage/compare/v2026.1227.3...v2026.1227.4) - 2026-12-27

- settings: go-arch-metrics の main に ci-status-check を必須にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/199

## [v2026.1227.3](https://github.com/usadamasa/gh-manage/compare/v2026.1227.2...v2026.1227.3) - 2026-12-27

- settings: DEPENDABOT_AUTOMERGE_TOKEN を Dependabot を使う全リポジトリへ配る by @usadamasa in https://github.com/usadamasa/gh-manage/pull/197

## [v2026.1227.2](https://github.com/usadamasa/gh-manage/compare/v2026.1227.1...v2026.1227.2) - 2026-12-27

- claude-review を上限の回数で止める by @usadamasa in https://github.com/usadamasa/gh-manage/pull/195

## [v2026.1227.1](https://github.com/usadamasa/gh-manage/compare/v2026.1227.0...v2026.1227.1) - 2026-12-27

- Dependabot の runner を settings で管理し、workspace の Dependabot を動かす by @usadamasa in https://github.com/usadamasa/gh-manage/pull/193

## [v2026.1227.0](https://github.com/usadamasa/gh-manage/compare/v2026.1220.2...v2026.1227.0) - 2026-12-27

- claude-review のリスクを、当たったパスではなく変更の内容で決める by @usadamasa in https://github.com/usadamasa/gh-manage/pull/191

## [v2026.1220.2](https://github.com/usadamasa/gh-manage/compare/v2026.1220.1...v2026.1220.2) - 2026-12-20

- GitHub 側で足された ruleset の bypass を週次の drift で検知する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/184

## [v2026.1220.1](https://github.com/usadamasa/gh-manage/compare/v2026.1220.0...v2026.1220.1) - 2026-12-20

- agents-config の ruleset に admin の bypass が復活しないよう宣言から外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/182

## [v2026.1220.0](https://github.com/usadamasa/gh-manage/compare/v2026.1217.0...v2026.1220.0) - 2026-12-20

- feat: plugin がコマンドを実行させる設定の変更を、claude-review の共通の固定パスで high にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/180

## [v2026.1217.0](https://github.com/usadamasa/gh-manage/commits/v2026.1217.0) - 2026-12-17

- step 1: go-template からスケルトンを移植する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/9
- step 2: 設定 schema と base + overlay の合成 (render) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/10
- step 3: live 状態の読み取りと snapshot by @usadamasa in https://github.com/usadamasa/gh-manage/pull/11
- Go 1.27 と開発ツール､GitHub Actions の最新化 by @usadamasa in https://github.com/usadamasa/gh-manage/pull/13
- step 4: plan (desired と live の差分) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/12
- step 5: apply 前半 (repository 設定､リポジトリ作成､rulesets) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/14
- apply: variables と secrets (Actions / Dependabot) を書き込む by @usadamasa in https://github.com/usadamasa/gh-manage/pull/15
- ci: settings/ を GitHub に反映する workflow (PR plan / main apply / weekly drift) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/16
- settings: agents-daemon を管理下に入れる (bootstrap の 1 リポジトリ目) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/17
- settings: japanese-writer と go-arch-metrics を管理対象に加える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/18
- plan の list / map 変更を YAML の diff で出す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/21
- orm-discovery-mcp-go と twigpui を管理対象に追加する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/24
- settings: orm-discovery-mcp-go へ tagpr の variable と secret を配布する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/25
- plan の diff で live にだけあるキーを削除として出さない by @usadamasa in https://github.com/usadamasa/gh-manage/pull/26
- plan の diff で rules の並び順の違いを出さない by @usadamasa in https://github.com/usadamasa/gh-manage/pull/27
- managed_topic: 管理下のリポジトリに marker の topic を必ず付ける by @usadamasa in https://github.com/usadamasa/gh-manage/pull/28
- settings: 残り 11 リポジトリを管理下に入れ、managed_topic を付ける by @usadamasa in https://github.com/usadamasa/gh-manage/pull/29
- settings: acm-discovery に tagpr 用の variable と secret を宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/30
- settings: tagpr の variable と secret を base に移し全リポジトリへ配布する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/31
- workbench: 未登録の issue / PR を毎時 Project に追加する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/32
- workbench: gh project の owner を @me で引く by @usadamasa in https://github.com/usadamasa/gh-manage/pull/34
- workbench: gh project をやめて GraphQL で追加する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/35
- workbench: usadamasa/workspace を Harness として追加する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/37
- settings: workspace を管理下に入れる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/38
- claude: bin/gh-manage を sandbox の excludedCommands に入れる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/39
- settings: workspace の ruleset main で ci-status-check を必須にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/40
- plan: from_env の環境変数が無くても plan を通す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/41
- ci: GitHub Actions の固定を pinact から gh-actions-lock v0.2.0 へ移行する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/42
- 開発ツールの管理を aqua から nix の devShell へ移す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/43
- nix 移行の後始末 (spm-go の GOROOT、settings の Go、句読点) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/44
- settings の JSON Schema を提供する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/46
- feat: 管理しないが存在を前提にするリソースを data で宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/49
- go-arch-metrics を 2026.1018.3 に上げ、spm-go を外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/51
- go-arch-metrics を 2026.1018.4 に上げ、vulncheck を測り直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/52
- 「schema」の用例を JSON Schema と Go の検証で書き分ける by @usadamasa in https://github.com/usadamasa/gh-manage/pull/53
- nixpkgs を上げて go を 1.27.3 にする (GO-2026-6809) by @usadamasa in https://github.com/usadamasa/gh-manage/pull/54
- GH_AUTOMATION_TOKEN を private の 3 リポジトリへ配る by @usadamasa in https://github.com/usadamasa/gh-manage/pull/55
- Dependabot で gomod・github-actions・nix を週次で更新する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/56
- govulncheck を週次で定期実行する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/60
- build(deps): Bump actions/upload-artifact from 7.0.1 to 7.0.2 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/58
- build(deps): Bump golang.org/x/crypto from 0.57.0 to 0.58.0 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/59
- build(deps): Bump github.com/cli/go-gh/v2 from 2.16.1 to 2.16.2 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/57
- dotfile の ruleset に required status check ci-status-check を付ける by @usadamasa in https://github.com/usadamasa/gh-manage/pull/62
- go.mod の toolchain を修正版の go1.27.3 にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/63
- setup-nix を管理下リポジトリ共有の composite action にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/64
- verify-actions-lock と tagpr を共有の composite action にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/69
- topics の要素を topic の形式で検査する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/70
- setup-nix に Nix store の cache を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/72
- ci: pull_request の types に edited を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/73
- build(deps): Bump go-arch-metrics from `2161896` to `19df3fd` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/75
- build(deps): Bump github.com/cli/go-gh/v2 from 2.16.2 to 2.17.0 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/74
- ci: pull_request の types から edited を外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/77
- nixpkgs を go_1_26 = 1.26.10 の nixos-unstable (1c89083) へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/78
- ci: verify-actions-lock の gh-actions-lock を v0.4.0 へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/82
- docs: verify-actions-lock の版上げの注意を実態に合わせる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/83
- docs: setup-nix の README から actions.lock の記述を消す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/84
- acm-discovery を private のままにする理由を settings に書く by @usadamasa in https://github.com/usadamasa/gh-manage/pull/85
- issue の label を管理対象に足し、agents-daemon の label を宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/86
- settings: 共通ラベルを base.yaml に宣言して全リポジトリへ配る by @usadamasa in https://github.com/usadamasa/gh-manage/pull/87
- settings: 使用中のラベルを宣言し、prune.labels を有効にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/88
- settings: acm-discovery と twigpui の area: ラベルの色を揃える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/89
- build(deps): Bump go.yaml.in/yaml/v3 from 3.0.5 to 3.0.6 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/79
- build(deps): Bump Songmu/tagpr from 1.21.3 to 1.21.4 in /actions/tagpr by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/80
- refactor: 外から参照されない internal/log と Config.ManagedTopic を消す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/90
- build(deps): go-arch-metrics を 2026.1107.0 へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/91
- agents-config に area ラベル 9 個を宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/92
- build(deps): Bump nixpkgs from `1c89083` to `1d06008` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/94
- build(deps): Bump Songmu/tagpr from 1.21.4 to 1.22.0 in /actions/tagpr by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/93
- agents-daemon に Dependabot secret DEPENDABOT_AUTOMERGE_TOKEN を配布する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/95
- Go を 1.27.4 に上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/96
- build: go-arch-metrics を 2026.1111.0 に上げ、lint の analyze-modularity を --quiet にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/97
- setup-nix の nix store cache を default branch でだけ保存し、PR をまたいで効かせる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/98
- devShell の go を go.dev の配布バイナリにし、go-arch-metrics を上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/99
- setup-nix に cache と devshell の input を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/100
- 管理下リポジトリに tier の topic を宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/101
- chore: flake の go-arch-metrics を 2026.1111.1 へ上げる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/102
- japanese-writer に area: ラベルを宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/103
- gh-manage の DEPENDABOT_AUTOMERGE_TOKEN を data に宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/104
- PR のラベル同期を reusable workflow にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/105
- agents-marketplace の main ruleset で ci-status-check を必須にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/107
- docs: 記述と実態の食い違いを直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/108
- fix: sync-pr-labels の job が CANCELLED で PR に残らないようにする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/112
- build(deps): Bump go-arch-metrics from `2231dcd` to `75fe57a` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/115
- build(deps): Bump nixpkgs from `1d06008` to `0490633` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/114
- build(deps): Bump actions/create-github-app-token from 3.3.0 to 3.4.0 in /actions/tagpr by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/113
- build(deps): Bump golang.org/x/crypto from 0.58.0 to 0.59.0 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/110
- コメントから github-ops の skill 名を外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/116
- docs: .golangci.yml の冒頭コメントから skill 名を外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/117
- Workbench (Project 5) への自動追加の仕組みを外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/118
- verify-actions-lock の README に GH_TOKEN の制約を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/120
- agents-config のラベル宣言から area: capture を外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/121
- CLAUDE.md から PR の作り方の利用者の値を消す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/122
- CLAUDE.md・README・agents-config の area の表記とずれを直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/124
- 半角カナの句読点と 120 桁を超える md の本文行を直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/125
- テストの ptr ヘルパーを new(expr) に置き換える by @usadamasa in https://github.com/usadamasa/gh-manage/pull/126
- agents-marketplace に area ラベルを宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/127
- agents-marketplace に CLAUDE_CODE_OAUTH_TOKEN を配る by @usadamasa in https://github.com/usadamasa/gh-manage/pull/128
- feat: agents-marketplace に claude-review ラベルを宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/129
- feat: agents-marketplace に claude-reviewed ラベルを宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/130
- agents-marketplace の claude-review に pull_request_target を許す Actions policy を管理する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/131
- Actions policy の中身を個別の GET で読む by @usadamasa in https://github.com/usadamasa/gh-manage/pull/133
- feat: claude-review を composite action にし、レビュー後のラベルを risk: low / risk: high にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/132
- feat: gh-manage 自身の PR でも claude-review を動かす by @usadamasa in https://github.com/usadamasa/gh-manage/pull/134
- claude-review のコメントをバッジ・alert・表と隠しブロックの JSON で書く by @usadamasa in https://github.com/usadamasa/gh-manage/pull/136
- flake.lock を上げて PR を作る composite action を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/139
- docs: GH_AUTOMATION_TOKEN の使い道を actions/update-flake-lock へのリンクにする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/143
- build(deps): Bump nixpkgs from `0490633` to `2786a2a` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/142
- build(deps): Bump go-arch-metrics from `75fe57a` to `b4d0d2e` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/141
- build(deps): Bump peter-evans/create-pull-request from 8.1.1 to 8.1.3 in /actions/update-flake-lock by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/140
- claude-review: Claude の出力と verdict を環境変数でなくファイルで script へ渡す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/144
- claude-review の prompt を CI で評価する workflow を足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/146
- claude-review: 知らない構文を誤りとせず、根拠の無い疑いを must にしない by @usadamasa in https://github.com/usadamasa/gh-manage/pull/145
- orm-discovery-mcp-go に area: ラベル 10 個を宣言する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/147
- chore: orm-discovery-mcp-go の旧 backlog のラベルを宣言から外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/148
- fix: setup-nix の nix-installer を固定し、Go を 1.27.5 に上げて CI を直す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/154
- feat: セキュリティ設定を settings の security で管理する by @usadamasa in https://github.com/usadamasa/gh-manage/pull/155
- feat: 公開リポジトリのセキュリティ設定を有効にし、usadamasa を管理下に入れる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/156
- refactor: GitHub API の呼び出しを go-github に任せ、自前の endpoint と型を減らす by @usadamasa in https://github.com/usadamasa/gh-manage/pull/162
- build(deps): Bump anthropics/claude-code-action from 1.0.290 to 1.0.296 in /actions/claude-review by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/166
- build(deps): Bump golang.org/x/crypto from 0.59.0 to 0.61.0 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/165
- build(deps): Bump github.com/cli/go-gh/v2 from 2.17.0 to 2.17.1 by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/167
- build(deps): Bump go-arch-metrics from `b4d0d2e` to `179a342` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/163
- build(deps): Bump nixpkgs from `2786a2a` to `f13cc22` by @dependabot[bot] in https://github.com/usadamasa/gh-manage/pull/168
- Dependabot で claude-code-action の更新を 1 本の PR にまとめる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/169
- 全リポジトリの ruleset main に Copilot の自動コードレビューを足す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/170
- live から写した null を含む ruleset を apply で書き戻せるようにする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/171
- twigpui の ruleset が plan で毎回差分にならないよう code_coverage を live に合わせる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/172
- 使えない Copilot の自動コードレビューの rule を全リポジトリから外す by @usadamasa in https://github.com/usadamasa/gh-manage/pull/173
- tier-1 のリポジトリで claude-review を使えるよう secret・ラベル・Actions policy を配る by @usadamasa in https://github.com/usadamasa/gh-manage/pull/174
- claude-review の共通の固定パスと README を横展開の実例に合わせる by @usadamasa in https://github.com/usadamasa/gh-manage/pull/175
- agents-marketplace の tier を実態に合わせて tier-1 にする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/176
- feat: claude-review のバッジの色だけで判定と指摘の有無が分かるようにする by @usadamasa in https://github.com/usadamasa/gh-manage/pull/177
- ci: gh-manage の action をリリースタグで呼べるよう、マージのたびに calver のタグを付ける by @usadamasa in https://github.com/usadamasa/gh-manage/pull/178
