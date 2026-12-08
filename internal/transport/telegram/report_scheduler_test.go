package telegram

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/MahmudovMZ/faizapp/internal/models"
	"github.com/MahmudovMZ/faizapp/internal/service"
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

// fakeReportData stands in for the report queries of the service.
type fakeReportData struct{}

func (fakeReportData) PhotoReportByPeriod(_ context.Context, _ time.Time, _ time.Time) ([]models.ReportRow, error) {
	return []models.ReportRow{
		{SRCode: "SAM-1", FullName: "Иванов Иван", Territory: "Розница 1", PhotosNum: 4, PhotoPerUnit: 4, LateAfter: 37800},
		{SRCode: "SAM-2", FullName: "Петров Пётр", Territory: "Розница 1", PhotosNum: 0, PhotoPerUnit: 4, LateAfter: 37800},
	}, nil
}

func (fakeReportData) MonthlyReportByPeriod(_ context.Context, _ time.Time, _ time.Time) ([]models.ReportRow, error) {
	return []models.ReportRow{
		{SRCode: "SAM-1", FullName: "Иванов Иван", PhotosNum: 8, PhotoPerUnit: 4},
	}, nil
}

// fakeSchedulerStore stands in for the database calls of the scheduler.
type fakeSchedulerStore struct {
	receivers  map[string][]int64
	candidates []models.User
	sent       map[string]bool // "2026-12-08 noon"
	queueEmpty bool

	marked []string
}

func (f *fakeSchedulerStore) GetApprovedTgIDByRole(_ context.Context, role string) ([]int64, error) {
	return f.receivers[role], nil
}

func (f *fakeSchedulerStore) GetDispatcherCandidates(_ context.Context) ([]models.User, error) {
	return f.candidates, nil
}

func (f *fakeSchedulerStore) IsReportSent(_ context.Context, day string, kind string) (bool, error) {
	return f.sent[day+" "+kind], nil
}

func (f *fakeSchedulerStore) MarkReportSent(_ context.Context, day string, kind string) error {
	if f.sent == nil {
		f.sent = map[string]bool{}
	}
	f.sent[day+" "+kind] = true
	f.marked = append(f.marked, day+" "+kind)
	return nil
}

func (f *fakeSchedulerStore) IsPhotoQueueEmpty(_ context.Context) (bool, error) {
	return f.queueEmpty, nil
}

const (
	merchID     int64 = 1001
	analyticsID int64 = 1002
	adminID     int64 = 9999
)

func newTestScheduler(store *fakeSchedulerStore) (*ReportScheduler, *fakeSender) {
	bot := &fakeSender{}
	reports := service.NewReportService(fakeReportData{})
	return NewReportScheduler(bot, reports, store, adminID), bot
}

func bothDispatchers() map[string][]int64 {
	return map[string][]int64{
		models.RoleDispatcherMerch:     {merchID},
		models.RoleDispatcherAnalytics: {analyticsID},
	}
}

func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, service.DushanbeTimeZone)
}

func TestCheckBeforeNoonSendsNothing(t *testing.T) {
	// Tuesday 8 December 12:29; Monday the 7th is already marked done.
	store := &fakeSchedulerStore{
		receivers:  bothDispatchers(),
		queueEmpty: true,
		sent:       map[string]bool{"2026-12-07 noon": true, "2026-12-07 evening": true, "2026-12-07 month": true},
	}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(8, 12, 29))

	if len(bot.sent) != 0 || len(store.marked) != 0 {
		t.Fatalf("sent %d messages and marked %v before 12:30, want nothing", len(bot.sent), store.marked)
	}
}

func TestCheckSendsNoonReportToMerchDispatcher(t *testing.T) {
	store := &fakeSchedulerStore{
		receivers:  bothDispatchers(),
		queueEmpty: true,
		sent:       map[string]bool{"2026-12-07 noon": true, "2026-12-07 evening": true, "2026-12-07 month": true},
	}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(8, 12, 30))

	texts := bot.textsTo(merchID)
	if len(texts) != 2 {
		t.Fatalf("merch dispatcher got %d messages, want 2 (not sent + late): %q", len(texts), texts)
	}
	if !strings.HasPrefix(texts[0], "Не отправили Мерч за 08.12 к 12:30") || !strings.HasPrefix(texts[1], "Опоздание на 08.12") {
		t.Fatalf("unexpected noon messages: %q", texts)
	}
	if strings.Contains(texts[0], "Пропущенный") {
		t.Fatalf("today's report is marked as missed: %q", texts[0])
	}
	if got := bot.textsTo(analyticsID); len(got) != 0 {
		t.Fatalf("analytics got the noon report: %q", got)
	}
	if len(store.marked) != 1 || store.marked[0] != "2026-12-08 noon" {
		t.Fatalf("marked %v, want only 2026-12-08 noon", store.marked)
	}

	// A minute later nothing is sent again.
	scheduler.check(context.Background(), at(8, 12, 31))
	if len(bot.sent) != 2 {
		t.Fatalf("the noon report was sent again: %d messages in total", len(bot.sent))
	}
}

func TestCheckAt16SendsEveningAndMonthReports(t *testing.T) {
	store := &fakeSchedulerStore{
		receivers:  bothDispatchers(),
		queueEmpty: true,
		sent: map[string]bool{
			"2026-12-07 noon": true, "2026-12-07 evening": true, "2026-12-07 month": true,
			"2026-12-08 noon": true,
		},
	}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(8, 16, 0))

	merch := strings.Join(bot.textsTo(merchID), "\n---\n")
	for _, want := range []string{"Не отправили Мерч за 08.12 к 16:00", "Итоговый отчет по Мерчу за 08.12", "Мерчендайзинг с 01.12 по 08.12"} {
		if !strings.Contains(merch, want) {
			t.Fatalf("merch dispatcher did not get %q:\n%s", want, merch)
		}
	}

	analytics := bot.textsTo(analyticsID)
	if len(analytics) != 1 || !strings.HasPrefix(analytics[0], "Мерчендайзинг с 01.12 по 08.12") {
		t.Fatalf("analytics got %q, want only the month report", analytics)
	}
	if !strings.Contains(analytics[0], "SAM-1 Иванов Иван - Итого Мерч: 2") {
		t.Fatalf("month report has the wrong merch:\n%s", analytics[0])
	}

	if len(store.marked) != 2 {
		t.Fatalf("marked %v, want evening and month for the 8th", store.marked)
	}
}

func TestCheckSendsMissedReportForYesterday(t *testing.T) {
	// The bot was off all of Monday afternoon and starts on Tuesday at 09:00.
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: true}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(8, 9, 0))

	texts := bot.textsTo(merchID)
	if len(texts) == 0 {
		t.Fatal("no missed report was sent")
	}
	if !strings.HasPrefix(texts[0], "Пропущенный отчёт за 07.12\n") {
		t.Fatalf("first message = %q, want the missed header for 07.12", texts[0])
	}
	if !strings.Contains(strings.Join(texts, "\n"), "Не отправили Мерч за 07.12 к 12:30") {
		t.Fatalf("yesterday's report is not built for yesterday: %q", texts)
	}
	for _, kind := range []string{"noon", "evening", "month"} {
		if !store.sent["2026-12-07 "+kind] {
			t.Fatalf("yesterday's %s report is not marked sent", kind)
		}
	}
	for key := range store.sent {
		if strings.HasPrefix(key, "2026-12-08") {
			t.Fatalf("today's report %s was sent at 09:00", key)
		}
	}
}

func TestCheckWaitsForTheQueueWhenLate(t *testing.T) {
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: false}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(8, 9, 0))

	if len(bot.sent) != 0 || len(store.marked) != 0 {
		t.Fatalf("a late report was sent while photos are still in the queue")
	}

	store.queueEmpty = true
	scheduler.check(context.Background(), at(8, 9, 1))

	if len(bot.sent) == 0 {
		t.Fatal("the late report was not sent after the queue emptied")
	}
}

func TestCheckSkipsSundayButSendsMissedSaturday(t *testing.T) {
	// Sunday 6 December 17:00; Saturday the 5th was not sent.
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: true}
	scheduler, bot := newTestScheduler(store)

	scheduler.check(context.Background(), at(6, 17, 0))

	for key := range store.sent {
		if strings.HasPrefix(key, "2026-12-06") {
			t.Fatalf("a Sunday report was sent: %s", key)
		}
	}
	if !store.sent["2026-12-05 evening"] {
		t.Fatal("the missed Saturday report was not sent on Sunday")
	}
	if !strings.HasPrefix(bot.textsTo(merchID)[0], "Пропущенный отчёт за 05.12") {
		t.Fatalf("Saturday's report is not marked as missed: %q", bot.textsTo(merchID)[0])
	}
}

func TestSendReportWithoutReceiversGoesToAdmin(t *testing.T) {
	merch := models.RoleDispatcherMerch
	store := &fakeSchedulerStore{
		receivers:  map[string][]int64{},
		queueEmpty: true,
		candidates: []models.User{{FullName: "Сидорова Анна", Role: &merch, Status: "pending"}},
	}
	scheduler, bot := newTestScheduler(store)

	scheduler.sendReport(context.Background(), schedule[0], at(8, 12, 30), "2026-12-08", false)

	texts := bot.textsTo(adminID)
	if len(texts) != 2 {
		t.Fatalf("admin got %d messages, want the 2 noon messages", len(texts))
	}
	for _, want := range []string{
		"Нет получателей с ролью " + models.RoleDispatcherMerch,
		"Сидорова Анна — " + models.RoleDispatcherMerch + " — pending",
		"Не отправили Мерч за 08.12 к 12:30",
	} {
		if !strings.Contains(texts[0], want) {
			t.Fatalf("admin message does not contain %q:\n%s", want, texts[0])
		}
	}
	if !store.sent["2026-12-08 noon"] {
		t.Fatal("the report sent to the admin was not marked, the admin would get it every minute")
	}
}

func TestSendReportNotMarkedWhenNobodyGotIt(t *testing.T) {
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: true}
	scheduler, bot := newTestScheduler(store)
	bot.failFor = map[int64]bool{merchID: true}

	scheduler.sendReport(context.Background(), schedule[0], at(8, 12, 30), "2026-12-08", false)

	if len(store.marked) != 0 {
		t.Fatalf("marked %v although nobody got the report", store.marked)
	}
}

func TestSendReportMarkedWhenOneOfTwoGotIt(t *testing.T) {
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: true}
	scheduler, bot := newTestScheduler(store)
	bot.failFor = map[int64]bool{merchID: true}

	// The month report goes to both roles; the merch dispatcher fails.
	scheduler.sendReport(context.Background(), schedule[2], at(8, 16, 0), "2026-12-08", false)

	if len(bot.textsTo(analyticsID)) != 1 {
		t.Fatal("analytics did not get the month report after the merch dispatcher failed")
	}
	if !store.sent["2026-12-08 month"] {
		t.Fatal("the month report is not marked although analytics got it")
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	store := &fakeSchedulerStore{receivers: bothDispatchers(), queueEmpty: true}
	scheduler, _ := newTestScheduler(store)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the bot is already shutting down

	done := make(chan struct{})
	go func() {
		scheduler.Run(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after the context was cancelled")
	}
}
