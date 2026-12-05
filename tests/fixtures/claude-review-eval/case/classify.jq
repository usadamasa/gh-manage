if any(.findings[]?; .severity == "must") then "has_must" else "no_must" end
