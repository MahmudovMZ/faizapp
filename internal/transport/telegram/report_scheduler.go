package telegram

import (
	"context"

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
