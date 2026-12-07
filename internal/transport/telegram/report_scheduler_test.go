package telegram

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitMessageShortTextIsOnePart(t *testing.T) {
	text := "Итоговый отчет\nSAM-1 Иванов\n"

	parts := splitMessage(text, 4000)

	if len(parts) != 1 || parts[0] != text {
		t.Fatalf("parts = %q, want one part equal to the text", parts)
	}
}

func TestSplitMessageCutsByWholeLines(t *testing.T) {
	// Each line is 12-14 letters plus "\n"; at a limit of 20 every line gets its own part.
	text := "Итоговый отчет\nSAM-1 Иванов\nSAM-2 Петров\n"

	parts := splitMessage(text, 20)

	want := []string{"Итоговый отчет\n", "SAM-1 Иванов\n", "SAM-2 Петров\n"}
	if len(parts) != len(want) {
		t.Fatalf("parts = %q, want %q", parts, want)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Fatalf("part %d = %q, want %q", i, parts[i], want[i])
		}
	}
}

func TestSplitMessageKeepsEveryLineAndLimit(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		b.WriteString("SAM-1 Иванов Иван Розница 1 - Отправлено фото:9; Итого Мерч: 2\n")
	}
	text := b.String()

	const limit = 1000
	parts := splitMessage(text, limit)

	if len(parts) < 2 {
		t.Fatalf("got %d parts, want the long text split", len(parts))
	}

	for i, part := range parts {
		if n := utf8.RuneCountInString(part); n > limit {
			t.Fatalf("part %d has %d characters, want at most %d", i, n, limit)
		}
	}

	if joined := strings.Join(parts, ""); joined != text {
		t.Fatalf("joined parts differ from the text:\nlen %d vs %d", len(joined), len(text))
	}
}

func TestSplitMessageCountsLettersNotBytes(t *testing.T) {
	// 10 Russian letters are 20 bytes. With a limit of 15 characters the
	// line plus "\n" (11 characters) fits; counting bytes would wrongly split it.
	text := "Абвгдежзий\nАбвгдежзий\n"

	parts := splitMessage(text, 15)

	if len(parts) != 2 {
		t.Fatalf("parts = %q, want 2 parts (one line each)", parts)
	}
}
