package claudereview

import (
	"encoding/json"
	"strings"
	"testing"
)

// reviews API の全ページ。ページは "login=body" を | でつないだもの
func restReviews(pages ...string) []byte {
	out := [][]map[string]any{}
	for _, page := range pages {
		reviews := []map[string]any{}
		for _, spec := range strings.Split(page, "|") {
			login, body, _ := strings.Cut(spec, "=")
			reviews = append(reviews, map[string]any{"user": map[string]any{"login": login}, "body": body})
		}
		out = append(out, reviews)
	}
	data, _ := json.Marshal(out)
	return data
}

func TestCheckRounds(t *testing.T) {
	const (
		bot       = "github-actions[bot]=<!-- claude-review -->x"
		unread    = "レビューの回数を数えられなかった (private のリポジトリでは judge の job に pull-requests: read が要る)"
		malformed = "レビューの回数を数えられなかった (reviews API の応答の形が想定と違う)"
	)
	others := "usadamasa=<!-- claude-review -->copy|github-actions[bot]=other|github-actions[bot]=<!-- claude-review:limit -->x|" +
		"other[bot]=<!-- claude-review -->x|github-actions[bot]= <!-- claude-review -->"
	tests := []struct {
		name string
		in   RoundsInput
		want Rounds
	}{
		{
			name: "上限の 1 つ前までは通す",
			in:   RoundsInput{Reviews: restReviews(bot, bot), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{Proceed: true},
		},
		{
			name: "上限に達したら理由を出して止める (ページをまたいで数える)",
			in:   RoundsInput{Reviews: restReviews(bot+"|"+bot, bot), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{LimitReason: "レビューの回数が上限 (3 回) に達しているので、Claude を呼ばなかった"},
		},
		{
			name: "レビューが無ければ通す",
			in:   RoundsInput{Reviews: []byte("[[]]"), ReviewsRead: true, MaxRounds: 1, RunAttempt: 1},
			want: Rounds{Proceed: true},
		},
		{
			name: "人が書いた写し・ほかの bot のレビュー・上限の知らせは数えない",
			in:   RoundsInput{Reviews: restReviews(bot + "|" + bot + "|" + others), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{Proceed: true},
		},
		{
			name: "上限に達していても、run の再実行なら通す",
			in:   RoundsInput{Reviews: restReviews(bot + "|" + bot + "|" + bot), ReviewsRead: true, MaxRounds: 3, RunAttempt: 2},
			want: Rounds{Proceed: true},
		},
		{
			name: "run の再実行なら、レビューを読めなくても通す",
			in:   RoundsInput{MaxRounds: 3, RunAttempt: 2},
			want: Rounds{Proceed: true},
		},
		{
			name: "レビューを読めなければ止め、上限とは別の理由を出す",
			in:   RoundsInput{MaxRounds: 3, RunAttempt: 1},
			want: Rounds{SkipReason: unread},
		},
		{
			name: "応答がページの配列でなければ止める",
			in:   RoundsInput{Reviews: []byte(`[{"message":"x"}]`), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{SkipReason: malformed},
		},
		{
			name: "応答が JSON でなければ止める",
			in:   RoundsInput{Reviews: []byte(`x`), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{SkipReason: malformed},
		},
		{
			name: "応答が object なら止める",
			in:   RoundsInput{Reviews: []byte(`{}`), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1},
			want: Rounds{SkipReason: malformed},
		},
		{
			name: "bot のレビューに body が無ければ止める",
			in: RoundsInput{
				Reviews: []byte(`[[{"user":{"login":"github-actions[bot]"},"body":null}]]`), ReviewsRead: true, MaxRounds: 3, RunAttempt: 1,
			},
			want: Rounds{SkipReason: malformed},
		},
		{
			name: "user の無いレビューと、ほかの人の body の無いレビューは数えずに通す",
			in: RoundsInput{
				Reviews: []byte(`[[{"user":null,"body":"x"},{"body":"x"},null,{"user":{"login":"usadamasa"},"body":null}]]`), ReviewsRead: true,
				MaxRounds: 1, RunAttempt: 1,
			},
			want: Rounds{Proceed: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckRounds(tt.in); got != tt.want {
				t.Errorf("CheckRounds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestRoundsOutputs(t *testing.T) {
	tests := []struct {
		in   Rounds
		want string
	}{
		{Rounds{Proceed: true}, "proceed=true\nlimit-reason=\nskip-reason=\n"},
		{Rounds{LimitReason: "上限"}, "proceed=false\nlimit-reason=上限\nskip-reason=\n"},
		{Rounds{SkipReason: "数えられない"}, "proceed=false\nlimit-reason=\nskip-reason=数えられない\n"},
	}
	for _, tt := range tests {
		if got := tt.in.Outputs(); got != tt.want {
			t.Errorf("Outputs = %q, want %q", got, tt.want)
		}
	}
}
