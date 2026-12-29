#!/usr/bin/env bats
# actions/claude-review/ と actions/claude-review-post/ の script のテスト。gh は fixtures/claude-review-gh に差し替える。
# レビューの指摘は Claude が出し、リスクは fail-closed で決める: 検証を通った Claude の low だけが low になり、
# 自己変更パス (claude-review 自身の判定を決めるファイル)・取得の失敗・schema 違反は全て high になることを見る。

bats_require_minimum_version 1.5.0

REVIEW_DIR="$(cd "$(dirname "$BATS_TEST_FILENAME")/../actions/claude-review" && pwd)"
POST_DIR="$(cd "$(dirname "$BATS_TEST_FILENAME")/../actions/claude-review-post" && pwd)"

# prepare.sh とテストが呼ぶ claude-review は、action が Release から取る代わりに、この commit の cmd/claude-review をビルドして渡す
setup_file() {
  CLAUDE_REVIEW_BIN="$BATS_FILE_TMPDIR/claude-review"
  (cd "$BATS_TEST_DIRNAME/.." && go build -o "$CLAUDE_REVIEW_BIN" ./cmd/claude-review)
  export CLAUDE_REVIEW_BIN
}

setup() {
  TEST_TMPDIR=$(mktemp -d "${TMPDIR:-/tmp}/claude-review-test.XXXXXX")
  mkdir -p "$TEST_TMPDIR/bin" "$TEST_TMPDIR/work"
  cp "$BATS_TEST_DIRNAME/fixtures/claude-review-gh" "$TEST_TMPDIR/bin/gh"
  chmod +x "$TEST_TMPDIR/bin/gh"
  PATH="$TEST_TMPDIR/bin:$PATH"
  export PATH
  export GH_LOG="$TEST_TMPDIR/gh.log"
  : > "$GH_LOG"
  export GITHUB_OUTPUT="$TEST_TMPDIR/github_output"
  : > "$GITHUB_OUTPUT"
  export WORK_DIR="$TEST_TMPDIR/work"
  export REPO=owner/repo
  export BASE_SHA=1111111111111111111111111111111111111111
  export HEAD_SHA=2222222222222222222222222222222222222222
  export HAS_CLAUDE_TOKEN=true
  export TRIGGER_LABEL=claude-review
  export PR_NUMBER=7 RUN_URL=https://example.invalid/run
  export FORCED_PATHS='' HIGH_RISK_PATHS='' SKIP_REASON='' CLAUDE_OUTCOME='success' STRUCTURED_OUTPUT=''
  unset GH_STUB_COMPARE GH_STUB_DIFF GH_STUB_FAIL_WRITE GH_STUB_REVIEWS GH_STUB_FAIL_MINIMIZE GH_STUB_FAIL_REVIEWS \
    GH_STUB_LABEL_MISSING GH_STUB_FAIL_ADD_LABEL GH_STUB_PR_LABELS GH_STUB_FAIL_REMOVE_RISK_LABEL \
    EXTRA_HIGH_RISK_PATHS REVIEW_INSTRUCTIONS MAX_ROUNDS MAX_BODY_CHARS EXECUTION_FILE \
    GH_STUB_REST_REVIEWS LIMIT_REASON RUN_ATTEMPT GH_STUB_PIN_STATUS
}

# PR に今付いているラベル (issues API の応答) を作る。引数はラベルの名前
write_pr_labels() {
  jq -n '$ARGS.positional | map({name: .})' --args "$@" > "$TEST_TMPDIR/pr-labels.json"
  export GH_STUB_PR_LABELS="$TEST_TMPDIR/pr-labels.json"
}

# GraphQL の reviews の応答を作る。引数は "id:viewerDidAuthor:isMinimized:body の先頭"
write_reviews() {
  local spec rest id author minimized body
  for spec in "$@"; do
    id=${spec%%:*}
    rest=${spec#*:}
    author=${rest%%:*}
    rest=${rest#*:}
    minimized=${rest%%:*}
    body=${rest#*:}
    jq -n --arg id "$id" --argjson author "$author" --argjson minimized "$minimized" --arg body "$body" \
      '{id: $id, viewerDidAuthor: $author, isMinimized: $minimized, body: $body}'
  done | jq -s '{data: {repository: {pullRequest: {reviews: {nodes: .}}}}}' > "$TEST_TMPDIR/reviews.json"
  export GH_STUB_REVIEWS="$TEST_TMPDIR/reviews.json"
}

# GH_LOG で、パターンに当たる最初の行の番号
log_line() {
  grep -n -- "$1" "$GH_LOG" | head -n 1 | cut -d: -f1
}

teardown() {
  [ -n "$TEST_TMPDIR" ] && rm -rf "$TEST_TMPDIR"
}

# GITHUB_OUTPUT から 1 つの値を取り出す (name=value と name<<DELIM の両方の形を読む)
output_value() {
  awk -v name="$1" '
    delim != "" { if ($0 == delim) { exit } ; print; next }
    index($0, name "=") == 1 { print substr($0, length(name) + 2); exit }
    index($0, name "<<") == 1 { delim = substr($0, length(name) + 3) }
  ' "$GITHUB_OUTPUT"
}

# compare API の応答を作る。引数は "filename" か "filename:previous_filename"
write_compare() {
  local spec
  for spec in "$@"; do
    if [[ "$spec" == *:* ]]; then
      jq -n --arg f "${spec%%:*}" --arg p "${spec#*:}" '{filename: $f, previous_filename: $p}'
    else
      jq -n --arg f "$spec" '{filename: $f}'
    fi
  done | jq -s '{files: .}' > "$TEST_TMPDIR/compare.json"
  export GH_STUB_COMPARE="$TEST_TMPDIR/compare.json"
}

write_diff() {
  printf '%s\n' "$1" > "$TEST_TMPDIR/pr.diff"
  export GH_STUB_DIFF="$TEST_TMPDIR/pr.diff"
}

# schema に合うレビュー。引数は risk
review_json() {
  jq -cn --arg risk "$1" '{
    summary: "README の誤字を直す変更",
    findings: [{aspect: "documentation", severity: "nit", path: "README.md", line: 3,
                problem: "誤字が残る", suggestion: "表記を直す"}],
    risk: $risk,
    risk_reason: "文書だけの変更"
  }'
}

# ---- fetch-bin.sh ----
# 高リスクパスの照合 (claude-review match-paths) は Go のテスト (internal/claudereview, cmd/claude-review) が見る。

# fetch-bin.sh を、中身 "$1" の sha256 を固定した binary.txt と並べて置く。curl は FETCH_SERVED の中身を返し、
# uname は FETCH_OS と FETCH_MACHINE を返す
setup_fetch_bin() {
  mkdir -p "$TEST_TMPDIR/action"
  cp "$REVIEW_DIR/fetch-bin.sh" "$TEST_TMPDIR/action/fetch-bin.sh"
  local sha256
  sha256=$(printf '%s' "$1" | sha256sum | cut -d' ' -f1)
  printf '# test\nversion v2026.0102.3\nlinux-amd64 %s\nlinux-arm64 %s\n' "$sha256" "$sha256" > "$TEST_TMPDIR/action/binary.txt"
  cat > "$TEST_TMPDIR/bin/curl" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_LOG"
[ -z "${FETCH_FAIL:-}" ] || exit 22
while [ "$#" -gt 0 ]; do
  if [ "$1" = --output ]; then printf '%s' "$FETCH_SERVED" > "$2"; fi
  shift
done
STUB
  cat > "$TEST_TMPDIR/bin/uname" <<'STUB'
#!/usr/bin/env bash
case "$1" in
  -s) printf '%s\n' "${FETCH_OS:-Linux}" ;;
  -m) printf '%s\n' "${FETCH_MACHINE:-x86_64}" ;;
esac
STUB
  chmod +x "$TEST_TMPDIR/bin/curl" "$TEST_TMPDIR/bin/uname"
  export FETCH_SERVED=$1
  unset FETCH_FAIL FETCH_OS FETCH_MACHINE
}

@test "fetch-bin: 固定した版のバイナリを Release から取り、sha256 が合えば実行できる形で置いて bin に出す" {
  setup_fetch_bin 'binary-body'
  FETCH_MACHINE=aarch64 run "$TEST_TMPDIR/action/fetch-bin.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value bin)" = "$WORK_DIR/bin/claude-review" ]
  [ -x "$WORK_DIR/bin/claude-review" ]
  [ "$(cat "$WORK_DIR/bin/claude-review")" = 'binary-body' ]
  grep -q -- 'https://github.com/usadamasa/gh-manage/releases/download/v2026.0102.3/claude-review-linux-arm64$' "$GH_LOG"
}

@test "fetch-bin: sha256 が合わない物は置かず、bin を出さずに exit 非 0" {
  setup_fetch_bin 'binary-body'
  FETCH_SERVED='tampered-body' run "$TEST_TMPDIR/action/fetch-bin.sh"

  [ "$status" -ne 0 ]
  [[ "$output" == *'sha256'* ]]
  [ -z "$(output_value bin)" ]
  [ -z "$(ls -A "$WORK_DIR/bin")" ]
}

@test "fetch-bin: 取得が失敗したら、前に置いた物も残さずに exit 非 0" {
  setup_fetch_bin 'binary-body'
  mkdir -p "$WORK_DIR/bin"
  printf 'stale' > "$WORK_DIR/bin/claude-review"
  FETCH_FAIL=1 run "$TEST_TMPDIR/action/fetch-bin.sh"

  [ "$status" -ne 0 ]
  [ -z "$(output_value bin)" ]
  [ -z "$(ls -A "$WORK_DIR/bin")" ]
}

@test "fetch-bin: バイナリの無い OS・CPU と、版や sha256 の形が違う binary.txt では、何も取らずに exit 非 0" {
  setup_fetch_bin 'binary-body'
  FETCH_OS=Darwin run "$TEST_TMPDIR/action/fetch-bin.sh"
  [ "$status" -ne 0 ]
  FETCH_MACHINE=riscv64 run "$TEST_TMPDIR/action/fetch-bin.sh"
  [ "$status" -ne 0 ]

  printf 'version main\nlinux-amd64 %064d\n' 0 > "$TEST_TMPDIR/action/binary.txt"
  run "$TEST_TMPDIR/action/fetch-bin.sh"
  [ "$status" -ne 0 ]
  printf 'version v2026.0102.3\nlinux-amd64 abc\n' > "$TEST_TMPDIR/action/binary.txt"
  run "$TEST_TMPDIR/action/fetch-bin.sh"
  [ "$status" -ne 0 ]

  [ ! -s "$GH_LOG" ]
}

# ---- prepare.sh ----
# 高リスクパスの照合、Claude を呼ぶかの判断、prompt の組み立て (claude-review prepare) は
# Go のテスト (internal/claudereview, cmd/claude-review) が見る。ここでは compare API の読み方と、コマンドとのつなぎを見る。

# GH_TOKEN か GITHUB_TOKEN が見えたら失敗し、見えなければ本物のコマンドを動かす claude-review を置き、CLAUDE_REVIEW_BIN に入れる
use_token_checking_bin() {
  cat > "$TEST_TMPDIR/bin/claude-review-env" <<'EOF_STUB'
#!/usr/bin/env bash
if [ -n "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
  echo "token is visible to the command" >&2
  exit 1
fi
exec "$REAL_CLAUDE_REVIEW_BIN" "$@"
EOF_STUB
  chmod +x "$TEST_TMPDIR/bin/claude-review-env"
  export REAL_CLAUDE_REVIEW_BIN="$CLAUDE_REVIEW_BIN" GH_TOKEN=secret-token GITHUB_TOKEN=secret-token
  export CLAUDE_REVIEW_BIN="$TEST_TMPDIR/bin/claude-review-env"
}

@test "prepare: コマンドには token を見せない" {
  use_token_checking_bin
  write_compare README.md
  write_diff 'diff --git a/README.md b/README.md'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
}

# prompt の <high-risk-paths-乱数> 要素の中身
prompt_paths() {
  output_value prompt | awk '
    /^<high-risk-paths-[0-9a-f]+>$/ { inside = 1; next }
    /^<\/high-risk-paths-[0-9a-f]+>$/ { inside = 0 }
    inside { print }
  '
}

@test "prepare: 高リスクパスに触れても固定せず、当たったパスを prompt と high-risk-paths に出す" {
  write_compare README.md .github/workflows/validate.yml
  write_diff 'diff --git a/README.md b/README.md
+hello'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
  [ "$(output_value high-risk-paths)" = .github/workflows/validate.yml ]
  [ -z "$(output_value forced-paths)" ]
  [ "$(prompt_paths)" = .github/workflows/validate.yml ]
  [[ "$(output_value prompt)" == *"+hello"* ]]
}

@test "prepare: EXTRA_HIGH_RISK_PATHS が正規表現として壊れていれば exit 非 0 (照合を飛ばして low 側へ通さない)" {
  export EXTRA_HIGH_RISK_PATHS='^plugins/('
  write_compare README.md
  write_diff 'diff --git a/README.md b/README.md'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -ne 0 ]
  run grep -q '^call-claude=true' "$GITHUB_OUTPUT"
  [ "$status" -ne 0 ]
}

@test "prepare: compare API を base と head の SHA で呼ぶ" {
  write_compare README.md
  write_diff 'diff --git a/README.md b/README.md'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  grep -q "repos/owner/repo/compare/$BASE_SHA...$HEAD_SHA" "$GH_LOG"
}

@test "prepare: 差分を埋めた prompt と、レビューの schema を出して Claude を呼ぶ" {
  write_compare README.md
  write_diff 'diff --git a/README.md b/README.md
+hello'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
  [ -z "$(output_value skip-reason)" ]
  [ -z "$(output_value high-risk-paths)" ]
  [[ "$(output_value prompt)" == *"+hello"* ]]
  output_value schema | jq -e '.properties.risk.enum == ["low","high"]
    and .properties.findings.items.properties.aspect.enum
      == ["correctness","design","readability","testing","security","documentation"]
    and (.required | index("summary") != null)'
}

@test "prepare: compare API が失敗したら Claude を呼ばず、理由を出す" {
  write_diff 'diff'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = false ]
  [[ "$(output_value skip-reason)" == *'ファイル一覧'* ]]
  run grep -q 'application/vnd.github.diff' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "prepare: 変更ファイルが上限に達したら一覧が切れうるので Claude を呼ばない" {
  export MAX_FILES=3
  write_compare a.md b.md c.md flake.lock
  write_diff 'diff'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = false ]
  [[ "$(output_value skip-reason)" == *'4 件'*'上限 3 件'* ]]
  # 当たったパスは出す。差分の本文は取りに行かない
  [ "$(output_value high-risk-paths)" = flake.lock ]
  run grep -q 'application/vnd.github.diff' "$GH_LOG"
  [ "$status" -ne 0 ]
}

# 引数の bytes ちょうどの差分を作る。行の長さは 60 bytes
write_sized_diff() {
  local -r bytes=$1 line=$2
  yes "$line" | head -c "$bytes" > "$TEST_TMPDIR/pr.diff"
  export GH_STUB_DIFF="$TEST_TMPDIR/pr.diff"
}

@test "prepare: 110,000 bytes の差分で Claude を呼び、prompt を JSON にした値を環境変数 1 つで渡せる" {
  write_compare README.md
  write_sized_diff 110000 '+aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa'
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
  output_value prompt > "$TEST_TMPDIR/prompt.txt"
  # claude-code-action は全ての input を JSON にした ALL_INPUTS も環境変数で渡す
  env "ALL_INPUTS=$(jq -Rs '{prompt: .}' "$TEST_TMPDIR/prompt.txt")" true
}

@test "prepare: 差分の取得が失敗したら Claude を呼ばない" {
  write_compare README.md
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = false ]
  [[ "$(output_value skip-reason)" == *'差分の本文'* ]]
}

# gh-manage の固定先だけを進める差分 (claude-review の workflow の uses: と actions.lock)。差分の形の判定は Go のテストが見る。
# ここでは、新しい commit が gh-manage の main に入っているかを prepare.sh が確かめることを見る
readonly PIN_COMMIT=6b810bddc2746c17ecf372b0c15069bca4f7099d
write_pin_diff() {
  write_compare .github/workflows/actions.lock .github/workflows/claude-review.yaml
  write_diff "diff --git a/.github/workflows/actions.lock b/.github/workflows/actions.lock
index 01309ec..1dd77a4 100644
--- a/.github/workflows/actions.lock
+++ b/.github/workflows/actions.lock
@@ -58,7 +58,7 @@ dependencies:
-    'usadamasa/gh-manage@v1':
-        ref: 'v1'
-        commit: 'sha1-a1eaecb61497f618b5c27103d859b0a50e4c325a'
+    'usadamasa/gh-manage@v2':
+        ref: 'v2'
+        commit: 'sha1-$PIN_COMMIT'
diff --git a/.github/workflows/claude-review.yaml b/.github/workflows/claude-review.yaml
index e990917..1327090 100644
--- a/.github/workflows/claude-review.yaml
+++ b/.github/workflows/claude-review.yaml
@@ -37,7 +37,7 @@ jobs:
-        uses: usadamasa/gh-manage/actions/claude-review@v1
+        uses: usadamasa/gh-manage/actions/claude-review@v2"
}

@test "prepare: gh-manage の固定先だけの差分で、commit が main に入っていれば、自己変更パスで固定せず prompt に節を足す" {
  for status_value in ahead identical; do
    : > "$GITHUB_OUTPUT"
    : > "$GH_LOG"
    write_pin_diff
    export GH_STUB_PIN_STATUS=$status_value
    run "$REVIEW_DIR/prepare.sh"

    [ "$status" -eq 0 ]
    [ "$(output_value call-claude)" = true ]
    [ -z "$(output_value forced-paths)" ]
    [[ "$(output_value high-risk-paths)" == *'.github/workflows/claude-review.yaml'* ]]
    output_value prompt | grep -qx '## gh-manage の固定先の更新'
    grep -qxF "api repos/usadamasa/gh-manage/compare/$PIN_COMMIT...main --jq .status" "$GH_LOG"
  done
}

@test "prepare: 固定先の commit が gh-manage の main に入っていなければ、自己変更パスで固定する" {
  for status_value in diverged behind; do
    : > "$GITHUB_OUTPUT"
    write_pin_diff
    export GH_STUB_PIN_STATUS=$status_value
    run "$REVIEW_DIR/prepare.sh"

    [ "$status" -eq 0 ]
    [ "$(output_value call-claude)" = true ]
    [ "$(output_value forced-paths)" = .github/workflows/claude-review.yaml ]
    [[ "$(output_value prompt)" != *'## gh-manage の固定先の更新'* ]]
  done
}

@test "prepare: 固定先の commit を確かめる API が失敗したら、自己変更パスで固定する" {
  write_pin_diff
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value forced-paths)" = .github/workflows/claude-review.yaml ]
}

@test "prepare: 固定先だけの差分でなければ、commit を確かめる API を呼ばない" {
  write_compare .github/workflows/claude-review.yaml
  write_diff 'diff --git a/.github/workflows/claude-review.yaml b/.github/workflows/claude-review.yaml
index e990917..1327090 100644
--- a/.github/workflows/claude-review.yaml
+++ b/.github/workflows/claude-review.yaml
@@ -37,7 +37,7 @@ jobs:
-          max-rounds: 3
+          max-rounds: 9'
  export GH_STUB_PIN_STATUS=ahead
  run "$REVIEW_DIR/prepare.sh"

  [ "$status" -eq 0 ]
  [ "$(output_value forced-paths)" = .github/workflows/claude-review.yaml ]
  run ! grep -q 'gh-manage/compare' "$GH_LOG"
}

# 判定の組み立て (claude-review verdict) は Go のテスト (internal/claudereview, cmd/claude-review) が見る。

# ---- post.sh ----
# 本文の描画、verdict の形の検査、round の数え、隠すレビューの選び出し (claude-review comment) は
# Go のテスト (internal/claudereview, cmd/claude-review) が見る。ここでは GitHub への読み書きと、コマンドとのつなぎを見る。

post_verdict() {
  jq -cn --argjson review "$(review_json "$1")" --arg source "$2" '{
    risk: $review.risk, source: $source, risk_reason: $review.risk_reason, claude_risk: $review.risk,
    summary: $review.summary, findings: $review.findings, paths: [], review_error: ""
  }'
}

# テストが VERDICT に置いた判定を、action.yml と同じくファイルに書いてから post.sh を動かす。
# post.sh には VERDICT の環境変数を見せない (Linux は環境変数 1 つを 128 KiB までに限る)
run_post() {
  printf '%s' "${VERDICT-}" > "$TEST_TMPDIR/verdict.json"
  run env -u VERDICT VERDICT_FILE="$TEST_TMPDIR/verdict.json" "$POST_DIR/post.sh"
}

# review.md で、パターンに当たる最初の行の番号
md_line() {
  grep -n -- "$1" "$WORK_DIR/review.md" | head -n 1 | cut -d: -f1
}

# review.md の隠しブロックの JSON (開きの行の次の 1 行)
data_json() {
  awk '$0 == "<!-- claude-review:data" { getline; print; exit }' "$WORK_DIR/review.md"
}

# エージェント向けの隠しコメントの文
agent_comment() {
  sed -n 's/^<!-- claude-review:agent \(.*\) -->$/\1/p' "$WORK_DIR/review.md"
}

# 重さと観点を変えた指摘。引数は severity
finding_json() {
  jq -cn --arg severity "$1" '{aspect: "correctness", severity: $severity, path: "src/\($severity).go", line: 10,
    problem: "\($severity) の問題", suggestion: "\($severity) の直し方"}'
}

@test "post: head SHA に COMMENT のレビューと claude-review の status を書く" {
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q "repos/owner/repo/pulls/7/reviews" "$GH_LOG"
  grep -q "event=COMMENT" "$GH_LOG"
  grep -q "commit_id=$HEAD_SHA" "$GH_LOG"
  grep -q "repos/owner/repo/statuses/$HEAD_SHA" "$GH_LOG"
  grep -q "context=claude-review" "$GH_LOG"
  grep -q "$HEAD_SHA" "$WORK_DIR/review.md"
  run grep -Eq "event=(APPROVE|REQUEST_CHANGES)" "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: コメントはマーカー、見出し、要約、Risk、Findings、Suggestions、隠しブロックの順に並ぶ" {
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  md="$WORK_DIR/review.md"
  [ "$(head -n 1 "$md")" = '<!-- claude-review -->' ]
  [[ "$(sed -n 2p "$md")" == '### claude-review '* ]]
  alert_line=$(md_line '^> \[!')
  summary_line=$(md_line '^> README の誤字を直す変更$')
  risk_line=$(md_line '^#### Risk: low$')
  reason_line=$(md_line '^文書だけの変更$')
  findings_line=$(md_line '^#### Findings$')
  suggestions_line=$(md_line '^<details><summary>Suggestions (1)</summary>$')
  data_line=$(md_line '^<!-- claude-review:data$')
  [ "$alert_line" -lt "$summary_line" ]
  [ "$summary_line" -lt "$risk_line" ]
  [ "$risk_line" -lt "$reason_line" ]
  [ "$reason_line" -lt "$findings_line" ]
  [ "$findings_line" -lt "$suggestions_line" ]
  [ "$suggestions_line" -lt "$data_line" ]
  [ "$(tail -n 1 "$md")" = '-->' ]
}

@test "post: コマンドには token を見せない" {
  cat > "$TEST_TMPDIR/bin/claude-review-env" <<'EOF_STUB'
#!/usr/bin/env bash
if [ -n "${GH_TOKEN:-}${GITHUB_TOKEN:-}" ]; then
  echo "token is visible to the command" >&2
  exit 1
fi
exec "$REAL_CLAUDE_REVIEW_BIN" "$@"
EOF_STUB
  chmod +x "$TEST_TMPDIR/bin/claude-review-env"
  export REAL_CLAUDE_REVIEW_BIN="$CLAUDE_REVIEW_BIN" GH_TOKEN=secret-token GITHUB_TOKEN=secret-token
  export CLAUDE_REVIEW_BIN="$TEST_TMPDIR/bin/claude-review-env" VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q "description=risk: low (claude)" "$GH_LOG"
}

@test "post: コマンドが失敗したら、何も書かずに exit 非 0" {
  printf '#!/usr/bin/env bash\nexit 1\n' > "$TEST_TMPDIR/bin/claude-review-fail"
  chmod +x "$TEST_TMPDIR/bin/claude-review-fail"
  export CLAUDE_REVIEW_BIN="$TEST_TMPDIR/bin/claude-review-fail" VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -ne 0 ]
  run grep -Eq 'pulls/7/reviews|statuses/|labels' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: コマンドを取れなかったら、回数に入らない決まった文の error の high を書き、ラベルを付け外しして、最後に exit 非 0" {
  local bin
  write_reviews 'R1:true:false:<!-- claude-review -->old'
  write_pr_labels 'risk: low' claude-review
  for bin in '' "$TEST_TMPDIR/missing"; do
    : > "$GH_LOG"
    export CLAUDE_REVIEW_BIN="$bin" VERDICT="$(post_verdict low claude)" TRIGGER_LABEL='re>view'
    run_post

    [ "$status" -ne 0 ]
    [[ "$output" == *'the claude-review command is not available'* ]]
    grep -q "event=COMMENT" "$GH_LOG"
    grep -q "description=risk: high (error)" "$GH_LOG"
    grep -q -- "--method POST repos/owner/repo/issues/7/labels -f labels\[\]=risk: high" "$GH_LOG"
    grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/risk%3A%20low" "$GH_LOG"
    grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/re%3Eview$" "$GH_LOG"
    # 前のレビューは隠さない (指摘を残す)
    run grep -q minimizeComment "$GH_LOG"
    [ "$status" -ne 0 ]
    # レビューのマーカーで始めない (レビューの回数に数えさせない)。上限の知らせと同じマーカーなので、次のレビューが隠す
    [ "$(head -n 1 "$WORK_DIR/review.md")" = '<!-- claude-review:limit -->' ]
    grep -qx '> \[!CAUTION\]' "$WORK_DIR/review.md"
    grep -q "commits/$HEAD_SHA" "$WORK_DIR/review.md"
    [ "$(agent_comment)" = 'レビューを得られなかった。ラベル review を付け直さず、run の失敗を報告する。' ]
    # low の verdict の中身は書かない
    run grep -q 'README' "$WORK_DIR/review.md"
    [ "$status" -ne 0 ]
  done
}

@test "post: 判定を書いた後に起点のラベルを外す" {
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  [ "$(log_line 'pulls/7/reviews')" -lt "$(log_line 'DELETE repos/owner/repo/issues/7/labels/claude-review$')" ]
  [ "$(log_line "statuses/$HEAD_SHA")" -lt "$(log_line 'DELETE repos/owner/repo/issues/7/labels/claude-review$')" ]
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/claude-review" "$GH_LOG"
}

@test "post: 書いた後に、claude-review が前に書いたレビューだけを OUTDATED で隠す" {
  write_reviews 'R_old:true:false:<!-- claude-review -->old' 'R_hidden:true:true:<!-- claude-review -->older' \
    'R_human:false:false:<!-- claude-review -->copied' 'R_other:true:false:another bot review' \
    'R_new:true:false:<!-- claude-review -->new'
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  [ "$(grep -c minimizeComment "$GH_LOG")" -eq 1 ]
  grep minimizeComment "$GH_LOG" | grep -q 'id=R_old'
  grep minimizeComment "$GH_LOG" | grep -q 'OUTDATED'
  [ "$(log_line 'pulls/7/reviews')" -lt "$(log_line minimizeComment)" ]
}

@test "post: 前のレビューを隠せなければ exit 非 0" {
  write_reviews 'R_old:true:false:<!-- claude-review -->old'
  export GH_STUB_FAIL_MINIMIZE=1 VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -ne 0 ]
}

@test "post: low ならレビューを書いた後に risk: low ラベルを付け、claude-reviewed は付けない" {
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "--method POST repos/owner/repo/issues/7/labels -f labels\[\]=risk: low$" "$GH_LOG"
  [ "$(log_line 'pulls/7/reviews')" -lt "$(log_line 'labels\[\]=risk: low')" ]
  run grep -Eq 'claude-reviewed|labels\[\]=risk: high' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: high なら risk: high ラベルを付ける" {
  export VERDICT="$(post_verdict high claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "--method POST repos/owner/repo/issues/7/labels -f labels\[\]=risk: high$" "$GH_LOG"
  run grep -q 'labels\[\]=risk: low' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: verdict が空 (error) なら risk: high ラベルを付ける" {
  export VERDICT=''
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "labels\[\]=risk: high$" "$GH_LOG"
}

@test "post: 付けていた反対側の risk ラベルを外す" {
  write_pr_labels claude-review 'risk: low'
  export VERDICT="$(post_verdict high claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/risk%3A%20low$" "$GH_LOG"
  run grep -q 'DELETE repos/owner/repo/issues/7/labels/risk%3A%20high' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: 反対側の risk ラベルが付いていなければ外しに行かない" {
  write_pr_labels claude-review
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  run grep -q 'DELETE repos/owner/repo/issues/7/labels/risk' "$GH_LOG"
  [ "$status" -ne 0 ]
}

@test "post: risk ラベルがリポジトリに無ければ付けずに成功し、反対側と起点のラベルは外す" {
  write_pr_labels claude-review 'risk: high'
  export GH_STUB_LABEL_MISSING=1 VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  run grep -q 'labels\[\]=risk' "$GH_LOG"
  [ "$status" -ne 0 ]
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/risk%3A%20high$" "$GH_LOG"
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/claude-review$" "$GH_LOG"
}

@test "post: risk ラベルの付与が失敗しても成功し、反対側と起点のラベルは外す" {
  write_pr_labels claude-review 'risk: low'
  export GH_STUB_FAIL_ADD_LABEL=1 VERDICT="$(post_verdict high claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/risk%3A%20low$" "$GH_LOG"
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/claude-review$" "$GH_LOG"
}

@test "post: 反対側の risk ラベルを外せなくても成功し、起点のラベルは外す" {
  write_pr_labels claude-review 'risk: low'
  export GH_STUB_FAIL_REMOVE_RISK_LABEL=1 VERDICT="$(post_verdict high claude)"
  run_post

  [ "$status" -eq 0 ]
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/claude-review$" "$GH_LOG"
}

@test "post: TRIGGER_LABEL が無ければ exit 非 0 (ラベルを外し損ねて再レビューできなくなる形を通さない)" {
  unset TRIGGER_LABEL
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -ne 0 ]
}

@test "post: status の description に risk と source を書き、当たった高リスクパスをコメントに書く" {
  export VERDICT="$(post_verdict low path | jq -c '.risk = "high" | .paths = [".github/a.yml"]')"
  run_post

  [ "$status" -eq 0 ]
  grep -q "description=risk: high (path)" "$GH_LOG"
  grep -q '.github/a.yml' "$WORK_DIR/review.md"
}

@test "post: 128 KiB を超える verdict もファイルから読み、判定どおりに書く" {
  VERDICT="$(post_verdict high claude | jq -c '.summary = "large-verdict-summary"
    | .findings = [range(400) as $i | .findings[0] | .problem = ("p" * 400) | .path = "src/\($i).go"]')"
  [ "${#VERDICT}" -gt 131072 ]
  # 本文の上限は verdict より大きくし、render.jq に切り方を探させない (既定の上限では指摘 400 件の切り方を探して 20 秒かかる)。
  # 切り方は上の「上限を超えるなら」からのテストが小さな上限で見る
  export MAX_BODY_CHARS=1000000
  run_post

  [ "$status" -eq 0 ]
  grep -q 'large-verdict-summary' "$WORK_DIR/review.md"
  data_json | jq -e '.truncated == false and .omitted_findings == 0 and (.findings | length) == 400'
  data_json | jq -e '.risk == "high" and .source == "claude"'
}

@test "post: 前のレビューは、今回のレビューを書く前に読む" {
  export VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  [ "$(log_line 'api graphql --paginate --slurp -f query=query')" -lt "$(log_line 'pulls/7/reviews')" ]
  grep 'api graphql --paginate' "$GH_LOG" | grep -q 'endCursor'
}

@test "post: 前のレビューは全てのページを通して数え、隠す" {
  write_reviews 'R1:true:false:<!-- claude-review -->a'
  mv "$TEST_TMPDIR/reviews.json" "$TEST_TMPDIR/page1.json"
  write_reviews 'R2:true:false:<!-- claude-review -->b'
  jq -s . "$TEST_TMPDIR/page1.json" "$TEST_TMPDIR/reviews.json" > "$TEST_TMPDIR/pages.json"
  export GH_STUB_REVIEWS="$TEST_TMPDIR/pages.json" VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -eq 0 ]
  data_json | jq -e '.round == 3'
  [ "$(grep -c minimizeComment "$GH_LOG")" -eq 2 ]
}

@test "post: 前のレビューを読めなくても、レビュー・status・ラベルは書き、付け直さないよう指示して、最後に exit 非 0" {
  export GH_STUB_FAIL_REVIEWS=1
  export VERDICT="$(post_verdict low claude | jq -c --argjson f "$(finding_json must)" '.findings = [$f]')"
  run_post

  [ "$status" -ne 0 ]
  grep -q 'pulls/7/reviews' "$GH_LOG"
  grep -q "statuses/$HEAD_SHA" "$GH_LOG"
  grep -q -- "--method DELETE repos/owner/repo/issues/7/labels/claude-review$" "$GH_LOG"
  run grep -q minimizeComment "$GH_LOG"
  [ "$status" -ne 0 ]
  expected='レビューの回数を数えられなかった。ラベル claude-review を付け直さず、残った指摘の扱いを尋ねる。'
  data_json | jq -e --arg e "$expected" '.round == null and .agent_instruction == $e'
  [ "$(agent_comment)" = "$expected" ]
}

@test "post: MAX_ROUNDS が 1 以上の整数でなければ、何も書かずに exit 非 0" {
  local value
  for value in 0 x -1 1.5; do
    : > "$GH_LOG"
    export MAX_ROUNDS="$value" VERDICT="$(post_verdict low claude)"
    run_post

    [ "$status" -ne 0 ] || { echo "$value が通った"; return 1; }
    run grep -q 'pulls/7/reviews' "$GH_LOG"
    [ "$status" -ne 0 ] || { echo "$value でレビューを書いた"; return 1; }
  done
}

@test "post: MAX_BODY_CHARS が 1 以上の整数でなければ、理由を出し、何も書かずに exit 非 0" {
  local value
  for value in 0 x -1 1.5; do
    : > "$GH_LOG"
    export MAX_BODY_CHARS="$value" VERDICT="$(post_verdict low claude)"
    run_post

    [ "$status" -ne 0 ] || { echo "$value が通った"; return 1; }
    [[ "$output" == *'MAX_BODY_CHARS must be a positive integer'* ]] || { echo "$value の理由が無い"; return 1; }
    [ ! -s "$GH_LOG" ] || { echo "$value で gh を呼んだ"; return 1; }
  done
}

# ---- 回数の上限 ----

# REST の reviews の応答 (--slurp したページの配列) を作る。引数は 1 ページごとに "login=body の先頭" を | で並べたもの
write_rest_reviews() {
  local page
  for page in "$@"; do
    jq -Rn --arg page "$page" '$page | split("|") | map(split("=") | {user: {login: .[0]}, body: .[1]})'
  done | jq -s . > "$TEST_TMPDIR/rest-reviews.json"
  export GH_STUB_REST_REVIEWS="$TEST_TMPDIR/rest-reviews.json"
}

run_rounds() {
  : > "$GITHUB_OUTPUT"
  run env MAX_ROUNDS="${MAX_ROUNDS-3}" RUN_ATTEMPT="${RUN_ATTEMPT-1}" "$REVIEW_DIR/rounds.sh"
}

readonly BOT_REVIEW='github-actions[bot]=<!-- claude-review -->x'

# レビューの数え方 (claude-review rounds) は Go のテストが見る。ここでは reviews API の読み方と、コマンドとのつなぎを見る。

@test "rounds: reviews API を全てのページで読み、コマンドには token を見せない" {
  use_token_checking_bin
  write_rest_reviews "$BOT_REVIEW"
  run_rounds

  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = true ]
  grep -qx 'api --paginate --slurp repos/owner/repo/pulls/7/reviews?per_page=100' "$GH_LOG"
}

@test "rounds: 上限の 1 つ前までは通し、上限に達したら理由を出して止める (ページをまたいで数える)" {
  write_rest_reviews "$BOT_REVIEW" "$BOT_REVIEW"
  run_rounds
  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = true ]
  [ -z "$(output_value limit-reason)" ]

  write_rest_reviews "$BOT_REVIEW|$BOT_REVIEW" "$BOT_REVIEW"
  run_rounds
  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = false ]
  [[ "$(output_value limit-reason)" == *'上限 (3 回)'* ]]
  [ -z "$(output_value skip-reason)" ]
}

@test "rounds: 上限に達していても、run の再実行なら通し、reviews API を読まない" {
  write_rest_reviews "$BOT_REVIEW|$BOT_REVIEW|$BOT_REVIEW"
  RUN_ATTEMPT=2 run_rounds

  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = true ]
  [ ! -s "$GH_LOG" ]
}

@test "rounds: 回数を数えられなければ (API の失敗、応答の形の違い) 止めて、上限とは別の理由を出す" {
  GH_STUB_FAIL_REVIEWS=1 run_rounds
  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = false ]
  [ -z "$(output_value limit-reason)" ]
  [[ "$(output_value skip-reason)" == *'pull-requests: read'* ]]

  printf '[{"message":"x"}]' > "$TEST_TMPDIR/bad.json"
  GH_STUB_REST_REVIEWS="$TEST_TMPDIR/bad.json" run_rounds
  [ "$status" -eq 0 ]
  [ "$(output_value proceed)" = false ]
  [ -z "$(output_value limit-reason)" ]
  [ -n "$(output_value skip-reason)" ]
}

@test "rounds: MAX_ROUNDS が 1 以上の整数でなければ exit 非 0 で、proceed を出さない" {
  local value
  for value in 0 x -1 1.5; do
    MAX_ROUNDS="$value" run_rounds
    [ "$status" -ne 0 ] || { echo "$value が通った"; return 1; }
    [ -z "$(output_value proceed)" ] || { echo "$value で proceed を出した"; return 1; }
  done
}

limit_verdict() {
  LIMIT_REASON='レビューの回数が上限 (3 回) に達しているので、Claude を呼ばなかった' CLAUDE_OUTCOME=skipped \
    STRUCTURED_OUTPUT_FILE=/dev/null "$CLAUDE_REVIEW_BIN" verdict
}

@test "post: 上限の判定では、数に入らない知らせを書き、risk: high にして risk: low と起点のラベルを外す" {
  write_pr_labels 'risk: low' claude-review
  export VERDICT="$(limit_verdict)"
  run_post

  [ "$status" -eq 0 ]
  [ "$(head -n 1 "$WORK_DIR/review.md")" = '<!-- claude-review:limit -->' ]
  grep -q '上限 (3 回)' "$WORK_DIR/review.md"
  [[ "$(agent_comment)" == *'claude-review を付け直さず、run も再実行せず'* ]]
  grep -q 'description=risk: high (limit)' "$GH_LOG"
  grep -q 'labels\[\]=risk: high' "$GH_LOG"
  grep -q -- '--method DELETE repos/owner/repo/issues/7/labels/risk%3A%20low$' "$GH_LOG"
  grep -q -- '--method DELETE repos/owner/repo/issues/7/labels/claude-review$' "$GH_LOG"
}

@test "post: 上限の知らせは最後のレビューを隠さず前の知らせだけを隠し、次のレビューは両方を隠す" {
  write_reviews 'R_review:true:false:<!-- claude-review -->a' 'R_limit:true:false:<!-- claude-review:limit -->b'
  export VERDICT="$(limit_verdict)"
  run_post
  [ "$status" -eq 0 ]
  [ "$(grep minimizeComment "$GH_LOG" | grep -o 'id=R_[a-z]*')" = 'id=R_limit' ]

  : > "$GH_LOG"
  export VERDICT="$(post_verdict low claude)"
  run_post
  [ "$status" -eq 0 ]
  [ "$(grep minimizeComment "$GH_LOG" | grep -o 'id=R_[a-z]*')" = "$(printf 'id=R_review\nid=R_limit')" ]
  data_json | jq -e '.round == 2'
}

@test "post: 書き込みが拒否されたら exit 非 0" {
  export GH_STUB_FAIL_WRITE=1 VERDICT="$(post_verdict low claude)"
  run_post

  [ "$status" -ne 0 ]
}
