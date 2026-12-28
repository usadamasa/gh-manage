#!/usr/bin/env bash
# sweep.sh が選んだ PR を、確かめた SHA のままならマージし、ラベル auto-merged を付ける。
# 選んでからここまでの間に人が止めた PR をマージしないよう、PR の状態を読み直す。
#
# 入力 (env): REPO, BASE, MERGE_NUMBER, MERGE_SHA, MERGE_TOKEN (マージだけに使う GitHub App のトークン),
#             GH_TOKEN (読み取りとラベルに使うトークン)
set -euo pipefail

: "${REPO:?}" "${BASE:?}" "${MERGE_NUMBER:?}" "${MERGE_SHA:?}" "${MERGE_TOKEN:?}" "${GH_TOKEN:?}"

pull=$(gh api "repos/$REPO/pulls/$MERGE_NUMBER")
readonly pull
unchanged=$(printf '%s' "$pull" | jq --arg sha "$MERGE_SHA" --arg base "$BASE" '
  .state == "open" and .draft == false and .head.sha == $sha and .base.ref == $base and all(.labels[]; .name != "hold")')
readonly unchanged
if [ "$unchanged" != true ]; then
  printf '::notice::#%s は、調べた後に状態が変わったのでマージしない\n' "$MERGE_NUMBER"
  exit 0
fi

# sha を渡し、読み直した後の push も GitHub に拒ませる
GH_TOKEN=$MERGE_TOKEN gh api --method PUT "repos/$REPO/pulls/$MERGE_NUMBER/merge" \
  -f merge_method=merge -f sha="$MERGE_SHA" > /dev/null
gh api --method POST "repos/$REPO/issues/$MERGE_NUMBER/labels" -f "labels[]=auto-merged" > /dev/null
