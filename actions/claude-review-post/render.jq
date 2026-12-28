# verdict の JSON から、PR のレビューのコメント (Markdown) を描く。post.sh が jq -r -f で呼ぶ。
# 引数: $repo (owner/name), $pr, $sha (完全な head SHA), $run (run の URL), $marker, $limit (本文の文字数の上限),
#       $round (今回を含めたレビューの番号), $max_rounds, $label (起点のラベル)
#
# 要約・指摘・パスは PR の側が決められる文字列として扱う。

# Claude が認証情報に触れた場合に備え、GitHub と Anthropic の token の形をした文字列は伏せる
def redact:
  gsub("(gh[opsur]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-ant-[A-Za-z0-9_-]{20,})"; "[redacted]");
# 人が読む文。mention を通知させず、< の後に幅の無い空白を挟んで HTML のタグとコメントを開かせない
def esc: redact | gsub("@"; "@​") | gsub("<"; "<​");
def oneline: gsub("\r\n|\r|\n"; " ");
# code span の中身。backtick で code span を閉じさせない
def code: gsub("`"; "'") | esc;
# 表のセル。改行と | で表を崩させない (| は code span の中でも区切りになる)
def cell: oneline | gsub("\\|"; "\\|");
# 隠しブロックの JSON。値は token を伏せるだけにし、@ ` < > を \u で書いて JSON として元に戻せる形にする。
# > が無いので、HTML のコメントを閉じる --> と --!> を作れない
def data_text: tojson | gsub("@"; "\\u0040") | gsub("`"; "\\u0060") | gsub("<"; "\\u003c") | gsub(">"; "\\u003e");

def rank: {must: 0, should: 1, nit: 2}[.];
def badge($label; $value; $light; $dark):
  "<picture><source media=\"(prefers-color-scheme: dark)\" srcset=\"https://img.shields.io/badge/\($label)-\($value)-\($dark)?labelColor=3d444d\">"
  + "<img alt=\"\($label): \($value)\" src=\"https://img.shields.io/badge/\($label)-\($value)-\($light)\"></picture>";
# 色は、shields.io が背景の明るさで選ぶ文字色 (#333 か白) とのコントラスト比が 4.5 以上になるものにする
def count_badge($label; $count; $color):
  if $count == 0 then badge($label; $count; "d0d7de"; "6e7681") else badge($label; $count; $color; $color) end;

# 空・.・.. の segment と絶対パスは、リンクの先がリポジトリの外へ出うるのでリンクにしない。
# token の形の文字列を含む path も、URL に token を残さないようリンクにしない
def linkable:
  (startswith("/") | not) and (split("/") | all(. != "" and . != "." and . != "..")) and redact == .;
def location: .path + (if .line != null then ":\(.line)" else "" end);
def location_md:
  "`\(location | oneline | code)`" as $text
  | if .path | linkable then
      "[\($text)](https://github.com/\($repo)/blob/\($sha)/\(.path | split("/") | map(@uri) | join("/"))"
      + (if .line != null then "#L\(.line)" else "" end) + ")"
    else $text end;

# 人が読む部分。表と Suggestions は先頭の $n 件だけを出す
def human($findings; $n):
  ($findings | length) as $total
  | ([$findings[] | select(.severity == "must")] | length) as $must
  | ([$findings[] | select(.severity == "should")] | length) as $should
  | ([$findings[] | select(.severity == "nit")] | length) as $nit
  | (if .risk == "high" or $must > 0 or .review_error != "" then "CAUTION"
     elif $should > 0 then "WARNING"
     else "NOTE" end) as $alert
  | [ $marker,
      "### claude-review "
        + ([ (if .risk == "low" then badge("risk"; "low"; "7ee787"; "7ee787") else badge("risk"; "high"; "da3633"; "da3633") end),
             count_badge("must"; $must; "da3633"),
             count_badge("should"; $should; "ffc107"),
             count_badge("nit"; $nit; "80ccff") ] | join(" "))
        + " · [`\($sha[0:7])`](https://github.com/\($repo)/pull/\($pr)/commits/\($sha)) · [run](\($run))",
      "",
      "> [!\($alert)]",
      "> " + (if .review_error != "" then "レビューを得られなかった: \(.review_error)" else .summary end | oneline | esc),
      "",
      "#### Risk: \(.risk)",
      "",
      (.risk_reason | oneline | esc),
      "",
      (if (.paths | length) > 0 then
         "<details><summary>High-risk paths (\(.paths | length))</summary>",
         "",
         (.paths[] | "- `\(oneline | code)`"),
         "",
         "</details>",
         ""
       else empty end),
      "#### Findings",
      "",
      (if $total == 0 then "なし"
       else
         (if $n > 0 then
            "| Severity | Aspect | Location | Problem |",
            "| --- | --- | --- | --- |",
            ($findings[0:$n][]
              | "| \(if .severity == "must" then "**must**" else .severity end) | \(.aspect | esc | cell) "
                + "| \(location_md | cell) | \(.problem | esc | cell) |")
          else empty end),
         (if $n < $total then "", "本文の上限に収めるため、表と Suggestions から \($total - $n) 件を省いた。" else empty end),
         (if $n > 0 then
            "",
            "<details><summary>Suggestions (\($n))</summary>",
            "",
            ($findings[0:$n] | to_entries[]
              | "\(.key + 1). `\(.value | location | oneline | code)`: \(.value.suggestion | oneline | esc)"),
            "",
            "</details>"
          else empty end)
       end),
      "" ];

# 次にエージェントがすること。must か should が残り、回数が上限の前なら、直して起点のラベルを付け直させる
def agent_instruction($findings):
  if .review_error != "" then
    "レビューを得られなかった。ラベル \($label) を付け直さず、review_error の理由を報告する。"
  elif ([$findings[] | select(.severity == "must" or .severity == "should")] | length) == 0 then
    "回し直しは要らない。"
  elif $round == null then
    "レビューの回数を数えられなかった。ラベル \($label) を付け直さず、残った指摘の扱いを尋ねる。"
  elif $round < $max_rounds then
    "指摘を直して push したら、`gh pr edit \($pr) --add-label \($label)` をほかのコマンドとつながずに実行し、レビューを回し直す。"
  else
    "レビューの回数が上限 (\($max_rounds) 回) に達した。ラベル \($label) を付け直さず、残った指摘の扱いを尋ねる。"
  end;

# 人が読む部分、JSON を読まなくても分かるエージェント向けの隠しコメント、隠しブロックの順に並べる。
# 隠しコメントの文はこの action が作るが、ラベルの名前を含むので > を除いてコメントを閉じさせない
def body($findings; $n; $data):
  (human($findings; $n)
    + ["<!-- claude-review:agent \($data.agent_instruction | gsub(">"; "")) -->",
       "<!-- claude-review:data", ($data | data_text), "-->"])
  | join("\n");

def clip($n): if length > $n then .[0:$n] + "…" else . end;
# 最後の手段。文を切り詰め、高リスクパスを先頭の 50 件にする。人向けと JSON の両方に掛ける
def clipped:
  .summary |= clip(1000) | .risk_reason |= clip(1000) | .review_error |= clip(1000)
  | .paths |= (.[0:50] | map(clip(200)));

(.findings | sort_by(.severity | rank)
  | map({severity, aspect, path, line: (.line // null), problem, suggestion})) as $findings
| ($findings | length) as $total
| {version: 1, sha: $sha, risk, source, claude_risk, risk_reason: (.risk_reason | redact), summary: (.summary | redact),
   findings: ($findings | map(.path |= redact | .problem |= redact | .suggestion |= redact)),
   paths: (.paths | map(redact)), run: $run, review_error: (.review_error | redact), omitted_findings: 0,
   truncated: false, round: $round, max_rounds: $max_rounds, agent_instruction: agent_instruction($findings),
   # 費用は claude-review verdict が execution_file から取る。前のバージョンの verdict と error の verdict には無い
   cost_usd: ((.cost_usd | numbers) // null), num_turns: ((.num_turns | numbers) // null),
   duration_ms: ((.duration_ms | numbers) // null), model: ((.model | strings | redact) // null)} as $data
# 上限を超えるなら、表と Suggestions の行を減らす。それでも超えるなら、隠しブロックの指摘を重さの低い側から落とし、
# 最後に文を切り詰める。jq -r が足す末尾の改行の 1 文字を上限から引く
| first(
    (range($total; -1; -1) as $n | body($findings; $n; $data)),
    (range(1; $total + 1) as $k
      | body($findings; 0; $data | .findings = .findings[0:$total - $k] | .omitted_findings = $k))
    | select(length < $limit))
  // (clipped | body($findings; 0; $data | clipped | .findings = [] | .omitted_findings = $total | .truncated = true))
