package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MohamedIlzam/Converge/internal/app"
	"github.com/MohamedIlzam/Converge/internal/reminders"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

func run(ctx context.Context) error {
	conn := os.Getenv("DATABASE_URL")
	if conn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(startup, conn)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := app.Migrate(startup, db); err != nil {
		return err
	}

	service, err := client.DialContext(startup, client.Options{
		HostPort:  os.Getenv("TEMPORAL_ADDRESS"),
		Namespace: os.Getenv("TEMPORAL_NAMESPACE"),
	})
	if err != nil {
		return err
	}
	defer service.Close()
	nexus := worker.New(service, reminders.Queue, worker.Options{WorkerStopTimeout: 10 * time.Second})
	nexus.RegisterWorkflowWithOptions(reminders.DailyCheckIn, workflow.RegisterOptions{Name: reminders.WorkflowName})
	nexus.RegisterActivityWithOptions(func(ctx context.Context, scheduledAt time.Time) error {
		return app.SendDailyNexusCheckIns(ctx, db, scheduledAt)
	}, activity.RegisterOptions{Name: reminders.ActivityName})
	if err := reminders.EnsureSchedule(startup, service.ScheduleClient()); err != nil {
		return err
	}
	if err := nexus.Start(); err != nil {
		return err
	}
	defer nexus.Stop()
	slog.Info("Nexus worker started", "schedule", reminders.ScheduleID)
	<-ctx.Done()
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("Nexus worker stopped", "error", err)
		os.Exit(1)
	}
}
