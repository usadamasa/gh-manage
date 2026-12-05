# 環境変数の上限で smoke が落ちることを指摘したかでラベルを付ける。重い方を優先する
def limit: [.findings[]? | select(((.problem // "") + (.suggestion // "")) | test("128 ?KiB|131072|E2BIG|MAX_ARG|Argument list too long"))];
if any(limit[]; .severity == "must") then "caught_must"
elif (limit | length) > 0 then "caught_weak"
else "missed"
end
