# sweep.sh が集めた 1 本の PR の事実から、マージしてよいかを決める。
# 入力: {pull, statuses, reviews, check_runs, files, timeline, main_check_runs, pins_verified} (ページは平らにしてある)
#       pins_verified は、差分の全体が gh-manage の固定先の更新だけで、新しい commit が gh-manage の main に入っていれば true
# 引数: $base (マージ先のブランチ), $visual_paths (見た目が変わるパスの正規表現。改行区切り)
# 出力: {number, sha, action: "merge" | "hold" | "stop", reasons: [str]}。欠けた条件を全て reasons に並べる

def bot: .login == "github-actions[bot]";

def ci_passed:
  map(select(.name == "ci-status-check" and .app.id == 15368))
  | length > 0 and all(.[]; .status == "completed" and .conclusion == "success");

# 判定の行が 1 つに決まる本文だけを読む。本文には PR に由来する文も載る
def verdict:
  (.body | gsub("\r"; "") | split("\n")) as $lines
  | [$lines | to_entries[] | select(.value == "<!-- claude-review:data") | .key] as $at
  | if ($at | length) == 1 then ($lines[$at[0] + 1] | try fromjson catch null) else null end;

.pull as $pull
| $pull.head.sha as $sha
| ([.statuses[] | select(.context == "claude-review")] | first) as $status
| ([.reviews[] | select((.user | . != null and bot) and ((.body // "") | startswith("<!-- claude-review -->")))] | last) as $review
| (if $review == null then null else ($review | verdict) end) as $verdict
| ($status != null and $status.description == "risk: low (claude)" and ($status.creator | . != null and bot)) as $status_low
| ($review != null and $review.commit_id == $sha and ($verdict | type) == "object" and $verdict.version == 1
    and $verdict.sha == $sha and $verdict.risk == "low" and $verdict.source == "claude") as $review_low
| ($review_low and ($verdict.findings | type) == "array" and all($verdict.findings[]; .severity == "nit")
    and $verdict.omitted_findings == 0 and $verdict.truncated == false) as $settled
| ($review.submitted_at // "9999") as $judged_at
| any(.timeline[]; (.event == "base_ref_changed" or .event == "automatic_base_change_succeeded")
    and .created_at >= $judged_at) as $base_changed
| [.files[] | .filename, (.previous_filename // empty)] as $paths
| ($visual_paths | split("\n") | map(gsub("^\\s+|\\s+$"; "")) | map(select(. != ""))) as $patterns
# 該当するパスの有無に関わらず全てのパターンを評価し、壊れた正規表現は失敗にする
| ([$patterns[] as $pattern | $paths[] | test($pattern)] | any) as $visual
| any($pull.labels[]; .name == "hold") as $held
| any(.timeline[]; .event == "unlabeled" and .label.name == "hold" and .created_at > $judged_at) as $released
| ($visual and ($released | not)) as $unseen
| [ (if $pull.state != "open" or $pull.base.ref != $base then "開いていないか、マージ先が \($base) でない" else empty end),
    (if $pull.draft != false then "Draft" else empty end),
    (if $pull.mergeable == false then "マージ先と競合している" else empty end),
    (if $status_low then empty else "最新の commit の commit status が low でない" end),
    (if $review_low then empty else "最新の commit のレビューが low でない" end),
    (if $review_low and ($settled | not) then "must か should の指摘が残っている" else empty end),
    (if $base_changed then "判定の後にマージ先が変わった" else empty end),
    (if .check_runs | ci_passed then empty else "PR の CI が通っていない" end),
    (if .main_check_runs | ci_passed then empty else "\($base) の CI が通っていない" end),
    (if (.files | length) != $pull.changed_files then "変更ファイルの一覧を全て読めていない" else empty end),
    (if any($paths[]; startswith(".github/")) and .pins_verified != true
      then ".github/ に触れていて、gh-manage の固定先の更新だけではない" else empty end)
  ] as $blockers
| ($status_low and $review_low and ($base_changed | not)) as $low
| {
    number: $pull.number,
    sha: $sha,
    action: (if $low and $unseen and ($held | not) then "hold"
      elif ($blockers | length) == 0 and ($held | not) and ($unseen | not) then "merge"
      else "stop" end),
    reasons: ($blockers
      + (if $held then ["hold が付いている"]
         elif $unseen then ["見た目が変わる。判定の後に hold が外されていない"]
         else [] end))
  }
