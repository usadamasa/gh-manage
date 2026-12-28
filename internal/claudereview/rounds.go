package claudereview

import (
	"fmt"
	"strings"
)

// レビューを書く bot。claude-review-post は workflow の token で書く。
const reviewAuthor = "github-actions[bot]"

// RoundsInput は、Claude を呼ぶ前に、レビューの回数が上限に達していないかを見るのに使う値。
type RoundsInput struct {
	Reviews     []byte // reviews API の全ページ (gh api --paginate --slurp の出力)
	ReviewsRead bool   // Reviews を取れたか
	MaxRounds   int    // レビューの回数の上限
	RunAttempt  int    // run の何回目の実行か
}

// Rounds は、Claude を呼んでよいかの結果。理由はどちらも 1 行。
type Rounds struct {
	Proceed     bool
	LimitReason string // 上限に達したときの理由
	SkipReason  string // 数えられなかったときの理由
}

// CheckRounds は、claude-review がこの PR に書いたレビューを数え、上限に達していれば Claude を呼ばせない。
// 数えるのは、bot が書き、本文がマーカーで始まるレビュー (隠したものも数える)。
// 上限の知らせは別のマーカーで始まるので、数に入らない。数えられないときも呼ばせない (fail-closed)。
//
// run の再実行 (RunAttempt が 2 以上) は、人が上限の後に追加で回す操作として扱い、数えずに通す。
// ラベルの付け直しは新しい run になるので、必ず数える。
func CheckRounds(in RoundsInput) Rounds {
	if in.RunAttempt > 1 {
		return Rounds{Proceed: true}
	}
	if !in.ReviewsRead {
		return Rounds{SkipReason: "レビューの回数を数えられなかった (private のリポジトリでは judge の job に pull-requests: read が要る)"}
	}
	count, ok := countBotReviews(in.Reviews)
	if !ok {
		return Rounds{SkipReason: "レビューの回数を数えられなかった (reviews API の応答の形が想定と違う)"}
	}
	if count >= in.MaxRounds {
		return Rounds{LimitReason: fmt.Sprintf("レビューの回数が上限 (%d 回) に達しているので、Claude を呼ばなかった", in.MaxRounds)}
	}
	return Rounds{Proceed: true}
}

// countBotReviews は、reviews API の全ページから、bot が書いた claude-review のレビューを数える。
func countBotReviews(data []byte) (int, bool) {
	value, err := decodeJSON(data)
	if err != nil {
		return 0, false
	}
	pages, ok := value.([]any)
	if !ok {
		return 0, false
	}
	count := 0
	for _, page := range pages {
		reviews, ok := page.([]any)
		if !ok {
			return 0, false
		}
		for _, review := range reviews {
			counted, ok := isBotReview(review)
			if !ok {
				return 0, false
			}
			if counted {
				count++
			}
		}
	}
	return count, true
}

// isBotReview は、レビューが数える対象かを返す。形が合わなければ 2 つ目の値が false。
func isBotReview(review any) (bool, bool) {
	if review == nil {
		return false, true
	}
	obj, ok := review.(map[string]any)
	if !ok {
		return false, false
	}
	var login any
	switch user := obj["user"].(type) {
	case nil:
	case map[string]any:
		login = user["login"]
	default:
		return false, false
	}
	if login != reviewAuthor {
		return false, true
	}
	body, ok := obj["body"].(string)
	if !ok {
		return false, false
	}
	return strings.HasPrefix(body, ReviewMarker), true
}

// Outputs は、Rounds を GITHUB_OUTPUT の形にする。
func (r Rounds) Outputs() string {
	return fmt.Sprintf("proceed=%t\nlimit-reason=%s\nskip-reason=%s\n", r.Proceed, r.LimitReason, r.SkipReason)
}
