package claudereview

import (
	"encoding/json"
	"strings"
	"testing"
)

// 期待する値は、jq 1.7 の tojson・@uri の出力。
func TestJQString(t *testing.T) {
	tests := []struct{ in, want string }{
		{"plain", `"plain"`},
		{`quote " and \`, `"quote \" and \\"`},
		{"\b\f\n\r\t", `"\b\f\n\r\t"`},
		{"\x00\x01\x1f\x7f", `"\u0000\u0001\u001f\u007f"`},
		{"<>&'/", `"<>&'/"`},
		{"日本語 é 😀 \u2028\u200b", "\"日本語 é 😀 \u2028\u200b\""},
	}
	for _, tt := range tests {
		var b strings.Builder
		jqString(&b, tt.in)
		if got := b.String(); got != tt.want {
			t.Errorf("jqString(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestJQNumber(t *testing.T) {
	tests := []struct{ in, want string }{
		{"7", "7"},
		{"1.50", "1.50"},
		{"-0", "-0"},
		{"0.1234567890123456789", "0.1234567890123456789"},
		{"100000000000000000000", "100000000000000000000"},
		{"1e3", "1E+3"},
		{"1E3", "1E+3"},
		{"1.0e2", "1.0E+2"},
		{"-2.5e+10", "-2.5E+10"},
		{"100e-2", "1.00"},
		{"1.50e1", "15.0"},
		{"1.0e0", "1.0"},
		{"1e-3", "0.001"},
		{"1e-6", "0.000001"},
		{"1e-7", "1E-7"},
		{"12.5e-9", "1.25E-8"},
		{"0e5", "0E+5"},
		{"0.0e-2", "0.000"},
	}
	for _, tt := range tests {
		if got := jqNumber(json.Number(tt.in)); got != tt.want {
			t.Errorf("jqNumber(%s) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

// object だけは jq と違い、key を整列して出す (jq は読んだ順)。
func TestJQValue(t *testing.T) {
	tests := []struct{ in, want, wantRaw string }{
		{`"a@b"`, `"a@b"`, "a@b"},
		{`null`, `null`, "null"},
		{`true`, `true`, "true"},
		{`1e3`, `1E+3`, "1E+3"},
		{`[1, "a", [null, false]]`, `[1,"a",[null,false]]`, `[1,"a",[null,false]]`},
		{`{"b": 1, "a": {"c": "x"}}`, `{"a":{"c":"x"},"b":1}`, `{"a":{"c":"x"},"b":1}`},
	}
	for _, tt := range tests {
		value, err := decodeJSON([]byte(tt.in))
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		jqValue(&b, value)
		if got := b.String(); got != tt.want {
			t.Errorf("jqValue(%s) = %s, want %s", tt.in, got, tt.want)
		}
		if got := jqRaw(value); got != tt.wantRaw {
			t.Errorf("jqRaw(%s) = %s, want %s", tt.in, got, tt.wantRaw)
		}
	}
}

func TestJQURI(t *testing.T) {
	tests := []struct{ in, want string }{
		{"AZaz09-_.~", "AZaz09-_.~"},
		{"a b/~!*'()", "a%20b%2F~%21%2A%27%28%29"},
		{"#?%&+=:@", "%23%3F%25%26%2B%3D%3A%40"},
		{"é日", "%C3%A9%E6%97%A5"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := jqURI(tt.in); got != tt.want {
			t.Errorf("jqURI(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestRunePrefix(t *testing.T) {
	tests := []struct {
		in   string
		n    int
		want string
	}{
		{"abc", 2, "ab"},
		{"abc", 3, "abc"},
		{"abc", 5, "abc"},
		{"あいう", 2, "あい"},
		{"😀é", 1, "😀"},
		{"abc", 0, ""},
	}
	for _, tt := range tests {
		if got := runePrefix(tt.in, tt.n); got != tt.want {
			t.Errorf("runePrefix(%q, %d) = %q, want %q", tt.in, tt.n, got, tt.want)
		}
	}
	if got := runeLen("あ😀a"); got != 3 {
		t.Errorf("runeLen = %d", got)
	}
}
