package telegram

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// fakeSender stands in for the Telegram bot and remembers every message.
type fakeSender struct {
	sent []tgbotapi.MessageConfig

	// failFor makes Send fail for these chat ids.
	failFor map[int64]bool
}

func (f *fakeSender) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	msg, ok := c.(tgbotapi.MessageConfig)
	if !ok {
		return tgbotapi.Message{}, errors.New("unexpected message type")
	}
	if f.failFor[msg.ChatID] {
		return tgbotapi.Message{}, errors.New("telegram: chat not found")
	}

	f.sent = append(f.sent, msg)
	return tgbotapi.Message{}, nil
}

// textsTo returns the texts sent to one chat, in order.
func (f *fakeSender) textsTo(chatID int64) []string {
	var texts []string
	for _, msg := range f.sent {
		if msg.ChatID == chatID {
			texts = append(texts, msg.Text)
		}
	}
	return texts
}

// The real bot must fit the sender the scheduler asks for.
var _ MessageSender = (*tgbotapi.BotAPI)(nil)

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

func TestSendLongShortText(t *testing.T) {
	bot := &fakeSender{}
	scheduler := &ReportScheduler{bot: bot}

	if err := scheduler.sendLong(42, "Итоговый отчет\nSAM-1 Иванов\n"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	texts := bot.textsTo(42)
	if len(texts) != 1 || texts[0] != "Итоговый отчет\nSAM-1 Иванов\n" {
		t.Fatalf("sent %q, want one message with the whole text", texts)
	}
}

func TestSendLongSplitsALongText(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 120; i++ {
		b.WriteString("SAM-1 Иванов Иван Розница 1 - Отправлено фото:9; Итого Мерч: 2\n")
	}
	text := b.String()

	bot := &fakeSender{}
	scheduler := &ReportScheduler{bot: bot}

	if err := scheduler.sendLong(42, text); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	texts := bot.textsTo(42)
	if len(texts) < 2 {
		t.Fatalf("sent %d messages, want the long text split", len(texts))
	}
	for i, part := range texts {
		if n := utf8.RuneCountInString(part); n > 4096 {
			t.Fatalf("message %d has %d characters, more than Telegram allows", i, n)
		}
	}
	if strings.Join(texts, "") != text {
		t.Fatal("the messages together differ from the text")
	}
}

func TestSendLongReturnsTheSendError(t *testing.T) {
	bot := &fakeSender{failFor: map[int64]bool{42: true}}
	scheduler := &ReportScheduler{bot: bot}

	err := scheduler.sendLong(42, "text\n")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("error = %v, want the Telegram error", err)
	}
}
