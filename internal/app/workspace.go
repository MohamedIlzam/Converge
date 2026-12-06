package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type roomMember struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	University string   `json:"university"`
	Skills     []string `json:"skills"`
}

type chatMessage struct {
	ID        int64     `json:"id"`
	Author    string    `json:"author"`
	Nexus     bool      `json:"nexus"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type task struct {
	ID                  int64   `json:"id"`
	Title               string  `json:"title"`
	AssigneeID          *int64  `json:"assigneeId"`
	MilestoneID         *int64  `json:"milestoneId"`
	DueDate             *string `json:"dueDate"`
	RequiredSkill       string  `json:"requiredSkill"`
	SuggestedAssigneeID *int64  `json:"suggestedAssigneeId"`
	Done                bool    `json:"done"`
}

type milestone struct {
	ID      int64   `json:"id"`
	Title   string  `json:"title"`
	DueDate *string `json:"dueDate"`
	Done    bool    `json:"done"`
}

type sharedLink struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

func (s *server) workspaceRoutes(r chi.Router) {
	r.Get("/", handle(s.workspace))
	r.Get("/messages", handle(s.messages))
	r.Post("/messages", handle(s.postMessage))
	r.Post("/tasks", handle(s.createTask))
	r.Put("/tasks/{itemID}", handle(s.updateTask))
	r.Put("/tasks/{itemID}/assignee", handle(s.assignTask))
	r.Post("/milestones", handle(s.createMilestone))
	r.Put("/milestones/{itemID}", handle(s.updateMilestone))
	r.Post("/links", handle(s.addLink))
}

type room struct {
	id     int64
	member student
	leader bool
	open   bool
}

func (s *server) enterRoom(r *http.Request) (room, error) {
	var a room
	user, err := s.verifiedStudent(r)
	if err != nil {
		return a, err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return a, err
	}
	a.id, a.member = id, user
	err = s.db.QueryRow(r.Context(), `SELECT p.leader_id=$2,p.ends_at>now() FROM projects p
		JOIN project_members m ON m.project_id=p.id WHERE p.id=$1 AND m.student_id=$2`, id, user.ID).Scan(&a.leader, &a.open)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, failure{404, "Workspace not found."}
	}
	return a, err
}

func (a room) canWrite() error {
	if !a.open {
		return failure{409, "This project has ended. Its workspace is read-only."}
	}
	return nil
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func readList[T any](ctx context.Context, db queryer, query string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.AppendRows([]T{}, rows, pgx.RowToStructByPos[T])
}

func (s *server) workspace(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	members, err := readList[roomMember](ctx, s.db, `SELECT u.id,u.name,u.university,u.skills FROM project_members m
		JOIN students u ON u.id=m.student_id WHERE m.project_id=$1 ORDER BY m.joined_at,u.id`, a.id)
	if err != nil {
		return err
	}
	tasks, err := readList[task](ctx, s.db, `
		SELECT t.id,t.title,t.assignee_id,t.milestone_id,t.due_date::text,t.required_skill,suggested.id,t.done
		FROM tasks t LEFT JOIN LATERAL (
			SELECT u.id FROM project_members m JOIN students u ON u.id=m.student_id
			WHERE m.project_id=t.project_id AND EXISTS (
				SELECT 1 FROM unnest(u.skills) AS skill WHERE lower(skill)=lower(t.required_skill)
			)
			ORDER BY (
				SELECT count(*) FROM tasks active WHERE active.project_id=t.project_id AND active.assignee_id=u.id AND NOT active.done
			), u.id
			LIMIT 1
		) suggested ON t.assignee_id IS NULL AND NOT t.done AND t.required_skill<>''
		WHERE t.project_id=$1 ORDER BY t.done,t.due_date,t.id`, a.id)
	if err != nil {
		return err
	}
	milestones, err := readList[milestone](ctx, s.db, "SELECT id,title,due_date::text,done FROM milestones WHERE project_id=$1 ORDER BY done,due_date,id", a.id)
	if err != nil {
		return err
	}
	links, err := readList[sharedLink](ctx, s.db, "SELECT id,title,url FROM project_links WHERE project_id=$1 ORDER BY id DESC", a.id)
	if err != nil {
		return err
	}
	respond(w, 200, map[string]any{"members": members, "tasks": tasks, "milestones": milestones, "links": links})
	return nil
}

func (s *server) messages(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	var before int64
	if value := r.URL.Query().Get("before"); value != "" {
		before, err = strconv.ParseInt(value, 10, 64)
		if err != nil || before < 1 {
			return failure{400, "Invalid message cursor."}
		}
	}
	messages, err := readList[chatMessage](r.Context(), s.db, `
		SELECT id,author,nexus,body,created_at FROM (
			SELECT m.id,coalesce(u.name,'Nexus') AS author,m.author_id IS NULL AS nexus,m.body,m.created_at
			FROM messages m LEFT JOIN students u ON u.id=m.author_id
			WHERE m.project_id=$1 AND ($2::bigint=0 OR m.id<$2) ORDER BY m.id DESC LIMIT 50
		) recent ORDER BY id`, a.id, before)
	if err != nil {
		return err
	}
	respond(w, 200, messages)
	return nil
}

func (s *server) postMessage(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	var input struct {
		Body string `json:"body"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	body := strings.TrimSpace(input.Body)
	if !validText(body, 1, 2000) {
		return failure{400, "Messages must contain 1 to 2,000 characters."}
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Serialize chat writes within a room so Nexus cooldown is safe across concurrent requests.
		p, err := lockProject(ctx, tx, a.id)
		if err != nil {
			return err
		}
		if !p.open {
			return failure{409, "This project has ended. Its workspace is read-only."}
		}
		if _, err := tx.Exec(ctx, "INSERT INTO messages (project_id,author_id,body) VALUES ($1,$2,$3)", a.id, a.member.ID, body); err != nil {
			return err
		}
		return nexusCheckIn(ctx, tx, a.id, body)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func nexusCheckIn(ctx context.Context, tx pgx.Tx, id int64, body string) error {
	fields := strings.FieldsFunc(strings.ToLower(body), func(r rune) bool {
		return r != '@' && (r < 'a' || r > 'z')
	})
	mentioned := false
	for _, field := range fields {
		if field == "@nexus" {
			mentioned = true
			break
		}
	}
	var overdue, unassigned, open int
	if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE NOT done AND due_date<(now() AT TIME ZONE 'Asia/Colombo')::date),
		count(*) FILTER (WHERE NOT done AND assignee_id IS NULL), count(*) FILTER (WHERE NOT done)
		FROM tasks WHERE project_id=$1`, id).Scan(&overdue, &unassigned, &open); err != nil {
		return err
	}

	var coolingDown bool
	interval := "24 hours"
	if mentioned {
		interval = "30 seconds"
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM messages WHERE project_id=$1 AND author_id IS NULL
		AND created_at>now()-$2::interval)`, id, interval).Scan(&coolingDown); err != nil {
		return err
	}
	if coolingDown {
		return nil
	}
	inactive, err := readList[roomMember](ctx, tx, `
		SELECT u.id,u.name,u.university,u.skills FROM project_members m
		JOIN students u ON u.id=m.student_id
		WHERE m.project_id=$1 AND m.joined_at<now()-interval '7 days'
		AND NOT EXISTS (SELECT 1 FROM messages recent
			WHERE recent.project_id=m.project_id AND recent.author_id=m.student_id
			AND recent.created_at>=now()-interval '7 days')
		ORDER BY u.id LIMIT 5`, id)
	if err != nil {
		return err
	}
	if !mentioned && overdue == 0 && len(inactive) == 0 {
		return nil
	}
	reply := fmt.Sprintf("Team check-in · Open tasks: %d · Overdue: %d · Unassigned: %d.", open, overdue, unassigned)
	if overdue > 0 {
		reply += " Can owners update overdue tasks or flag a blocker?"
	} else if unassigned > 0 {
		reply += " Pick an owner for the next unassigned task in the team board."
	}
	if len(inactive) > 0 {
		names := make([]string, 0, len(inactive))
		for _, student := range inactive {
			names = append(names, student.Name)
		}
		reply += " " + strings.Join(names, ", ") + " — could you share a progress update when you can?"
	}
	_, err = tx.Exec(ctx, "INSERT INTO messages (project_id,body) VALUES ($1,$2)", id, reply)
	return err
}

type planningInput struct {
	Title   string `json:"title"`
	DueDate string `json:"dueDate"`
}

func (p *planningInput) validate() error {
	p.Title = strings.TrimSpace(p.Title)
	if !validText(p.Title, 2, 100) {
		return failure{400, "Use a title between 2 and 100 characters."}
	}
	if p.DueDate != "" {
		date, err := time.Parse(time.DateOnly, p.DueDate)
		if err != nil || date.Year() < 1 {
			return failure{400, "Enter a valid due date."}
		}
	}
	return nil
}

func (s *server) createTask(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	var input struct {
		planningInput
		AssigneeID    *int64 `json:"assigneeId"`
		MilestoneID   *int64 `json:"milestoneId"`
		RequiredSkill string `json:"requiredSkill"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}
	input.RequiredSkill = strings.TrimSpace(input.RequiredSkill)
	if !validText(input.RequiredSkill, 0, 32) {
		return failure{400, "The required skill can have at most 32 characters."}
	}
	var id int64
	err = s.db.QueryRow(r.Context(), `INSERT INTO tasks (project_id,title,due_date,assignee_id,milestone_id,required_skill)
		SELECT $1,$2,nullif($3,'')::date,$4,$5,$6
		WHERE ($4::bigint IS NULL OR EXISTS (SELECT 1 FROM project_members WHERE project_id=$1 AND student_id=$4))
		AND ($5::bigint IS NULL OR EXISTS (SELECT 1 FROM milestones WHERE project_id=$1 AND id=$5))
		RETURNING id`, a.id, input.Title, input.DueDate, input.AssigneeID, input.MilestoneID, input.RequiredSkill).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return failure{400, "Choose an assignee and milestone from this project."}
	}
	if err != nil {
		return err
	}
	respond(w, 201, map[string]int64{"id": id})
	return nil
}

func (s *server) createMilestone(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if !a.leader {
		return failure{403, "Only the project lead can manage milestones."}
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	var input planningInput
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}
	var id int64
	if err := s.db.QueryRow(r.Context(), `INSERT INTO milestones (project_id,title,due_date)
		VALUES ($1,$2,nullif($3,'')::date) RETURNING id`, a.id, input.Title, input.DueDate).Scan(&id); err != nil {
		return err
	}
	respond(w, 201, map[string]int64{"id": id})
	return nil
}

func (s *server) assignTask(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if !a.leader {
		return failure{403, "Only the project lead can change the task assignee."}
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	id, err := urlID(r, "itemID")
	if err != nil {
		return err
	}
	var input struct {
		AssigneeID *int64 `json:"assigneeId"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	result, err := s.db.Exec(r.Context(), `UPDATE tasks SET assignee_id=$3 WHERE project_id=$1 AND id=$2
		AND ($3::bigint IS NULL OR EXISTS (SELECT 1 FROM project_members WHERE project_id=$1 AND student_id=$3))`,
		a.id, id, input.AssigneeID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return failure{404, "Task or project assignee not found."}
	}
	w.WriteHeader(204)
	return nil
}

func (s *server) updateTask(w http.ResponseWriter, r *http.Request) error {
	return s.setDone(w, r, false, `UPDATE tasks SET done=$3 WHERE project_id=$1 AND id=$2
		AND ($4 OR assignee_id IS NULL OR assignee_id=$5)`)
}

func (s *server) updateMilestone(w http.ResponseWriter, r *http.Request) error {
	return s.setDone(w, r, true, `UPDATE milestones SET done=$3 WHERE project_id=$1 AND id=$2`)
}

func (s *server) setDone(w http.ResponseWriter, r *http.Request, leadOnly bool, query string) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if leadOnly && !a.leader {
		return failure{403, "Only the project lead can manage milestones."}
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	id, err := urlID(r, "itemID")
	if err != nil {
		return err
	}
	var input struct {
		Done *bool `json:"done"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if input.Done == nil {
		return failure{400, "Choose a completion status."}
	}
	args := []any{a.id, id, *input.Done}
	if !leadOnly {
		args = append(args, a.leader, a.member.ID)
	}
	updated, err := s.db.Exec(r.Context(), query, args...)
	if err != nil {
		return err
	}
	if updated.RowsAffected() == 0 {
		return failure{404, "Item not found or unavailable to update."}
	}
	w.WriteHeader(204)
	return nil
}

func (s *server) addLink(w http.ResponseWriter, r *http.Request) error {
	a, err := s.enterRoom(r)
	if err != nil {
		return err
	}
	if err := a.canWrite(); err != nil {
		return err
	}
	var input sharedLink
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	input.URL, input.Title = strings.TrimSpace(input.URL), strings.TrimSpace(input.Title)
	u, err := url.Parse(input.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil ||
		!validText(input.URL, 1, 2000) || !validText(input.Title, 2, 100) {
		return failure{400, "Enter a title and a valid HTTP or HTTPS link."}
	}
	if _, err := s.db.Exec(r.Context(), `INSERT INTO project_links (project_id,title,url) VALUES ($1,$2,$3)
		ON CONFLICT (project_id,url) DO NOTHING`, a.id, input.Title, input.URL); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
