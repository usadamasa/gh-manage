---
name: running-gh-manage
description: Use when running gh-manage snapshot or apply, reading what a plan's diff means, or deciding why a key shows up (or does not) in plan output. Also when a secret, variable, ruleset, Actions policy, or label looks deleted or unchanged in plan and the reason is unclear.
---

# gh-manage を動かす

gh-manage は desired (settings/) と live (GitHub API) を毎回比べる stateless な reconciler。
各コマンドの挙動と plan の読み方は、コードではなくここに置く。README はコマンドの一覧だけを持つ。

## snapshot

`gh-manage snapshot [--repo name] [--minimize]` は、
live を `settings/repos/<name>.yaml` に書き出す (管理下に入れるとき)。
既存のファイルは上書きする。

- `--repo` を省くと自分が owner の全リポジトリを書き出す。archived と fork は `--include-archived` /
  `--include-forks` を付けたときだけ含める
- `--minimize` は base.yaml との差分だけを残す。base にあって live に無いものは `null` で書くので、render すると live と同じになる。
  base の `managed_topic` の topic は plan が足すものなので、live の topics にあっても overlay には書かない
- secret は値を読めないので名前だけ書き、`from_env` に同じ名前を入れる
- `data` は live に無い宣言なので書かない。上書きすると、data に並べていた名前は secrets などのセクションに出るので、
  手で data へ戻す
- variable は live の値を平文で書く。環境変数から読ませたいものは手で `from_env` に書き換える
- `security` には、そのリポジトリで使える設定だけを書く。private の secret scanning や CodeQL は出ない (`--minimize` では `null` になる)
- label は live のものを全部 `labels` に書く (既定ラベルも含む)。label を管理しないリポジトリなら `labels` を消す
- 最後に rate limit の残り (`X-RateLimit-Remaining`) を stderr に出す

## apply

`gh-manage apply [--yes] [--allow-publish]` は plan を表示し、確認のうえ適用する。`--yes` で確認を省く (CI 用)。

- repository は変わったキーだけを `PATCH` する。宣言していないキーは送らない
- ruleset は名前で探して、あれば `PUT`、無ければ `POST` で宣言全体を書く。削除は `prune.rulesets` のときだけ
- Actions policy (`actions_policies`) も ruleset と同じく名前で upsert する。削除は `prune.actions_policies` のときだけ。
  API の `PUT` は `conditions.workflow_path` を省くと live の絞り込みを残す。宣言から `conditions` を消しても絞り込みは外れない
- 宣言があって GitHub に無いリポジトリは `POST /user/repos` (`auto_init: true`) で作り、続けて宣言した設定をすべて入れる
- variable は無ければ `POST`、値が違えば `PATCH` する。削除は `prune.variables` のときだけ
- `from_env` の variable は plan の時点で環境変数から値を読む (値を比べるため)。無い (空も含む) と apply は何も書き込まずに止まる。
  plan は止まらず、その variable の値を比べずに notice (`!`) を出す (live に無ければ create)
- secret (Actions / Dependabot) は宣言したものを差分の有無にかかわらず毎回書き直す。
  リポジトリの公開鍵を取得し、`from_env` の環境変数の値を sealed box (`golang.org/x/crypto/nacl/box`) で封緘して `PUT` する。
  値は plan にも出力にも出さず、書き直す secret の名前だけを確認の前に表示する。
  削除は `prune.secrets` / `prune.dependabot_secrets` のときだけ
- label は名前で探して、あれば `PATCH`、無ければ `POST` で color と description を書く。削除は `prune.labels` のときだけ。
  新しいリポジトリは `auto_init` で既定ラベルが付くので、同名でも同じ upsert で書ける
- `security` は変わったキーだけを、ほかの設定を書き終えた後に書く。CodeQL の有効化は GitHub が検証の workflow を走らせる
  非同期の処理で、apply は完了を待たない。検証が終わる前の plan には同じ差分が出ることがある。
  新しく作るリポジトリには CodeQL を書かない (対象の言語がまだ無い)
- `dependabot_runner` は違うときだけ `PUT` する。新しく作るリポジトリには宣言した値を必ず書く
- `from_env` の環境変数が 1 つでも無い (空も含む) と、何も書き込まずに止める
- private を public にする変更が 1 件でもあれば、`--allow-publish` が無い限り何も書き込まずに止める

## plan の差分の見方

`gh-manage plan [--format text|json]` は live を読んで差分を出す。exit 0 = 差分なし、2 = 差分あり、1 = エラー。

- 宣言したキーが live と一致していれば同じとみなす。live 側にだけあるキー (server が埋める既定値など) は無視する
- base の `managed_topic` があれば、topics の desired はその topic を含む。`topics` を宣言していないリポジトリでは
  live の topics に足した形が desired になるので、plan には marker の `+` 行だけが出る
- ruleset と Actions policy の `rules` は `type` で対応付けて `parameters` を同じ規則で比べる。
  list 全体を宣言するので、live にだけある type は差分になる
- ruleset の `bypass_actors: []` は「bypass を持たない」の宣言で、live に actor があれば差分になり、apply で消える。
  キーを書かない ruleset では比べない
- Actions policy は repository に直接置いたものだけを比べる。organization・enterprise から継承した policy は live に入らない
- `security` は宣言したキーだけを比べる。CodeQL は有効か無効かだけを見て、言語の増減は差分にしない
- `dependabot_runner` は宣言したときだけ比べる。`standard` 以外の値は runner のラベルを表す
- list / map の update は YAML の diff で出す。old 側 (`--format json` の `old` も) は判定に使ったキーだけに絞るので、
  live にだけあるキーは `-` 行に出ない
- 出力はリポジトリごとに `+ create` / `~ update (key: old -> new)` / `- delete` / `= no change`。
  宣言されていないものは `!` の notice
- 宣言があって GitHub に無いリポジトリは create、archived のリポジトリは skip する
- secret は API が値を返さないので有無だけ比較する。apply では宣言した secret を毎回暗号化して書き直す
- 宣言していない ruleset / Actions policy / variable / secret / label は、`prune` で true にした種別だけ削除し、それ以外は notice として表示する
- label は `labels` キーを書いたリポジトリだけ比べる。書いていなければ live の label (既定ラベルを含む) は notice にも出ない。
  color は大文字小文字を区別せず、description は省くと空とみなすので、live に説明があれば消す差分になる
- `data` に並べた名前は管理しないが存在を前提にするもの (Terraform の data source)。create / delete / notice のどれにも出ず、
  `prune` でも消さない。live に無ければ、全リポジトリの plan を出したあとエラー (exit 1) で止まる。apply は何も書き込まずに止まる
- visibility を private から public に変える apply は `--allow-publish` を付けないと拒否する

## よくある誤読

| 見え方 | 実際 |
| ---- | ---- |
| plan に出ないキーが live にある | desired に書いていないキーは比べない。管理したいなら desired に書く |
| `render` の topics に `managed_topic` の topic が無い | marker は plan が live を見て足す。render は宣言した topics だけを出す |
| CodeQL を宣言したのに notice (`!`) が出るだけで有効にならない | GitHub が対象の言語を検出していない。コードか workflow が入ると差分になり、次の apply で有効になる |
| CodeQL の差分が apply の後も毎週出る | live の `state` が `configured` になっていない。リポジトリの Actions で CodeQL の run の結果を見る |
| secret が毎回「変更なし」なのに apply で書き直される | 値を比べられないので、宣言した secret は常に書き直す仕様 |
| Dependabot の run が 24 時間後に cancelled になる | `dependabot_runner` の live がラベルで、該当する runner が無い。`standard` を宣言すれば apply で戻る |
| 宣言していない variable が消えない | `prune.variables` が false。notice (`!`) に出るだけで削除しない |
| label を 1 つ宣言したら既定ラベルの notice (`!`) が並んだ | `labels` を書くと live の label 全体が比較の対象になる。残すものも宣言するか `data.labels` に並べる |
| 手で置いた secret の notice (`!`) が毎回出る | gh-manage が値を配らないもの (自分の token など) は `data.secrets` に並べると出なくなる |
| `rules` の diff の並びが live と違う | 判定は type で突き合わせるので並び順は差分にならない。表示では old 側を desired の順に並べ、desired に無い type を末尾に回す |
