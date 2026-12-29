# auto-merge-low

[claude-review](../claude-review/README.md) が最新の commit を `low` と判定した PR を、人の指示を待たずにマージする。
呼ばれるたびに開いている PR を全て調べ、条件を全て満たすものから番号の小さい 1 本をマージする。
残りは、マージの後の既定ブランチの CI が通ってから、次の回で調べ直す。

## マージする条件

1 つでも欠けた PR はマージしない。欠けた条件は job summary に出る。読み取りに失敗した回は、何もマージせずに失敗で終わる。
条件の本体は [decide.jq](decide.jq)。

- 作者がリポジトリの owner で、同じリポジトリのブランチから既定ブランチへ向く、Draft でない PR (bot とリリースの PR は入らない)
- 最新の commit の commit status とレビューが、どちらも `low`。ラベル `risk: low` は push しても外れないので見ない
- そのレビューに must と should の指摘が無い
- 判定の後にマージ先が変わっていない
- 最新の commit と既定ブランチの `ci-status-check` が成功している
- `.github/` に触れていない。PR が書き換えた workflow は、判定の status とレビューを偽れるため。
  例外は、差分の全体が gh-manage の action の固定先を進めるだけの PR (条件は [claude-review](../claude-review/README.md) の `low` と同じ)。
  この action が、判定とは別に差分を取って確かめる。書き換わった workflow が動かすのは gh-manage の main の commit に限られる
- ラベル `hold` が付いていない。見た目が変わる PR (`visual-paths`) では、判定の後に `hold` が外されている

見た目が変わる `low` の PR には、この action が `hold` を付ける。画面を見て確かめた後に外すと、マージの対象になる。
外した後に push すると、次の判定の後にまた付く。

## 入れていない対策

判定する Claude が読める範囲と、渡す secret は [claude-review](../claude-review/README.md) が持つ。
秘密の持ち出しへの次の対策は入れていない ([workspace#104](https://github.com/usadamasa/workspace/issues/104))。

- allow の列挙で読める範囲を絞る: allow は許す側の規則で、範囲を狭めない
- secret の無い環境で Claude を動かす: 判定の job に渡る secret は Claude 自身の OAuth トークンだけで、実行に要る
- 乱数のような文字列を含む出力を捨てる: 短く分割した出力は通り、token の形を伏せる処理に足す効き目が小さい

固定先だけの PR で確かめていないこと: `uses:` の ref が指す commit と、新しい固定先が前の固定先より新しいこと。
ref と `actions.lock` の commit が合うことは、呼び出し側の CI の [verify-actions-lock](../verify-actions-lock/README.md) が見る。

## 止め方

| 止めたいもの | 操作 |
| --- | --- |
| 全体 (急ぐとき) | 呼び出し側のリポジトリの Actions の画面で、workflow を「Disable workflow」で無効にする |
| 全体 | `settings/repos/<repo>.yaml` の変数 `AUTO_MERGE_LOW` を、`on` と `dry-run` のほかの値 (`off`) にする |
| 1 本の PR | ラベル `hold` を付けるか、Draft に戻す |

`AUTO_MERGE_LOW` の値は `settings/` で変える。GitHub の画面で変えた値は、次の apply で宣言の値に戻る。
workflow の無効化は apply で戻らない。無効にした後に `settings/` の値を変え、反映されてから有効に戻す。

自動でマージした PR にはラベル `auto-merged` が付く。

## 入力と出力

| 入力 | 内容 |
| --- | --- |
| `mode` | `on` でマージする。`dry-run` では結果を job summary に書くだけで、マージもラベルの付与もしない。ほかの値では何もしない |
| `client-id`、`private-key` | マージに使う GitHub App。contents: write と pull-requests: write が要る |
| `visual-paths` | 見た目が変わるパスの正規表現 (改行区切り) |
| `github-token` | 読み取りとラベルに使う token。既定は `github.token` |

出力 `merge-number` は、マージの対象に選んだ PR の番号。無ければ空。

## 呼び方

workflow のファイル名は、`settings/repos/<repo>.yaml` の `actions_policies` の `workflow_path` と揃える。
public のリポジトリでは `pull_request_target` が既定の policy で止まるので、使うイベントを全て `allowed_events` に書く。
ラベル `hold` と `auto-merged` も同じファイルで宣言する。
既定ブランチへの push で `ci-status-check` が動かないリポジトリでは、既定ブランチの CI の条件が満たされず、どの PR もマージされない。例は [agents-daemon.yaml](../../settings/repos/agents-daemon.yaml)。

```yaml
name: auto-merge-low

on:
  # CI と claude-review の完了、既定ブランチの CI の完了
  workflow_run:
    workflows: [ci, claude-review]
    types: [completed]
  # Draft の解除と、hold の取り外し
  pull_request_target:
    types: [ready_for_review, unlabeled]

# 取り消された回の PR は、次の回が全ての PR を調べ直すので拾える
concurrency:
  group: ${{ github.workflow }}
  cancel-in-progress: false

permissions: {}

jobs:
  auto-merge:
    if: >-
      (vars.AUTO_MERGE_LOW == 'on' || vars.AUTO_MERGE_LOW == 'dry-run')
      && (github.event_name != 'workflow_run' || github.event.workflow_run.conclusion == 'success')
      && (github.event.action != 'unlabeled' || github.event.label.name == 'hold')
    runs-on: ubuntu-latest
    timeout-minutes: 10
    permissions:
      checks: read
      contents: read
      issues: write
      pull-requests: write
      statuses: read
    steps:
      - uses: usadamasa/gh-manage/actions/auto-merge-low@vYYYY.MMDD.N
        with:
          mode: ${{ vars.AUTO_MERGE_LOW }}
          client-id: ${{ vars.TAGPR_CLIENT_ID }}
          private-key: ${{ secrets.TAGPR_PRIVATE_KEY }}
          visual-paths: |
            ^gui/frontend/src/
```

`vYYYY.MMDD.N` は [actions の「呼び方」](../README.md#呼び方) に従って置き換える。
