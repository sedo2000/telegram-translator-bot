package handler

import "testing"

func TestDetectLanguage(t *testing.T) {
	cases := map[string]string{
		"مرحبا": "ar",
		"hello": "en",
		"Merhaba": "tr",
		"你好": "zh-CN",
		"こんにちは": "ja",
		"안녕하세요": "ko",
		"Привет": "ru",
	}
	for input, want := range cases {
		if got := detectLanguage(input); got != want {
			t.Errorf("detectLanguage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := truncateRunes("مرحبابالعالم", 5); got != "مرحبا…" {
		t.Fatalf("unexpected truncation: %q", got)
	}
}
