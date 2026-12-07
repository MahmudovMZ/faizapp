package telegram

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/MahmudovMZ/faizapp/internal/models"
	"github.com/MahmudovMZ/faizapp/internal/service"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

type ReportSchedulerStore interface {
	GetApprovedTgIDByRole(ctx context.Context, role string) ([]int64, error)
	GetDispatcherCandidates(ctx context.Context) ([]models.User, error)
	IsReportSent(ctx context.Context, day string, kind string) (bool, error)
	MarkReportSent(ctx context.Context, day string, kind string) error
	IsPhotoQueueEmpty(ctx context.Context) (bool, error)
}

type ReportScheduler struct {
	bot     *tgbotapi.BotAPI
	reports *service.ReportService
	store   ReportSchedulerStore
	adminID int64
}

func NewReportScheduler(bot *tgbotapi.BotAPI, reports *service.ReportService, store ReportSchedulerStore, adminID int64) *ReportScheduler {
	return &ReportScheduler{
		bot:     bot,
		reports: reports,
		store:   store,
		adminID: adminID,
	}
}

type scheduleReport struct {
	kind   string
	hour   int
	minute int
	role   []string
}

var schedule = []scheduleReport{
	{"noon", 12, 30, []string{models.RoleDispatcherMerch}},
	{"evening", 16, 0, []string{models.RoleDispatcherMerch}},
	{"month", 16, 0, []string{models.RoleDispatcherMerch, models.RoleDispatcherAnalytics}},
}

func splitMessage(text string, limit int) []string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var parts []string
	var b strings.Builder
	size := 0

	for _, line := range lines {
		lineSize := utf8.RuneCountInString(line) + 1
		if size+lineSize > limit && size > 0 {
			parts = append(parts, b.String())
			b.Reset()
			size = 0
		}
		b.WriteString(line)
		b.WriteString("\n")
		size += lineSize

	}
	if size > 0 {
		parts = append(parts, b.String())
	}

	return parts
}
