package reminders

import (
	"context"
	"errors"
	"time"

	"github.com/MohamedIlzam/Converge/internal/app"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

const (
	Queue        = "converge-nexus"
	ScheduleID   = "converge-nexus-daily-check-in"
	WorkflowName = "NexusDailyCheckIn"
	ActivityName = "PostDailyNexusCheckIns"
)

func DailyCheckIn(ctx workflow.Context) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout:    45 * time.Second,
		ScheduleToCloseTimeout: 10 * time.Minute,
		RetryPolicy:            &temporal.RetryPolicy{MaximumAttempts: 5},
	})
	return workflow.ExecuteActivity(ctx, ActivityName, workflow.Now(ctx)).Get(ctx, nil)
}

// EnsureSchedule creates the schedule once. Temporal keeps the schedule when workers restart.
func EnsureSchedule(ctx context.Context, schedules client.ScheduleClient) error {
	_, err := schedules.Create(ctx, client.ScheduleOptions{
		ID: ScheduleID,
		Spec: client.ScheduleSpec{
			TimeZoneName: app.NexusTimeZone,
			Calendars: []client.ScheduleCalendarSpec{{
				Hour:   []client.ScheduleRange{{Start: 9}},
				Minute: []client.ScheduleRange{{Start: 0}},
			}},
		},
		Action: &client.ScheduleWorkflowAction{
			ID:                       ScheduleID,
			TaskQueue:                Queue,
			Workflow:                 WorkflowName,
			WorkflowExecutionTimeout: 15 * time.Minute,
		},
		Overlap:       enums.SCHEDULE_OVERLAP_POLICY_SKIP,
		CatchupWindow: time.Hour,
	})
	if errors.Is(err, temporal.ErrScheduleAlreadyRunning) {
		return nil
	}
	return err
}
