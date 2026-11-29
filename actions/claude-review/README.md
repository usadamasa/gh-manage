# claude-review

PR の差分を Claude にコードレビューさせ、要約・指摘・リスク (`low` / `high`) を PR に書く。
2 つの action からなり、`claude-review` が読み取りだけでレビューとリスクを決め、
`claude-review-post` が結果を PR のコメント・commit status・ラベルに書く。

- 差分は compare API (`base.sha...head.sha`) から取り、乱数の名前の囲いに入れて prompt に埋める。
  PR の head は checkout も実行もしない
- Claude が読めるのは作業ディレクトリ (呼び出し側が checkout した base) だけで、Read・Grep・Glob に限る。
  `.git`・`/proc`・`/tmp`・`$RUNNER_TEMP` は名指しでも塞ぐ
- リスクは fail-closed で決める。固定パスに触れず、schema の検証を通った Claude の `low` だけが `low` になる。
  token が無い、差分が大きすぎる、Claude が失敗したときは `high` (`source: error`)
- 固定パスは実行されるファイルと設定 ([high-risk-paths.txt](high-risk-paths.txt))。
  指示の md (CLAUDE.md、SKILL.md など) は含めず、文言だけの変更かを Claude に判定させる
- 結果は計測用で、どこもゲートしない (approve も request changes もせず、status は常に `success`)

## 呼び方

### 呼び出し側の workflow

ラベル `claude-review` を付けた PR だけをレビューする。Claude を呼ぶ job (`judge`) には読み取りの権限だけを渡し、
書き込みは別の job (`post`) で行う。`high-risk-paths` と `review-instructions` は workflow に書くので、
それを変える PR は共通の固定パス `^\.github/` で `high` になる。
例の `high-risk-paths` と `review-instructions` は agents-marketplace のもの。

```yaml
name: claude-review

on:
  pull_request_target:
    types:
      - labeled

# claude-review ラベルの run だけを PR ごとの group にまとめ、前の run を取り消す
concurrency:
  group: ${{ github.workflow }}-${{ github.event.pull_request.number }}-${{ github.event.label.name == 'claude-review' && 'review' || github.run_id }}
  cancel-in-progress: true

permissions: {}

jobs:
  judge:
    if: github.event.label.name == 'claude-review'
    runs-on: ubuntu-latest
    # Claude の step はこの timeout で切る (composite の step は timeout-minutes を持てない)
    timeout-minutes: 25
    permissions:
      contents: read
    # action が出力を返さずに落ちたときも high の error として後段へ渡す
    outputs:
      verdict: ${{ steps.review.outputs.verdict }}
      risk: ${{ steps.review.outputs.risk || 'high' }}
      source: ${{ steps.review.outputs.source || 'error' }}
      head-sha: ${{ github.event.pull_request.head.sha }}
    steps:
      # ref を指定しない checkout は base を取る。claude-code-action は workspace に git の repository を要する
      - uses: actions/checkout@v7.0.1
        with:
          persist-credentials: false
      - id: review
        uses: usadamasa/gh-manage/actions/claude-review@main
        with:
          claude-code-oauth-token: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}
          high-risk-paths: |
            ^\.claude-plugin/
            ^plugins/[^/]+/hooks/
            ^plugins/[^/]+/scripts/
            ^plugins/harness/cmd/guard-
            ^plugins/harness/internal/
            ^plugins/harness/schemas/
            ^scripts/
          review-instructions: |
            このリポジトリは Claude Code の plugin marketplace (skill・hook・Go の CLI を配る)。
            `plugin.json` の `version` 以外 (hook、MCP server、コマンドの宣言など) が変わるなら high にする。

  post:
    needs:
      - judge
    # judge が失敗しても error の high を書く。ラベルの付け直しで取り消された run は書かない
    if: ${{ !cancelled() && github.event.label.name == 'claude-review' }}
    runs-on: ubuntu-latest
    timeout-minutes: 5
    permissions:
      contents: read
      # issues: write はラベルを付け外しする issues API のため
      issues: write
      pull-requests: write
      statuses: write
    steps:
      - uses: usadamasa/gh-manage/actions/claude-review-post@main
        with:
          verdict: ${{ needs.judge.outputs.verdict }}
```

### claude-review の入力と出力

| 入力 | 内容 |
| --- | --- |
| `claude-code-oauth-token` | claude-code-action の OAuth トークン。空なら Claude を呼ばず `high` |
| `github-token` | compare API と claude-code-action に渡す読み取りの token。既定は `github.token` |
| `high-risk-paths` | 固定パスに足す、リポジトリ固有のパターン (改行区切りの `grep -Ei` の正規表現)。壊れた正規表現は step を失敗させる |
| `review-instructions` | prompt の差分の前に足す、リポジトリ固有の指示 |

| 出力 | 内容 |
| --- | --- |
| `verdict` | レビューとリスクをまとめた 1 行の JSON。`claude-review-post` の入力 |
| `risk` | `low` か `high` |
| `source` | リスクの出どころ。`path` (固定パス)、`claude`、`error` |
| `head-sha` | レビューした PR の head SHA |

### claude-review-post の入力

| 入力 | 内容 |
| --- | --- |
| `verdict` | `claude-review` の出力 `verdict`。空か形が合わないときは `high` の error として書く |
| `trigger-label` | レビューの起点のラベル。既定は `claude-review` |
| `github-token` | `issues: write`、`pull-requests: write`、`statuses: write` を持つ token。既定は `github.token` |

### 参照の固定

`@main` の参照と、`claude-review` が呼ぶ `anthropics/claude-code-action` は、呼び出し側で `gh actions-lock` を
実行して `actions.lock` に記録する。この action の更新を取り込むときは `gh actions-lock --relock` で記録を進める。
gh-manage 自身は [claude-review.yaml](../../.github/workflows/claude-review.yaml) から `$/` で呼び、base の commit の action を使う。

## リポジトリへの入れ方

gh-manage の `settings/repos/<repo>.yaml` に次を足し、apply で配る。

```yaml
# pull_request_target は event policy を持たない public リポジトリでは既定の policy で止まる。
# allowed_events は allowlist なので、claude-review.yml だけに絞って許す
actions_policies:
  claude-review-pull-request-target:
    enforcement: active
    conditions:
      workflow_path:
        include:
          - .github/workflows/claude-review.yml
        exclude: []
    rules:
      - type: restrict_action_events
        parameters:
          allowed_events:
            - pull_request_target
secrets:
  # claude setup-token で作る OAuth トークン。apply を動かす環境の環境変数から読む
  CLAUDE_CODE_OAUTH_TOKEN:
    from_env: CLAUDE_CODE_OAUTH_TOKEN
labels:
  claude-review:
    color: "0e8a16"
    description: "Claude にコードレビューさせる (付けると workflow が動き、終わると外れる)"
  "risk: low":
    color: "c2e0c6"
    description: "claude-review の判定で、人のレビューを経ずにマージしてよい変更"
  "risk: high":
    color: "d93f0b"
    description: "claude-review の判定で、人のレビューが要る変更 (判定の失敗を含む)"
```

workflow のファイル名は `actions_policies` の `workflow_path` と揃える。
`risk: low` と `risk: high` が無いリポジトリでは、ラベルを付けずに warning を出して続ける。

## 使い方

1. PR にラベル `claude-review` を付ける。workflow が動き、書き終えるとラベルは外れる
2. 結果を読む
   - レビューのコメント: 要約、指摘 (観点・重さ・場所・直し方)、最後にリスクと理由
   - head SHA の commit status `claude-review`: description に `risk: <リスク> (<出どころ>)`
3. ラベル `risk: low` か `risk: high` が付く (反対側が付いていれば外れる)
   - `risk: low`: 固定パスに触れず、Claude が人のレビューを経ずにマージしてよいと判定した
   - `risk: high`: 人のレビューが要る。固定パスに触れた、Claude が high と判定した、判定に失敗した、のどれか
4. push の後にもう一度頼むときは、`claude-review` を付け直す。前のレビューのコメントは `OUTDATED` で隠れ、最新の 1 件だけが見える

ラベルは最後にレビューした head SHA の判定で、その後の push では変わらない。今の head の判定は commit status で見る。
