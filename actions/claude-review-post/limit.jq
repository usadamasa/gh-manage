# 上限に達して Claude を呼ばなかったことの知らせ (Markdown) を描く。post.sh が jq -rn -f で呼ぶ。
# 引数: $repo (owner/name), $pr, $sha (完全な head SHA), $run (run の URL), $marker, $reason, $label (起点のラベル)
# 値はどれも action と呼び出し側の workflow が決めるもので、PR の側の文字列は入らない。
# 隠しコメントにはラベルの名前が入るので、> を除いてコメントを閉じさせない (render.jq と同じ)
[ $marker,
  "### claude-review · レビューなし · [`\($sha[0:7])`](https://github.com/\($repo)/pull/\($pr)/commits/\($sha)) · [run](\($run))",
  "",
  "> [!CAUTION]",
  "> \($reason)。この commit はレビューしていないので、risk は high にした。",
  "",
  "前のレビューの指摘はそのまま残してある。追加で 1 回だけ回すなら、人が [run](\($run)) の画面で「Re-run all jobs」を押す。",
  "",
  "<!-- claude-review:agent \("レビューの回数が上限に達した。ラベル \($label) を付け直さず、run も再実行せず、残った指摘の扱いを尋ねる。" | gsub(">"; "")) -->"
] | join("\n")
