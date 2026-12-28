package claudereview

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// jq と同じ形で値を文字にする関数。レビューのコメントの隠しブロックは、jq (render.jq) が書いていた形を保つ。

// jqString は、文字列を jq の tojson と同じ形の JSON にして b に足す。
// 制御文字と DEL だけを \u で書き、ほかの文字 (< > & や ASCII の外) はそのまま出す。
func jqString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// jqNumber は、JSON の数の表記を jq 1.7 が出す形にする。
// jq は読んだ表記の桁を保ち、指数の付いた表記だけを決まった形 (1e3 は 1E+3、100e-2 は 1.00) に直す。
func jqNumber(n json.Number) string {
	text := string(n)
	mantissa, expText, hasExp := strings.Cut(strings.ToLower(text), "e")
	if !hasExp {
		return text
	}
	exp, err := strconv.Atoi(expText)
	if err != nil {
		return text
	}
	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign, mantissa = "-", mantissa[1:]
	}
	whole, frac, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		digits = "0"
	}
	exp -= len(frac)
	adjusted := exp + len(digits) - 1
	if exp <= 0 && adjusted >= -6 {
		return sign + plainDecimal(digits, exp)
	}
	out := sign + digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	if adjusted < 0 {
		return out + "E-" + strconv.Itoa(-adjusted)
	}
	return out + "E+" + strconv.Itoa(adjusted)
}

// plainDecimal は、桁の並びと 0 以下の指数を、指数の無い表記にする。
func plainDecimal(digits string, exp int) string {
	if exp == 0 {
		return digits
	}
	point := len(digits) + exp
	if point > 0 {
		return digits[:point] + "." + digits[point:]
	}
	return "0." + strings.Repeat("0", -point) + digits
}

// jqValue は、decodeJSON が返す値を jq の tojson と同じ形にして b に足す。object の key は整列する。
func jqValue(b *strings.Builder, value any) {
	switch v := value.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	case json.Number:
		b.WriteString(jqNumber(v))
	case string:
		jqString(b, v)
	case []any:
		b.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				b.WriteByte(',')
			}
			jqValue(b, item)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		b.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			jqString(b, key)
			b.WriteByte(':')
			jqValue(b, v[key])
		}
		b.WriteByte('}')
	}
}

// jqRaw は、jq -r と同じに、文字列はそのまま、ほかの値は JSON にして返す。
func jqRaw(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	var b strings.Builder
	jqValue(&b, value)
	return b.String()
}

// jqURI は、jq の @uri と同じに、英数字と - _ . ~ のほかの byte を % で書く。
func jqURI(s string) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.IndexByte("-_.~", c) >= 0:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// runeLen は、jq の length と同じに、文字列の文字 (code point) の数を返す。
func runeLen(s string) int {
	return utf8.RuneCountInString(s)
}

// runePrefix は、jq の .[0:n] と同じに、文字列の先頭の n 文字を返す。
func runePrefix(s string, n int) string {
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}
