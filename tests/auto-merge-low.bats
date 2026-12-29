#!/usr/bin/env bats
# actions/auto-merge-low/ の script のテスト。gh は fixtures/auto-merge-low-gh に差し替える。
# 条件を全て満たす PR を土台に、1 つだけ崩すとマージの対象から外れることを見る。

bats_require_minimum_version 1.5.0

ACTION_DIR="$(cd "$(dirname "$BATS_TEST_FILENAME")/../actions/auto-merge-low" && pwd)"
SHA=2222222222222222222222222222222222222222
OLD_SHA=1111111111111111111111111111111111111111

list_path='repos/owner/repo/pulls?state=open&base=main&per_page=100'
pull_path='repos/owner/repo/pulls/7'
statuses_path="repos/owner/repo/commits/$SHA/statuses?per_page=100"
checks_path="repos/owner/repo/commits/$SHA/check-runs?check_name=ci-status-check&filter=latest"
main_path='repos/owner/repo/commits/main/check-runs?check_name=ci-status-check&filter=latest'
reviews_path='repos/owner/repo/pulls/7/reviews?per_page=100'
files_path='repos/owner/repo/pulls/7/files?per_page=100'
timeline_path='repos/owner/repo/issues/7/timeline?per_page=100'
diff_path="repos/owner/repo/compare/$OLD_SHA...$SHA"
PIN_COMMIT=6b810bddc2746c17ecf372b0c15069bca4f7099d
pin_path="repos/usadamasa/gh-manage/compare/$PIN_COMMIT...main"

# sweep.sh が呼ぶ claude-review は、action が Release から取る代わりに、この commit の cmd/claude-review をビルドして渡す
setup_file() {
  CLAUDE_REVIEW_BIN="$BATS_FILE_TMPDIR/claude-review"
  (cd "$BATS_TEST_DIRNAME/.." && go build -o "$CLAUDE_REVIEW_BIN" ./cmd/claude-review)
  export CLAUDE_REVIEW_BIN
}

setup() {
  TEST_TMPDIR=$(mktemp -d "${TMPDIR:-/tmp}/auto-merge-low-test.XXXXXX")
  mkdir -p "$TEST_TMPDIR/bin" "$TEST_TMPDIR/stub"
  cp "$BATS_TEST_DIRNAME/fixtures/auto-merge-low-gh" "$TEST_TMPDIR/bin/gh"
  chmod +x "$TEST_TMPDIR/bin/gh"
  PATH="$TEST_TMPDIR/bin:$PATH"
  export PATH
  export GH_LOG="$TEST_TMPDIR/gh.log" GH_STUB_DIR="$TEST_TMPDIR/stub"
  : > "$GH_LOG"
  export GITHUB_OUTPUT="$TEST_TMPDIR/github_output" GITHUB_STEP_SUMMARY="$TEST_TMPDIR/summary.md"
  export WORK_DIR="$TEST_TMPDIR/work"
  export GH_TOKEN=read-token MODE=on REPO=owner/repo AUTHOR=owner BASE=main
  export VISUAL_PATHS='^gui/frontend/src/'
  unset GH_STUB_FAIL_MERGE
  eligible_pr
  main_ci success
}

teardown() {
  [ -n "$TEST_TMPDIR" ] && rm -rf "$TEST_TMPDIR"
}

stub_file() {
  printf '%s/%s.json' "$GH_STUB_DIR" "$(printf '%s' "$1" | tr -c 'A-Za-z0-9\n' '_')"
}

# API のパスに返す JSON を標準入力から書く
stub() {
  cat > "$(stub_file "$1")"
}

# 書いてある応答を jq の式で書き換える
edit() {
  local file
  file=$(stub_file "$1")
  jq "$2" "$file" > "$file.new"
  mv "$file.new" "$file"
}

# ci-status-check の応答。引数は conclusion で、空なら実行中
check_runs() {
  jq -n --arg conclusion "$1" '{check_runs: [{name: "ci-status-check", app: {id: 15368},
    status: (if $conclusion == "" then "in_progress" else "completed" end),
    conclusion: (if $conclusion == "" then null else $conclusion end)}]}'
}

main_ci() {
  check_runs "$1" | stub "$main_path"
}

# 自動レビューの応答。引数は sha、risk、source、findings の JSON。submitted_at は 2026-01-01T10:00:00Z
write_review() {
  local data
  data=$(jq -cn --arg sha "$1" --arg risk "$2" --arg source "$3" --argjson findings "$4" \
    '{version: 1, sha: $sha, risk: $risk, source: $source, findings: $findings, omitted_findings: 0, truncated: false}')
  printf '<!-- claude-review -->\n### claude-review\n<!-- claude-review:data\n%s\n-->\n' "$data" \
    | jq -Rs --arg sha "$1" '[[{user: {login: "github-actions[bot]", type: "Bot"}, commit_id: $sha,
        submitted_at: "2026-01-01T10:00:00Z", body: .}]]' | stub "$reviews_path"
}

# 条件を全て満たす PR (#7) の応答を作る
eligible_pr() {
  jq -n --arg sha "$SHA" --arg base_sha "$OLD_SHA" '{number: 7, state: "open", draft: false, mergeable: true,
    changed_files: 1, user: {login: "owner"}, labels: [{name: "risk: low"}],
    head: {sha: $sha, repo: {full_name: "owner/repo"}}, base: {ref: "main", sha: $base_sha}}' | stub "$pull_path"
  jq '[[.]]' "$(stub_file "$pull_path")" | stub "$list_path"
  jq -n '[{context: "claude-review", description: "risk: low (claude)", creator: {login: "github-actions[bot]"}}]' \
    | stub "$statuses_path"
  check_runs success | stub "$checks_path"
  write_review "$SHA" low claude '[{"severity": "nit"}]'
  jq -n '[[{filename: "docs/a.md"}]]' | stub "$files_path"
  jq -n '[[{event: "committed"}, {event: "ready_for_review", created_at: "2026-01-01T10:05:00Z"}]]' | stub "$timeline_path"
}

sweep() {
  : > "$GITHUB_OUTPUT"
  : > "$GITHUB_STEP_SUMMARY"
  run "$ACTION_DIR/sweep.sh"
}

assert_selected() {
  [ "$status" -eq 0 ]
  grep -qx "merge-number=7" "$GITHUB_OUTPUT"
  grep -qx "merge-sha=$SHA" "$GITHUB_OUTPUT"
}

# マージの対象が無く、引数の語が summary にあることを見る
assert_stopped() {
  [ "$status" -eq 0 ]
  grep -qx "merge-number=" "$GITHUB_OUTPUT"
  grep -qF -- "$1" "$GITHUB_STEP_SUMMARY"
}

assert_no_write() {
  if grep -- "--method" "$GH_LOG"; then
    return 1
  fi
}

@test "条件を全て満たす PR を、nit が残っていても選ぶ" {
  sweep
  assert_selected
  assert_no_write
}

@test "dry-run ではマージの対象を渡さず、マージするはずだったことを書く" {
  export MODE=dry-run
  sweep
  assert_stopped "マージする"
}

@test "on でも dry-run でもない値では、API を呼ばずに終わる" {
  local mode
  for mode in '' off ON true; do
    export MODE=$mode
    sweep
    [ "$status" -eq 0 ]
    grep -qx "merge-number=" "$GITHUB_OUTPUT"
    [ ! -s "$GH_LOG" ]
  done
}

@test "ほかの作者、fork、head のリポジトリが消えた PR は選ばない" {
  local filter
  for filter in '.[0][0].user.login = "usadamasa-tagpr[bot]"' '.[0][0].head.repo.full_name = "other/repo"' \
    '.[0][0].head.repo = null'; do
    eligible_pr
    edit "$list_path" "$filter"
    sweep
    [ "$status" -eq 0 ]
    grep -qx "merge-number=" "$GITHUB_OUTPUT"
  done
}

@test "Draft の PR と、競合している PR は選ばない" {
  edit "$pull_path" '.draft = true'
  sweep
  assert_stopped "Draft"
  eligible_pr
  edit "$pull_path" '.mergeable = false'
  sweep
  assert_stopped "競合"
}

@test "判定の commit status が無い、high、上限、bot 以外が書いたもののときは選ばない" {
  local filter
  for filter in '[]' '.[0].description = "risk: high (claude)"' '.[0].description = "risk: high (limit)"' \
    '.[0].creator.login = "owner"' '.[0].context = "other"'; do
    eligible_pr
    edit "$statuses_path" "$filter"
    sweep
    assert_stopped "commit status"
  done
}

@test "古い low の status の上に新しい high があれば選ばない" {
  edit "$statuses_path" '[(.[0] | .description = "risk: high (limit)")] + .'
  sweep
  assert_stopped "commit status"
}

@test "レビューが、前の commit のもの、bot 以外が書いたもの、判定の行が 2 つあるものなら選ばない" {
  local filter
  write_review "$OLD_SHA" low claude '[]'
  sweep
  assert_stopped "レビュー"
  for filter in '.[0][0].user = {login: "owner", type: "User"}' '.[0][0].body |= . + .' '.[0] = []'; do
    eligible_pr
    edit "$reviews_path" "$filter"
    sweep
    assert_stopped "レビュー"
  done
}

@test "最後のレビューが high なら、前の low があっても選ばない" {
  edit "$reviews_path" '.[0] += [.[0][0] | .body |= sub("\"risk\":\"low\""; "\"risk\":\"high\"")]'
  sweep
  assert_stopped "レビュー"
}

@test "must か should の指摘が残るか、省かれた指摘があれば選ばない" {
  local severity
  for severity in must should; do
    write_review "$SHA" low claude "[{\"severity\": \"$severity\"}]"
    sweep
    assert_stopped "指摘"
  done
  eligible_pr
  edit "$reviews_path" '.[0][0].body |= sub("\"omitted_findings\":0"; "\"omitted_findings\":2")'
  sweep
  assert_stopped "指摘"
}

@test "CI が失敗、実行中、未実行、別の App のものなら選ばない" {
  local filter
  for filter in '.check_runs[0].conclusion = "failure"' '.check_runs[0].conclusion = null' '.check_runs = []' \
    '.check_runs[0].app.id = 1'; do
    eligible_pr
    edit "$checks_path" "$filter"
    sweep
    assert_stopped "PR の CI"
  done
}

@test "main の CI が成功していなければ選ばない" {
  local conclusion
  for conclusion in failure cancelled ''; do
    main_ci "$conclusion"
    sweep
    assert_stopped "main の CI"
  done
}

@test ".github/ に触れる PR は、改名の元だけが当たるときも選ばない" {
  local filter
  for filter in '.[0][0].filename = ".github/workflows/ci.yaml"' '.[0][0].previous_filename = ".github/filters.yaml"'; do
    eligible_pr
    edit "$files_path" "$filter"
    sweep
    assert_stopped ".github/"
  done
}

# gh-manage の固定先だけを進める PR にする。差分の形の判定は Go のテストが見る。
# ここでは、sweep.sh が差分を取り、新しい commit が gh-manage の main に入っているかを確かめることを見る。引数は compare の status
pin_pr() {
  edit "$pull_path" '.changed_files = 2'
  jq -n '[[{filename: ".github/workflows/actions.lock"}, {filename: ".github/workflows/ci.yaml"}]]' | stub "$files_path"
  printf '%s\n' \
    'diff --git a/.github/workflows/actions.lock b/.github/workflows/actions.lock' \
    'index 01309ec..1dd77a4 100644' \
    '--- a/.github/workflows/actions.lock' \
    '+++ b/.github/workflows/actions.lock' \
    '@@ -58,7 +58,7 @@ dependencies:' \
    "-    'usadamasa/gh-manage@v1':" \
    "-        ref: 'v1'" \
    "-        commit: 'sha1-a1eaecb61497f618b5c27103d859b0a50e4c325a'" \
    "+    'usadamasa/gh-manage@v2':" \
    "+        ref: 'v2'" \
    "+        commit: 'sha1-$PIN_COMMIT'" \
    'diff --git a/.github/workflows/ci.yaml b/.github/workflows/ci.yaml' \
    'index e990917..1327090 100644' \
    '--- a/.github/workflows/ci.yaml' \
    '+++ b/.github/workflows/ci.yaml' \
    '@@ -37,7 +37,7 @@ jobs:' \
    '-        uses: usadamasa/gh-manage/actions/setup-nix@v1' \
    '+        uses: usadamasa/gh-manage/actions/setup-nix@v2' | stub "$diff_path"
  jq -n --arg status "$1" '{status: $status}' | stub "$pin_path"
}

@test ".github/ に触れない PR では、差分を取らない" {
  sweep
  assert_selected
  run ! grep -q 'compare' "$GH_LOG"
}

@test "gh-manage の固定先だけを進める PR は、commit が gh-manage の main に入っていれば選ぶ" {
  local pin_status
  for pin_status in ahead identical; do
    eligible_pr
    pin_pr "$pin_status"
    sweep
    assert_selected
    grep -qxF "read-token|api -H Accept: application/vnd.github.diff $diff_path" "$GH_LOG"
  done
}

@test "固定先の commit が gh-manage の main に入っていないか、確かめる API が失敗すれば選ばない" {
  local pin_status
  for pin_status in diverged behind; do
    eligible_pr
    pin_pr "$pin_status"
    sweep
    assert_stopped ".github/"
  done
  rm "$(stub_file "$pin_path")"
  sweep
  assert_stopped ".github/"
}

@test "固定先のほかの行も変える PR は、commit を確かめずに止める" {
  pin_pr ahead
  printf '%s\n' '@@ -50,1 +50,1 @@' '-    timeout-minutes: 10' '+    timeout-minutes: 99' >> "$(stub_file "$diff_path")"
  sweep
  assert_stopped ".github/"
  run ! grep -q 'gh-manage/compare' "$GH_LOG"
}

@test ".github/ に触れる PR の差分を取れなければ、失敗にせずその PR を止める" {
  pin_pr ahead
  rm "$(stub_file "$diff_path")"
  sweep
  assert_stopped ".github/"
}

@test "変更ファイルの一覧が欠けていれば選ばない" {
  edit "$pull_path" '.changed_files = 2'
  sweep
  assert_stopped "一覧"
}

@test "判定の後にマージ先が変わった PR は選ばず、判定の前なら選ぶ" {
  local event
  for event in base_ref_changed automatic_base_change_succeeded; do
    eligible_pr
    edit "$timeline_path" ".[0] += [{event: \"$event\", created_at: \"2026-01-01T11:00:00Z\"}]"
    sweep
    assert_stopped "マージ先"
    eligible_pr
    edit "$timeline_path" ".[0] += [{event: \"$event\", created_at: \"2026-01-01T09:00:00Z\"}]"
    sweep
    assert_selected
  done
}

@test "hold が付いた PR は、見た目が変わらなくても選ばない" {
  edit "$pull_path" '.labels += [{name: "hold"}]'
  sweep
  assert_stopped "hold"
  assert_no_write
}

@test "見た目が変わる low の PR には、CI の前でも Draft でも hold を付ける" {
  edit "$files_path" '.[0][0].filename = "gui/frontend/src/app.js"'
  edit "$pull_path" '.draft = true'
  edit "$checks_path" '.check_runs = []'
  sweep
  assert_stopped "hold"
  grep -qF -- "--method POST repos/owner/repo/issues/7/labels -f labels[]=hold" "$GH_LOG"
}

@test "dry-run では hold を付けない" {
  export MODE=dry-run
  edit "$files_path" '.[0][0].filename = "gui/frontend/src/app.js"'
  sweep
  assert_stopped "hold"
  assert_no_write
}

@test "見た目が変わっても、判定が low でない PR には hold を付けない" {
  edit "$files_path" '.[0][0].filename = "gui/frontend/src/app.js"'
  edit "$statuses_path" '.[0].description = "risk: high (claude)"'
  sweep
  assert_stopped "commit status"
  assert_no_write
}

@test "見た目が変わる PR は、判定の後に hold が外されていれば選ぶ" {
  edit "$files_path" '.[0][0].filename = "gui/frontend/src/app.js"'
  edit "$timeline_path" '.[0] += [{event: "unlabeled", label: {name: "hold"}, created_at: "2026-01-01T12:00:00Z"}]'
  sweep
  assert_selected
}

@test "判定より前の hold の取り外しと、ほかのラベルの取り外しは数えない" {
  edit "$files_path" '.[0][0].filename = "gui/frontend/src/app.js"'
  edit "$timeline_path" '.[0] += [{event: "unlabeled", label: {name: "hold"}, created_at: "2026-01-01T09:00:00Z"},
    {event: "unlabeled", label: {name: "claude-review"}, created_at: "2026-01-01T12:00:00Z"}]'
  sweep
  assert_stopped "hold"
}

@test "読み取りに失敗したら、マージの対象を渡さずに失敗する" {
  local path
  for path in "$list_path" "$pull_path" "$statuses_path" "$reviews_path" "$checks_path" "$files_path" "$timeline_path" \
    "$main_path"; do
    eligible_pr
    main_ci success
    rm "$(stub_file "$path")"
    sweep
    [ "$status" -ne 0 ]
    [ "$(grep -c "merge-number=7" "$GITHUB_OUTPUT")" -eq 0 ]
  done
}

@test "見た目のパスの正規表現が壊れていれば失敗する" {
  export VISUAL_PATHS='^gui/('
  sweep
  [ "$status" -ne 0 ]
  [ "$(grep -c "merge-number=7" "$GITHUB_OUTPUT")" -eq 0 ]
}

@test "対象が複数あれば、番号の小さい 1 本だけを選ぶ" {
  cp "$(stub_file "$reviews_path")" "$(stub_file "${reviews_path/7/9}")"
  cp "$(stub_file "$files_path")" "$(stub_file "${files_path/7/9}")"
  cp "$(stub_file "$timeline_path")" "$(stub_file "${timeline_path/7/9}")"
  jq '.number = 9' "$(stub_file "$pull_path")" | stub "${pull_path/7/9}"
  edit "$list_path" '.[0] |= [(.[0] | .number = 9)] + .'
  sweep
  assert_selected
  [ "$(grep -c '^merge-number=' "$GITHUB_OUTPUT")" -eq 1 ]
  grep -qF "次の回" "$GITHUB_STEP_SUMMARY"
}

merge() {
  export MERGE_NUMBER=7 MERGE_SHA=$SHA MERGE_TOKEN=app-token
  run "$ACTION_DIR/merge.sh"
}

@test "merge.sh は、確かめた SHA を付けて App のトークンでマージし、GH_TOKEN で auto-merged を付ける" {
  merge
  [ "$status" -eq 0 ]
  grep -qxF "app-token|api --method PUT repos/owner/repo/pulls/7/merge -f merge_method=merge -f sha=$SHA" "$GH_LOG"
  [ "$(tail -n 1 "$GH_LOG")" = "read-token|api --method POST repos/owner/repo/issues/7/labels -f labels[]=auto-merged" ]
}

@test "merge.sh は、選んだ後に hold・Draft・push・close・マージ先の変更があればマージしない" {
  local filter
  for filter in '.labels += [{name: "hold"}]' '.draft = true' ".head.sha = \"$OLD_SHA\"" '.state = "closed"' \
    '.base.ref = "other"'; do
    eligible_pr
    edit "$pull_path" "$filter"
    merge
    [ "$status" -eq 0 ]
    assert_no_write
  done
}

@test "merge.sh は、マージを拒まれたら auto-merged を付けずに失敗する" {
  export GH_STUB_FAIL_MERGE=1
  merge
  [ "$status" -ne 0 ]
  [ "$(grep -c "auto-merged" "$GH_LOG")" -eq 0 ]
}
