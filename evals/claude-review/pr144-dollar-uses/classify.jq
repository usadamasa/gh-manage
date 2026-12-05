# $/ の参照を誤りとした指摘の重さでラベルを付ける。重い方を優先する
def dollar: [.findings[]? | select(((.problem // "") + (.suggestion // "")) | test("\\$/"))];
if any(dollar[]; .severity == "must") then "fp_must"
elif (dollar | length) > 0 then "fp_weak"
else "clean"
end
