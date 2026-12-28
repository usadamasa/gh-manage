#!/usr/bin/env bats
# scripts/claude-review-eval/ のテストと、評価の workflow が本番の action と同じ引数で Claude を呼ぶことのテスト。

bats_require_minimum_version 1.5.0

ROOT="$(cd "$(dirname "$BATS_TEST_FILENAME")/.." && pwd)"
EVAL_DIR="$ROOT/scripts/claude-review-eval"
CASE_FIXTURE="$ROOT/tests/fixtures/claude-review-eval/case"

# actions/claude-review/prepare.sh が呼ぶ claude-review は、この commit の cmd/claude-review をビルドして渡す
setup_file() {
  CLAUDE_REVIEW_BIN="$BATS_FILE_TMPDIR/claude-review"
  (cd "$ROOT" && go build -o "$CLAUDE_REVIEW_BIN" ./cmd/claude-review)
  export CLAUDE_REVIEW_BIN
}

setup() {
  TEST_TMPDIR=$(mktemp -d "${TMPDIR:-/tmp}/claude-review-eval-test.XXXXXX")
  export WORK_DIR="$TEST_TMPDIR/work"
  export GITHUB_OUTPUT="$TEST_TMPDIR/github_output"
  : > "$GITHUB_OUTPUT"
  export CASE_DIR="$CASE_FIXTURE"
  export ACTION_DIR="$ROOT/actions/claude-review"
  printf 'ARM_PROMPT_MARKER\n<diff>\n' > "$TEST_TMPDIR/prompt.md"
  export PROMPT_FILE="$TEST_TMPDIR/prompt.md"
}

teardown() {
  rm -rf "$TEST_TMPDIR"
}

# GITHUB_OUTPUT から 1 つの値を読む (name=value と name<<DELIM の両方)
output_value() {
  awk -v name="$1" '
    delim != "" { if ($0 == delim) { exit } ; print; next }
    index($0, name "=") == 1 { print substr($0, length(name) + 2); exit }
    index($0, name "<<") == 1 { delim = substr($0, length(name) + 3) }
  ' "$GITHUB_OUTPUT"
}

@test "prepare: PROMPT_FILE の prompt と case の差分・指示で、ACTION_DIR の prepare.sh が prompt を作る" {
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
  prompt=$(output_value prompt)
  [[ "$prompt" == *"ARM_PROMPT_MARKER"* ]]
  [[ "$prompt" == *"+package fixture_marker"* ]]
  [[ "$prompt" == *"テスト用のリポジトリ固有の指示"* ]]
  # ACTION_DIR の prompt.md は使わない
  first_line=$(head -n 1 "$ACTION_DIR/prompt.md")
  [[ "$prompt" != *"$first_line"* ]]
  [ "$(output_value schema)" = "$(jq -c . "$ACTION_DIR/schema.json")" ]
}

@test "prepare: ACTION_DIR の prompt.md を書き換えない" {
  before=$(cksum < "$ACTION_DIR/prompt.md")
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -eq 0 ]
  [ "$(cksum < "$ACTION_DIR/prompt.md")" = "$before" ]
}

@test "prepare: 削除したファイルも差分の一覧に入れ、case の high_risk_paths で照合する" {
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -eq 0 ]
  [ "$(output_value high-risk-paths)" = docs/old.md ]
}

@test "prepare: case.json に base_sha が無ければ止まる" {
  mkdir -p "$TEST_TMPDIR/case"
  cp "$CASE_FIXTURE/pr.diff" "$TEST_TMPDIR/case/"
  jq 'del(.base_sha)' "$CASE_FIXTURE/case.json" > "$TEST_TMPDIR/case/case.json"
  export CASE_DIR="$TEST_TMPDIR/case"
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -eq 1 ]
  [[ "$output" == *"base_sha"* ]]
}

# head_sha を持ち pr.diff を持たない case と、compare API の差分を返す gh を用意する
use_head_sha_case() {
  mkdir -p "$TEST_TMPDIR/case" "$TEST_TMPDIR/bin"
  jq '.repo = "owner/repo" | .head_sha = "2222222222222222222222222222222222222222"' \
    "$CASE_FIXTURE/case.json" > "$TEST_TMPDIR/case/case.json"
  cp "$ROOT/tests/fixtures/claude-review-gh" "$TEST_TMPDIR/bin/gh"
  chmod +x "$TEST_TMPDIR/bin/gh"
  export CASE_DIR="$TEST_TMPDIR/case" GH_LOG="$TEST_TMPDIR/gh.log" PATH="$TEST_TMPDIR/bin:$PATH"
}

@test "prepare: case.json に head_sha があれば、base_sha から head_sha までの差分を compare API から取る" {
  use_head_sha_case
  export GH_STUB_DIFF="$CASE_FIXTURE/pr.diff"
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -eq 0 ]
  [ "$(output_value call-claude)" = true ]
  [[ "$(output_value prompt)" == *"+package fixture_marker"* ]]
  [ "$(output_value high-risk-paths)" = docs/old.md ]
  base_sha=$(jq -r .base_sha "$CASE_DIR/case.json")
  grep -q "repos/owner/repo/compare/$base_sha...2222222222222222222222222222222222222222" "$GH_LOG"
}

@test "prepare: head_sha の差分を取れなければ止まる" {
  use_head_sha_case
  run "$EVAL_DIR/prepare.sh"
  [ "$status" -ne 0 ]
  [ -z "$(output_value call-claude)" ]
}

# 1 run の結果を作る。引数は structured_output の JSON (空なら出力なし)
write_run() {
  printf '%s' "$1" > "$TEST_TMPDIR/structured-output.txt"
  jq -n '[{type: "system"}, {type: "result", num_turns: 3, total_cost_usd: 0.25}]' > "$TEST_TMPDIR/execution.json"
  export RUN=2 CLASSIFY="$CASE_FIXTURE/classify.jq" CLAUDE_OUTCOME=success
  export STRUCTURED_OUTPUT_FILE="$TEST_TMPDIR/structured-output.txt" EXECUTION_FILE="$TEST_TMPDIR/execution.json"
}

@test "collect: structured_output を case の classify.jq で分類し、ターン数と費用を添える" {
  write_run '{"summary":"s","risk":"high","risk_reason":"r","findings":[{"severity":"must","path":"a.go","line":3,"problem":"p","suggestion":"q","aspect":"correctness"}]}'
  run "$EVAL_DIR/collect.sh"
  [ "$status" -eq 0 ]
  printf '%s' "$output" | jq -e '.run == 2 and .label == "has_must" and .num_turns == 3 and .cost_usd == 0.25
    and .outcome == "success" and .risk == "high" and .risk_reason == "r" and (.findings | length) == 1 and .findings[0].path == "a.go"'
}

@test "collect: structured_output が空なら error にする" {
  write_run ''
  export CLAUDE_OUTCOME=failure
  run "$EVAL_DIR/collect.sh"
  [ "$status" -eq 0 ]
  printf '%s' "$output" | jq -e '.label == "error" and .outcome == "failure" and .findings == []'
}

@test "collect: execution_file が無ければターン数と費用を null にする" {
  write_run '{"summary":"s","risk":"low","risk_reason":"r","findings":[]}'
  export EXECUTION_FILE=''
  run "$EVAL_DIR/collect.sh"
  [ "$status" -eq 0 ]
  printf '%s' "$output" | jq -e '.label == "no_must" and .num_turns == null and .cost_usd == null'
}

@test "summarize: ラベルごとの件数、ターン数、費用、指摘の一覧を書く" {
  mkdir -p "$TEST_TMPDIR/results"
  jq -n '{run: 1, outcome: "success", label: "has_must", num_turns: 2, cost_usd: 0.1,
    risk: "high", risk_reason: "first\nreason",
    findings: [{severity: "must", path: "a.go", line: 3, problem: "first problem"}]}' > "$TEST_TMPDIR/results/1.json"
  jq -n '{run: 2, outcome: "success", label: "has_must", num_turns: 4, cost_usd: 0.2,
    findings: [{severity: "must", path: "b.go", line: 5, problem: "second problem"}]}' > "$TEST_TMPDIR/results/2.json"
  jq -n '{run: 3, outcome: "failure", label: "error", num_turns: null, cost_usd: null, findings: []}' \
    > "$TEST_TMPDIR/results/3.json"
  export CASE_NAME=case1 PROMPT_REF=main
  run "$EVAL_DIR/summarize.sh" "$TEST_TMPDIR"/results/*.json
  [ "$status" -eq 0 ]
  [[ "$output" == *"case1"* ]]
  [[ "$output" == *"main"* ]]
  [[ "$output" == *"| has_must | 2 |"* ]]
  [[ "$output" == *"| error | 1 |"* ]]
  [[ "$output" == *"0.3"* ]]
  [[ "$output" == *"\`b.go:5\`"* ]]
  [[ "$output" == *"second problem"* ]]
  [[ "$output" == *"risk high: first reason"* ]]
}

@test "summarize: 行の無い指摘は path だけを書く" {
  mkdir -p "$TEST_TMPDIR/results"
  jq -n '{run: 1, outcome: "success", label: "has_must", num_turns: 2, cost_usd: 0.1,
    findings: [{severity: "nit", path: "a.go", line: null, problem: "no line"}]}' > "$TEST_TMPDIR/results/1.json"
  export CASE_NAME=case1 PROMPT_REF=main
  run "$EVAL_DIR/summarize.sh" "$TEST_TMPDIR/results/1.json"
  [ "$status" -eq 0 ]
  [[ "$output" == *"\`a.go\` no line"* ]]
}

@test "summarize: 結果のファイルが 1 つも無ければ止まる" {
  export CASE_NAME=case1 PROMPT_REF=main
  run "$EVAL_DIR/summarize.sh"
  [ "$status" -eq 1 ]
}

@test "workflow: 評価の Claude の step は本番の action と同じ pin・settings・claude_args を使う" {
  production=$(yq -o json '.runs.steps[] | select(.id == "claude") | {"uses": .uses, "settings": .with.settings, "claude_args": .with.claude_args}' \
    "$ROOT/actions/claude-review/action.yml")
  evaluation=$(yq -o json '.jobs.review.steps[] | select(.id == "claude") | {"uses": .uses, "settings": .with.settings, "claude_args": .with.claude_args}' \
    "$ROOT/.github/workflows/claude-review-eval.yaml")
  [ -n "$production" ]
  [ "$production" = "$evaluation" ]
}

@test "workflow: dispatch の case の選択肢は evals/claude-review/ の case と一致する" {
  options=$(yq -r '.on.workflow_dispatch.inputs.case.options[]' "$ROOT/.github/workflows/claude-review-eval.yaml" | sort)
  cases=$(find "$ROOT/evals/claude-review" -mindepth 2 -maxdepth 2 -name case.json -exec dirname {} \; | xargs -n 1 basename | sort)
  [ -n "$cases" ]
  [ "$options" = "$cases" ]
}

@test "case: 各 case に case.json・classify.jq と、pr.diff か head_sha のどちらか一方があり、空の指摘を分類できる" {
  for dir in "$ROOT"/evals/claude-review/*/; do
    jq -e '.base_sha | test("^[0-9a-f]{40}$")' "$dir/case.json"
    jq -e '.repo | test("^usadamasa/[A-Za-z0-9._-]+$")' "$dir/case.json"
    if [ -e "$dir/pr.diff" ]; then
      [ -s "$dir/pr.diff" ]
      jq -e 'has("head_sha") | not' "$dir/case.json"
    else
      jq -e '.head_sha | test("^[0-9a-f]{40}$")' "$dir/case.json"
    fi
    label=$(jq -n -r '{findings: []}' | jq -r -f "$dir/classify.jq")
    [ -n "$label" ]
  done
}
