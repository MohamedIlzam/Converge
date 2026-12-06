package app

import (
	"context"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

const NexusTimeZone = "Asia/Colombo"

// SendDailyNexusCheckIns records each reminder and posts its chat message atomically.
func SendDailyNexusCheckIns(ctx context.Context, db *pgxpool.Pool, scheduledAt time.Time) error {
	location, err := time.LoadLocation(NexusTimeZone)
	if err != nil {
		return err
	}
	localDay := scheduledAt.In(location).Format(time.DateOnly)

	_, err = db.Exec(ctx, `
		WITH reminders AS (
			SELECT p.id, deadlines.summary AS deadlines, quiet.names AS quiet_names
			FROM projects p
			LEFT JOIN LATERAL (
				SELECT string_agg(
					format('• %s (%s) — %s', title, owner,
						CASE WHEN due_date<$1::text::date THEN 'overdue since ' || due_date::text
						     WHEN due_date=$1::text::date THEN 'due today'
						     ELSE 'due tomorrow' END),
					chr(10) ORDER BY due_date>=$1::text::date DESC, due_date,id
				) AS summary
				FROM (
					SELECT t.id,t.title,t.due_date,coalesce(u.name,'Unassigned') AS owner
					FROM tasks t LEFT JOIN students u ON u.id=t.assignee_id
					WHERE t.project_id=p.id AND NOT t.done AND t.due_date<=$1::text::date+1
					ORDER BY t.due_date>=$1::text::date DESC,t.due_date,t.id LIMIT 3
				) items
			) deadlines ON true
			LEFT JOIN LATERAL (
				SELECT string_agg(name, ', ' ORDER BY id) AS names
				FROM (
					SELECT u.id,u.name
					FROM project_members m JOIN students u ON u.id=m.student_id
					LEFT JOIN LATERAL (
						SELECT created_at FROM messages
						WHERE project_id=m.project_id AND author_id=m.student_id
						ORDER BY created_at DESC LIMIT 1
					) last_message ON true
					WHERE m.project_id=p.id AND u.email_verified_at IS NOT NULL
					AND EXISTS (SELECT 1 FROM project_members other WHERE other.project_id=p.id AND other.student_id<>m.student_id)
					AND (
						$1::text::date-(greatest(m.joined_at,last_message.created_at) AT TIME ZONE 'Asia/Colombo')::date
					) IN (7,14,21,28)
					ORDER BY u.id LIMIT 5
				) members
			) quiet ON true
			WHERE p.ends_at>now()
			AND NOT EXISTS (SELECT 1 FROM nexus_daily_checkins c WHERE c.project_id=p.id AND c.local_date=$1::text::date)
			AND (deadlines.summary IS NOT NULL OR quiet.names IS NOT NULL)
		), claimed AS (
			INSERT INTO nexus_daily_checkins (project_id,local_date)
			SELECT id,$1::text::date FROM reminders ORDER BY id ON CONFLICT DO NOTHING
			RETURNING project_id
		)
		INSERT INTO messages (project_id,body)
		SELECT id, concat_ws(chr(10) || chr(10), 'Daily Nexus check-in',
			CASE WHEN deadlines IS NOT NULL THEN deadlines || chr(10) || 'Owners, please update your task or share a blocker.' END,
			CASE WHEN quiet_names IS NOT NULL THEN quiet_names || ' — could you share a quick progress update?' END)
		FROM reminders JOIN claimed ON claimed.project_id=reminders.id`, localDay)
	return err
}
