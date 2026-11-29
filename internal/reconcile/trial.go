package reconcile

// lastN は s の末尾の n 件を返す。
func lastN(s []string, n int) []string {
	if n > len(s) {
		n = len(s)
	}
	return s[len(s)-n-1:]
}
