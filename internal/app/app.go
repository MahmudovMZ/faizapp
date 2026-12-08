package app

import (
	"context"
	"log"

	"github.com/MahmudovMZ/faizapp/internal/config"
	"github.com/MahmudovMZ/faizapp/internal/polling"
	"github.com/MahmudovMZ/faizapp/internal/repository/postgres"
	"github.com/MahmudovMZ/faizapp/internal/service"
	"github.com/MahmudovMZ/faizapp/internal/transport/telegram"
	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func Run(cfg config.Config, pool *pgxpool.Pool) error {
	log.Println("Starting app")

	repo := postgres.NewFaizAppRepo(pool)
	userService := service.NewUserService(repo)
	photoService := service.NewPhotoService(repo)
	jobService := service.NewPhotoJobService(repo, cfg.Bot.PhotoTimeout*2)
	bot, err := tgbotapi.NewBotAPI(cfg.Bot.Token)
	reportService := service.NewReportService(repo)
	if err != nil {
		return err
	}
	scheduler := telegram.NewReportScheduler(bot, reportService, repo, cfg.Bot.AdminTGID)
	//bot.Debug = true

	go scheduler.Run(context.Background())

	switch cfg.Bot.BotMode {
	case "polling":
		polling.StartPolling(bot, userService, photoService, jobService, cfg.Bot.AdminTGID, cfg.Bot.PhotoTimeout, cfg.Bot.PhotoWorkers)
	}

	return nil
}
