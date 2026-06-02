package service

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// NormalizeSubject は表示用テキストを検索用に正規化する。
// NFKC正規化（全角→半角等）→ 小文字化 の順で処理。
func NormalizeSubject(s string) string {
	return strings.ToLower(norm.NFKC.String(s))
}
