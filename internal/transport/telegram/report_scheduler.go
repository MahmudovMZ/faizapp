package telegram

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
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

type MessageSender interface {
	Send(tgbotapi.Chattable) (tgbotapi.Message, error)
}

type ReportScheduler struct {
	bot     MessageSender
	reports *service.ReportService
	store   ReportSchedulerStore
	adminID int64
}

func NewReportScheduler(bot MessageSender, reports *service.ReportService, store ReportSchedulerStore, adminID int64) *ReportScheduler {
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

func (s *ReportScheduler) check(ctx context.Context, now time.Time) {
	inDushanbe := now.In(service.DushanbeTimeZone)
	y, m, d := inDushanbe.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, service.DushanbeTimeZone)
	yesterday := today.AddDate(0, 0, -1)

	for _, day := range []time.Time{yesterday, today} {
		if day.Weekday() == time.Sunday {
			continue
		}

		dayKey := day.Format("2006-01-02")

		for _, report := range schedule {
			dy, dm, dd := day.Date()
			due := time.Date(dy, dm, dd, report.hour, report.minute, 0, 0, service.DushanbeTimeZone)

			if now.Before(due) {
				continue
			}

			sent, err := s.store.IsReportSent(ctx, dayKey, report.kind)
			if err != nil {
				log.Printf("[REPORTS] check %s %s: %v", report.kind, dayKey, err)
				continue
			}
			if sent {
				continue
			}

			late := now.After(due.Add(2 * time.Minute))
			if late {
				empty, err := s.store.IsPhotoQueueEmpty(ctx)
				if err != nil || !empty {
					continue
				}
			}

			missed := !day.Equal(today)
			s.sendReport(ctx, report, due, dayKey, missed)
		}
	}
}

func (s *ReportScheduler) sendReport(ctx context.Context, report scheduleReport, due time.Time, dayKey string, missed bool) {
	var msgLines []string
	switch report.kind {
	case "noon":
		dayReport, err := s.reports.DailyReport(ctx, due)
		if err != nil {
			log.Printf("[REPORTS] sendReport: %v", err)
			return
		}
		msgLines = append(msgLines, reportNotSentText(dayReport, due), noonReportSentLateText(dayReport, due))

	case "evening":
		dayReport, err := s.reports.DailyReport(ctx, due)
		if err != nil {
			log.Printf("[REPORTS] sendReport: %v", err)
			return
		}
		msgLines = append(msgLines, reportNotSentText(dayReport, due), eveningReportTotalText(dayReport, due))

	case "month":
		monthRows, err := s.reports.MonthToDateMerch(ctx, due)
		if err != nil {
			log.Printf("[REPORTS] sendReport: %v", err)
			return
		}

		msgLines = append(msgLines, monthReportText(monthRows, due))
	default:
		log.Printf("[REPORTS] unknown report kind %q", report.kind)
		return
	}

	if missed {
		day := due.In(service.DushanbeTimeZone).Format("02.01")
		msgLines[0] = fmt.Sprintf("Пропущенный отчёт за %s\n", day) + msgLines[0]
	}

	var receivers []int64

	for _, role := range report.role {
		iIDs, err := s.store.GetApprovedTgIDByRole(ctx, role)
		if err != nil {
			log.Printf("[REPORTS] sendReport: %v", err)
			return
		}
		receivers = append(receivers, iIDs...)
	}

	if len(receivers) == 0 {
		receivers = append(receivers, s.adminID)
		var b strings.Builder
		fmt.Fprintf(&b, "Нет получателей с ролью %s\n", strings.Join(report.role, ", "))

		candidates, err := s.store.GetDispatcherCandidates(ctx)
		if err != nil {
			log.Printf("[REPORTS] dispatcher candidates: %v", err)
		}
		if len(candidates) == 0 {
			b.WriteString("Пользователей с ролью «Диспетчер» нет\n")
		}
		for _, user := range candidates {
			role := ""
			if user.Role != nil {
				role = *user.Role
			}
			fmt.Fprintf(&b, "%s — %s — %s\n", user.FullName, role, user.Status)
		}
		b.WriteString("\n")
		msgLines[0] = b.String() + msgLines[0]
	}

	delivered := 0
	for _, tgID := range receivers {
		ok := true
		for _, text := range msgLines {
			if err := s.sendLong(tgID, text); err != nil {
				log.Printf("[REPORTS] send %s %s to %d: %v", report.kind, dayKey, tgID, err)
				ok = false
				break
			}
		}
		if ok {
			delivered++
		}
	}
	if delivered == 0 {
		log.Printf("[REPORTS] %s %s reached nobody, will retry", report.kind, dayKey)
		return
	}
	if err := s.store.MarkReportSent(ctx, dayKey, report.kind); err != nil {
		log.Printf("[REPORTS] mark %s %s sent: %v", report.kind, dayKey, err)
	}

}

func (s *ReportScheduler) sendLong(tgId int64, text string) error {
	parts := splitMessage(text, 4000)
	for _, part := range parts {
		_, err := s.bot.Send(tgbotapi.NewMessage(tgId, part))
		if err != nil {
			return fmt.Errorf("[REPORTS] sendLong: %w", err)
		}
	}

	return nil
}

func (s *ReportScheduler) Run(ctx context.Context) {
	ctx1, cancel1 := context.WithTimeout(ctx, time.Minute)
	s.check(ctx1, time.Now())
	cancel1()
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ctx2, cancel2 := context.WithTimeout(ctx, time.Minute)
			s.check(ctx2, time.Now())
			cancel2()
		case <-ctx.Done():
			return
		}
	}

}
