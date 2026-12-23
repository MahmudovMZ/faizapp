package telegram

import (
	"strings"
	"testing"
	"time"

	"github.com/MahmudovMZ/faizapp/internal/models"
	"github.com/MahmudovMZ/faizapp/internal/service"
)

func TestReportNotSentTextAtNoonAndEvening(t *testing.T) {
	report := &models.DayReport{
		NotSent: []models.ReportRow{
			{SRCode: "SAM-3", FullName: "Сидоров Сидор", Territory: "Розница 1"},
		},
	}

	tests := []struct {
		name   string
		moment time.Time
		header string
	}{
		{
			name:   "12:30 report",
			moment: time.Date(2026, time.December, 7, 12, 30, 0, 0, service.DushanbeTimeZone),
			header: "Не отправили Мерч за 07.12 к 12:30",
		},
		{
			name:   "16:00 report",
			moment: time.Date(2026, time.December, 7, 16, 0, 0, 0, service.DushanbeTimeZone),
			header: "Не отправили Мерч за 07.12 к 16:00",
		},
		{
			// 11:00 UTC is 16:00 in Dushanbe: the header must show Dushanbe time.
			name:   "moment given in UTC",
			moment: time.Date(2026, time.December, 7, 11, 0, 0, 0, time.UTC),
			header: "Не отправили Мерч за 07.12 к 16:00",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := reportNotSentText(report, tt.moment)

			if !strings.HasPrefix(text, tt.header+"\n") {
				t.Fatalf("header = %q, want it to start with %q", text, tt.header)
			}
			if !strings.Contains(text, "SAM-3 Сидоров Сидор Розница 1") {
				t.Fatalf("text does not list SAM-3:\n%s", text)
			}
			for _, unwanted := range []string{"Все отправили", "Опоздание", "Итоговый", "%!"} {
				if strings.Contains(text, unwanted) {
					t.Fatalf("text must not contain %q:\n%s", unwanted, text)
				}
			}
		})
	}
}

func TestNoonReportSentLateText(t *testing.T) {
	// 10:47 in Dushanbe is 05:47 UTC: the text must show Dushanbe time.
	lateAt := time.Date(2026, time.November, 28, 5, 47, 0, 0, time.UTC)

	report := &models.DayReport{
		Late: []models.ReportRow{
			{SRCode: "SAE-4", FullName: "Петров Пётр", Territory: "Розница 2", FirstPhotoAt: &lateAt},
		},
	}
	moment := time.Date(2026, time.November, 28, 12, 30, 0, 0, service.DushanbeTimeZone)

	text := noonReportSentLateText(report, moment)

	for _, want := range []string{
		"Опоздание на 28.11",
		"SAE-4 Петров Пётр Розница 2 10:47",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("text does not contain %q:\n%s", want, text)
		}
	}

	for _, unwanted := range []string{"Опоздавших нет", "Не отправили", "05:47", "%!"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("text must not contain %q:\n%s", unwanted, text)
		}
	}
}

func TestReportTextsEmptyLists(t *testing.T) {
	moment := time.Date(2026, time.November, 5, 12, 30, 0, 0, service.DushanbeTimeZone)

	notSent := reportNotSentText(&models.DayReport{}, moment)
	for _, want := range []string{"Не отправили Мерч за 05.11 к 12:30", "Нарушений нет. Все отправили"} {
		if !strings.Contains(notSent, want) {
			t.Fatalf("not-sent text does not contain %q:\n%s", want, notSent)
		}
	}

	late := noonReportSentLateText(&models.DayReport{}, moment)
	for _, want := range []string{"Опоздание на 05.11", "Опоздавших нет"} {
		if !strings.Contains(late, want) {
			t.Fatalf("late text does not contain %q:\n%s", want, late)
		}
	}
}

func TestEveningReportTotalText(t *testing.T) {
	report := &models.DayReport{
		All: []models.ReportRow{
			{SRCode: "SAM-1", FullName: "Иванов Иван", Territory: "Розница 1", PhotosNum: 9, Merch: 2},
			{SRCode: "SAM-3", FullName: "Сидоров Сидор", Territory: "Розница 1", PhotosNum: 0, Merch: 0},
			{SRCode: "SAM-5", FullName: "", Territory: "Розница 2"},
		},
	}
	moment := time.Date(2026, time.November, 28, 16, 0, 0, 0, service.DushanbeTimeZone)

	text := eveningReportTotalText(report, moment)

	for _, want := range []string{
		"Итоговый отчет по Мерчу за 28.11",
		"SAM-1 Иванов Иван Розница 1 - Отправлено фото:9; Итого Мерч: 2",
		"SAM-3 Сидоров Сидор Розница 1 - Отправлено фото:0; Итого Мерч: 0",
		"SAM-5 Вакантно Розница 2 - Отправлено фото:0; Итого Мерч: 0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("text does not contain %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "Не отправили") || strings.Contains(text, "%!") {
		t.Fatalf("unexpected text:\n%s", text)
	}

	if strings.Index(text, "SAM-1") > strings.Index(text, "SAM-5") {
		t.Fatalf("codes must keep their order:\n%s", text)
	}

	if report.All[2].FullName != "" {
		t.Fatalf("the text must not change the report data, FullName = %q", report.All[2].FullName)
	}
}

func TestMonthReportText(t *testing.T) {
	rows := []models.ReportRow{
		{SRCode: "SAM-1", FullName: "Иванов Иван", Merch: 41},
		{SRCode: "SAM-5", FullName: "", Merch: 0},
	}
	// 20:00 UTC on 30 November is already 1 December in Dushanbe.
	moment := time.Date(2026, time.November, 30, 20, 0, 0, 0, time.UTC)

	text := monthReportText(rows, moment)

	for _, want := range []string{
		"Мерчендайзинг с 01.12 по 01.12",
		"SAM-1 Иванов Иван - Итого Мерч: 41",
		"SAM-5 Вакантно - Итого Мерч: 0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("text does not contain %q:\n%s", want, text)
		}
	}

	if strings.Index(text, "SAM-1") > strings.Index(text, "SAM-5") {
		t.Fatalf("codes must keep their order:\n%s", text)
	}
}

func TestMonthReportTextMiddleOfMonth(t *testing.T) {
	moment := time.Date(2026, time.November, 28, 16, 0, 0, 0, service.DushanbeTimeZone)

	text := monthReportText(nil, moment)

	if !strings.HasPrefix(text, "Мерчендайзинг с 01.11 по 28.11\n") {
		t.Fatalf("header = %q, want it to start with the period 01.11 - 28.11", text)
	}
}
