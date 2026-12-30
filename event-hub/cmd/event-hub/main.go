package main

import (
	"context"
	"crypto/rand"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/unrealm-ai/kikonow/event-hub/database/postgres"
	"github.com/unrealm-ai/kikonow/event-hub/internal/app"
	"github.com/unrealm-ai/kikonow/event-hub/internal/channel"
	"github.com/unrealm-ai/kikonow/event-hub/internal/scheduler"
)

var version = "dev"

func main() {
	logger := app.NewLogger().With("version", version, "instance_id", rand.Text(), "process_pid", os.Getpid())
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		logger.Error("configuration invalid; check EVENT_HUB settings", "event", "config.failed", "reason", err.Error())
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if len(os.Args) == 2 && os.Args[1] == "migrate" {
		if err := app.MigrateOnce(ctx, cfg, postgres.Files(), logger); err != nil {
			logger.Error("migration failed", app.ErrorAttrs(err)...)
			os.Exit(1)
		}
		return
	}
	if err := app.Run(ctx, cfg, postgres.Files(), func(termLogger *slog.Logger) (app.Work, error) {
		return newWork(cfg.Election.DSN, termLogger)
	}, logger); err != nil {
		logger.Error("event hub exited", append([]any{"event", "process.failed", "exit_code", 1}, app.ErrorAttrs(err)...)...)
		os.Exit(1) // Also terminates workers that exceeded the shutdown budget.
	}
	// This context can only receive a process signal; its cause never contains user input.
	if cause := context.Cause(ctx); cause != nil {
		logger.Info("event hub stopped", "event", "process.stopped", "exit_code", 0, "reason", cause.Error())
	}
}

func newWork(dsn string, logger *slog.Logger) (app.Work, error) {
	channels, err := channel.FromEnvironment(os.Getenv, logger)
	if err != nil {
		logger.Error("channel configuration invalid", "event", "config.failed")
		return nil, err
	}
	var work app.Work
	if channels != nil {
		channels.DeliveryWakeDSN = dsn
		work = app.WorkGroup{
			channels,
			app.Supervise("shared_group_history", &channel.SharedGroupHistoryWorker{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}, logger),
			app.Supervise("feishu_permission_checks", &channel.FeishuPermissionWorker{Backend: channels.Backend, Logger: logger}, logger),
			app.Supervise("wecom_permission_health", &channel.WecomPermissionWorker{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}, logger),
			app.Supervise("wecom_group_refresh", &channel.WecomGroupRefreshWorker{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}, logger),
			app.Supervise("task_reports", &scheduler.TaskReports{Backend: channels.Backend, Logger: logger}, logger),
			app.Supervise("model_usage", &scheduler.ModelUsage{Backend: channels.Backend, Logger: logger}, logger),
			app.Supervise("triggers", &scheduler.Triggers{Backend: channels.Backend, Logger: logger}, logger),
			app.Supervise("human_notices", &channel.HumanNotices{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}, logger),
			app.Supervise("trigger_notifications", &channel.TriggerNotifications{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}, logger),
			app.Supervise("trigger_notification_contexts", &channel.TriggerNotificationContexts{TriggerNotifications: channel.TriggerNotifications{Backend: channels.Backend, Lookup: channels.Current, Logger: logger}}, logger),
		}
	}
	return work, nil
}
