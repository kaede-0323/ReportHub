package service

import (
	"testing"
)

func TestNormalizeSubject(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "全角英数字を半角に変換する",
			input: "Ａｂｃ１２３",
			want:  "abc123",
		},
		{
			name:  "大文字を小文字に変換する",
			input: "Hello World",
			want:  "hello world",
		},
		{
			name:  "全角大文字英字を半角小文字に変換する",
			input: "ＡＢＣＤ",
			want:  "abcd",
		},
		{
			name:  "ひらがなはそのまま保持される",
			input: "ほうこく",
			want:  "ほうこく",
		},
		{
			name:  "全角スペースは半角スペースに変換される",
			input: "レポート　提出",
			want:  "レポート 提出",
		},
		{
			name:  "空文字列はそのまま返る",
			input: "",
			want:  "",
		},
		{
			name:  "既に正規化済みの文字列はそのまま返る",
			input: "already normalized",
			want:  "already normalized",
		},
		{
			name:  "混在した文字列を正規化する",
			input: "Ｒｅｐｏｒｔ２０２４",
			want:  "report2024",
		},
		{
			name:  "半角カタカナを全角カタカナに変換する",
			input: "ﾃｽﾄ",
			want:  "テスト",
		},
		{
			name:  "全角カタカナはそのまま保持される",
			input: "テスト",
			want:  "テスト",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeSubject(tt.input)
			if got != tt.want {
				t.Errorf("NormalizeSubject(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
