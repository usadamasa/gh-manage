# claude-review

PR の差分を Claude にコードレビューさせ、要約・指摘・リスク (`low` / `high`) を PR に書く。
2 つの action からなり、`claude-review` が読み取りだけでレビューとリスクを決め、
`claude-review-post` が結果を PR のコメント・commit status・ラベルに書く。

- 差分は compare API (`base.sha...head.sha`) から取り、乱数の名前の囲いに入れて prompt に埋める。
  PR の head は checkout も実行もしない。読ませる差分は 110,000 bytes まで (理由は [prepare.sh](prepare.sh))
- Claude が読めるのは作業ディレクトリ (呼び出し側が checkout した base) だけで、Read・Grep・Glob に限る。
  `.git`・`/proc`・`/tmp`・`$RUNNER_TEMP` は名指しでも塞ぐ
- リスクは変更の内容で決める。Claude が `low` にするのは、挙動が変わらない変更と、変わる挙動ごとにテストがあり、
  認証・削除・外部への書き込み・依存・guard に触れず、revert で戻せるコードの変更。基準は [prompt.md](prompt.md) の `risk` の節にある。
  CI が作り直して突き合わせる checksum の値の更新は、配布の変更に数えない
- 実行されるファイルと設定 (高リスクパス、[high-risk-paths.txt](high-risk-paths.txt)) に触れたら、当たったパスを Claude に渡し、
  実行・権限・依存・配布の挙動が変わるかを確かめさせる。触れただけでは `high` にしない。
  hook や CI のファイルでも、コメントだけの変更なら `low` になりうる
- fail-closed で決める。schema の検証を通った Claude の `low` だけが `low` になる。
  token が無い、差分が大きすぎる、Claude が失敗したときは `high` (`source: error`)
- claude-review 自身の判定を決めるファイル (自己変更パス、[self-paths.txt](self-paths.txt)) を変える PR だけは、
  Claude の判定にかかわらず `high` に固定する (`source: path`)
- gh-manage の action の固定先を進めるだけの PR は `low` にできる。条件は、変わる行が `uses: usadamasa/gh-manage/...@<ref>` と
  `actions.lock` の gh-manage の固定先だけで、新しい commit が gh-manage の main に入っていること。
  このときは自己変更パス (`claude-review.yaml` の `uses:`) でも固定しない。ほかの action の固定先が混ざる PR は `high` のまま
- 1 つの PR で `max-rounds` 回 (既定 3) レビューした後は、ラベルを付け直しても Claude を呼ばない (`source: limit`、`high`)。
  下の「回数の上限」
- 結果は計測用で、どこもゲートしない (approve も request changes もせず、status は常に `success`)

## 呼び方

### 呼び出し側の workflow

ラベル `claude-review` を付けた PR だけをレビューする。Claude を呼ぶ job (`judge`) には読み取りの権限だけを渡し、
書き込みは別の job (`post`) で行う。`high-risk-paths` と `review-instructions` は workflow に書く。
workflow のファイル名は `claude-review.yaml` か `claude-review.yml` にする。それを変える PR は自己変更パスで `high` になる。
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
      # private のリポジトリでだけ要る (前のレビューを数える)。public なら無くても読める
      pull-requests: read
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
        uses: usadamasa/gh-manage/actions/claude-review@vYYYY.MMDD.N
        with:
          claude-code-oauth-token: ${{ secrets.CLAUDE_CODE_OAUTH_TOKEN }}
          high-risk-paths: |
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
      - uses: usadamasa/gh-manage/actions/claude-review-post@vYYYY.MMDD.N
        with:
          verdict: ${{ needs.judge.outputs.verdict }}
```

### claude-review の入力と出力

| 入力 | 内容 |
| --- | --- |
| `claude-code-oauth-token` | claude-code-action の OAuth トークン。空なら Claude を呼ばず `high` |
| `github-token` | compare API、前のレビューの読み取り、claude-code-action に渡す読み取りの token。既定は `github.token` |
| `high-risk-paths` | 高リスクパスに足す、リポジトリ固有のパターン (改行区切りの正規表現。Go の regexp の文法で、大文字小文字を区別しない)。当たっただけでは `high` にならない。必ず `high` にしたい変更は `review-instructions` に書く。壊れた正規表現は step を失敗させる |
| `review-instructions` | prompt の差分の前に足す、リポジトリ固有の指示 |
| `max-rounds` | 1 つの PR でのレビューの回数の上限。既定は `3`。変えるときは `claude-review-post` にも同じ値を渡す |

| 出力 | 内容 |
| --- | --- |
| `verdict` | レビュー、リスク、費用をまとめた 1 行の JSON。`claude-review-post` の入力 |
| `risk` | `low` か `high` |
| `source` | リスクの出どころ。`path` (自己変更パス)、`claude`、`limit` (回数の上限)、`error` |
| `head-sha` | レビューした PR の head SHA |

### claude-review-post の入力

| 入力 | 内容 |
| --- | --- |
| `verdict` | `claude-review` の出力 `verdict`。空か形が合わないときは `high` の error として書く |
| `trigger-label` | レビューの起点のラベル。既定は `claude-review` |
| `max-rounds` | 1 つの PR でのレビューの回数の上限。既定は `3`。上限に達したら、エージェントへの指示がラベルの付け直しを止める。`claude-review` と同じ値にする |
| `github-token` | `issues: write`、`pull-requests: write`、`statuses: write` を持つ token。既定は `github.token` |

### 判定のコマンド

レビューの回数の数え (`rounds`)、高リスクパスの照合と prompt の組み立て (`prepare`)、レビューとリスクをまとめた判定 (`verdict`) の組み立て、
PR に書くコメントの本文 (`comment`) は、
Go のコマンド (`cmd/claude-review`) が行う。action は実行時にビルドせず、
[binary.txt](binary.txt) が固定した版のバイナリを gh-manage の Release から取り、sha256 を確かめてから使う ([fetch-bin.sh](fetch-bin.sh))。
取れないか sha256 が合わなければ step が落ち、判定は `high` (`source: error`) になる。取る step には token を渡さない。
`claude-review-post` も同じ版を取る。取れなければ、決まった文の `high` (`source: error`) のコメントを書き、job は失敗で終える。
GitHub の API を読み書きするのは script で、コマンドは token の無い環境で動かす。
対応する runner は Linux の x86_64 と arm64。

action が使うのは固定した版のバイナリで、同じ commit の `cmd/claude-review` ではない。Go の判定を変えたら、
その変更が入った Release が出た後に `scripts/pin-claude-review.sh <タグ>` で binary.txt を上げる PR を出す。

### 参照の固定

`vYYYY.MMDD.N` の決め方と上げ方は [actions の「呼び方」](../README.md#呼び方) に従う。
`claude-review` が呼ぶ `anthropics/claude-code-action` も、呼び出し側の `actions.lock` に載る。
gh-manage 自身は [claude-review.yaml](../../.github/workflows/claude-review.yaml) から `$/` で呼び、base の commit の action を使う。

## リポジトリへの入れ方

gh-manage の `settings/repos/<repo>.yaml` に次を足し、apply で配る。

```yaml
# pull_request_target は event policy を持たない public リポジトリでは既定の policy で止まる。
# allowed_events は allowlist なので、claude-review.yaml だけに絞って許す
actions_policies:
  claude-review-pull-request-target:
    enforcement: active
    conditions:
      workflow_path:
        include:
          - .github/workflows/claude-review.yaml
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
    description: "Claude にレビューさせる"
  "risk: low":
    color: "c2e0c6"
    description: "人のレビュー不要"
  "risk: high":
    color: "d93f0b"
    description: "人のレビューが要る"
```

workflow のファイル名は `actions_policies` の `workflow_path` と揃える。
private のリポジトリでは `pull_request_target` が既定の policy で止まらないので、`actions_policies` は要らない。
`risk: low` と `risk: high` が無いリポジトリでは、ラベルを付けずに warning を出して続ける。

## 使い方

1. PR にラベル `claude-review` を付ける。workflow が動き、書き終えるとラベルは外れる
2. 結果を読む
   - レビューのコメント: 下の「コメントの見た目」
   - head SHA の commit status `claude-review`: description に `risk: <リスク> (<出どころ>)`
3. ラベル `risk: low` か `risk: high` が付く (反対側が付いていれば外れる)
   - `risk: low`: Claude が人のレビューを経ずにマージしてよいと判定した
   - `risk: high`: 人のレビューが要る。Claude が high と判定した、claude-review 自身を変えた、回数の上限に達した、判定に失敗した、のどれか
4. push の後にもう一度頼むときは、`claude-review` を付け直す。前のレビューのコメントは `OUTDATED` で隠れ、最新の 1 件だけが見える

ラベルは最後にレビューした head SHA の判定で、その後の push では変わらない。今の head の判定は commit status で見る。

prompt.md を変えたときは、gh-manage の workflow `claude-review-eval` (`.github/workflows/claude-review-eval.yaml`) で、
変更した ref の prompt を `evals/claude-review/` の case に回して main と比べる。`repo` が gh-manage でない case は、public のリポジトリのものだけを置ける。
差分は `pr.diff` に置く。大きな差分は置かず、`case.json` の `head_sha` で指す。

### 回数の上限

Claude を呼ぶ前に、[rounds.sh](rounds.sh) が reviews API を読み、`claude-review rounds` が、`github-actions[bot]` が書いた claude-review のレビューを数える。
隠したレビューと、レビューを得られなかった回も数に入る。

| 状況 | すること |
| --- | --- |
| `max-rounds` 未満 | レビューする |
| `max-rounds` 以上 | Claude を呼ばず、上限に達したことを PR に書く。最後のレビューの指摘は隠さない |
| 数えられない (API の失敗、権限の不足) | Claude を呼ばず、レビューを得られなかったものとして理由を書く |
| run の再実行 | 数えずにレビューする |

Claude を呼ばない 2 つの状況では、リスクは `high` になり、`risk: low` のラベルは外れる。

上限の後に追加で 1 回だけ回すには、知らせのコメントの run を開き、「Re-run all jobs」を押す。
再実行はラベルを付けた時点の commit をレビューする。push した後なら、ラベルを付け直し、上限で止まった run を再実行する。

この仕組みで防げるのは、ラベルの付け直しによる 4 回目以降だけになる。防げないものは次の 2 つ。

- run の再実行: Claude は利用者と同じ GitHub アカウントで動くので、API やコマンドからの再実行を見分けられない。
  エージェントへの隠しコメントで禁じるだけになる
- 途中で取り消された run: レビューを書かないので数に入らない

### コメントの見た目

上から次の順に並ぶ。描画は `claude-review comment` ([comment.go](../../internal/claudereview/comment.go))。

1. 見出しの行: risk と must・should・nit の件数のバッジ、レビューした commit、run へのリンク
2. 要約の alert: risk が high か must がある (レビューを得られなかったときを含む) と `CAUTION`、
   should があると `WARNING`、それ以外は `NOTE`
3. `Risk`: 判定の理由。高リスクパスに当たったときは、判定によらずその一覧を畳んで添える
4. `Findings`: must → should → nit の順の表。場所はレビューした SHA の行へのリンク
5. `Suggestions`: 表と同じ順の直し方を畳んで置く

本文が GitHub の上限 (65536 文字) を超えるときは、表と Suggestions の行を減らし、省いた件数を書く。
それでも超えるときは、隠しブロックの指摘を重さの低い側から落とし、最後に文を切り詰める。

### 隠しブロックの読み方

コメントの末尾の `<!-- claude-review:data` から `-->` までの 1 行が、判定の全部を持つ JSON になる。
先頭の行 `<!-- claude-review -->` で claude-review のコメントを見分け、末尾の隠しブロックを読む。

```bash
gh api "repos/<owner>/<repo>/pulls/<number>/reviews" \
  --jq '[.[] | select(.body | startswith("<!-- claude-review -->"))][-1].body' \
  | awk '$0 == "<!-- claude-review:data" { getline; print; exit }' | jq .
```

| キー | 内容 |
| --- | --- |
| `version` | 形のバージョン。今は `1` |
| `sha` | レビューした head の完全な SHA |
| `risk`、`source`、`claude_risk`、`risk_reason` | リスクの判定と出どころ (`claude`、`path`、`error`)、Claude の判定、理由。`limit` の知らせには隠しブロックが無い |
| `summary`、`review_error` | 要約と、レビューを得られなかった理由 (得られたら空) |
| `findings` | `severity`・`aspect`・`path`・`line` (数値か `null`)・`problem`・`suggestion`。表と同じ順 |
| `paths` | 当たった高リスクパス (自己変更パスを含む)。`low` のときも入る |
| `run` | run の URL |
| `omitted_findings` | 本文の上限のため JSON から落とした指摘の件数 (重さの低い側から落とす)。ふつうは `0` |
| `truncated` | 本文の上限のため、要約・理由・高リスクパスを切り詰めたら `true` |
| `round`、`max_rounds` | 今回を含めたレビューの番号 (claude-review が書いたレビューを、隠したものも含めて数える) と上限 |
| `agent_instruction` | エージェントが次にすること。下の表 |
| `cost_usd`、`num_turns`、`duration_ms`、`model` | レビューの費用 (USD)、ターン数、時間 (ms)、モデル。claude-code-action の `execution_file` から取り、取れなければ `null` |

| 状況 | `agent_instruction` |
| --- | --- |
| レビューを得られなかった | ラベルを付け直さず、理由を報告する |
| must も should も無い | 回し直しは要らない |
| must か should があり、`round` が `max_rounds` より小さい | 直して push し、起点のラベルを付け直して回し直す |
| must か should があり、`round` が `max_rounds` に達した | ラベルを付け直さず、残った指摘の扱いを尋ねる |
| must か should があり、前のレビューを読めず `round` が `null` | ラベルを付け直さず、残った指摘の扱いを尋ねる (job は失敗で終わる) |

同じ文を、隠しブロックの直前の `<!-- claude-review:agent ... -->` にも置く。JSON を読まずに次の手が分かる。

JSON の中の `@`、backtick、`<`、`>` は `@` のように書き、コメントを閉じる `-->` を作れない形にしてある。
JSON として読めば元の文字に戻る。
