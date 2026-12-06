package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type projectInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Visibility  string   `json:"visibility"`
	JoinMode    string   `json:"joinMode"`
	Skills      []string `json:"skills"`
}

var categoryDays = map[string]int{"passion": 60, "hackathon": 14, "startup": 90}

type project struct {
	projectInput
	ID           int64     `json:"id"`
	LeaderID     int64     `json:"leaderId"`
	LeaderName   string    `json:"leaderName"`
	University   string    `json:"university"`
	EndsAt       time.Time `json:"endsAt"`
	MemberCount  int       `json:"memberCount"`
	Relationship string    `json:"relationship"`
	Open         bool      `json:"open"`
}

const projectSelect = `
	SELECT p.id,p.title,p.description,p.category,p.visibility,p.join_mode,p.skills,p.leader_id,u.name,u.university,p.ends_at,
		(SELECT count(*) FROM project_members WHERE project_id=p.id),
		CASE WHEN p.leader_id=$1 THEN 'leader'
		     WHEN m.student_id IS NOT NULL THEN 'member'
		     WHEN i.student_id IS NOT NULL THEN 'invited'
		     ELSE coalesce(a.status,'') END,
		p.ends_at>now()
	FROM projects p
	JOIN students u ON u.id=p.leader_id
	LEFT JOIN project_members m ON (m.project_id,m.student_id)=(p.id,$1)
	LEFT JOIN invitations i ON (i.project_id,i.student_id)=(p.id,$1)
	LEFT JOIN applications a ON (a.project_id,a.student_id)=(p.id,$1)`

func scanProject(row pgx.Row) (project, error) {
	var p project
	err := row.Scan(&p.ID, &p.Title, &p.Description, &p.Category, &p.Visibility, &p.JoinMode, &p.Skills, &p.LeaderID,
		&p.LeaderName, &p.University, &p.EndsAt, &p.MemberCount, &p.Relationship, &p.Open)
	return p, err
}

func (s *server) projectRoutes(r chi.Router) {
	r.Get("/", handle(s.discover))
	r.Post("/", handle(s.publish))
	r.Get("/mine", handle(s.myProjects))
	r.Route("/{projectID}", func(r chi.Router) {
		r.Get("/", handle(s.projectDetails))
		r.Post("/join", handle(s.join))
		r.Post("/invitations", handle(s.invite))
		r.Get("/applications", handle(s.applications))
		r.Put("/applications/{studentID}", handle(s.reviewApplication))
		r.Route("/workspace", s.workspaceRoutes)
	})
}

func (s *server) viewer(r *http.Request) (student, error) {
	user, err := s.current(r)
	if err == nil && !user.EmailVerified {
		return student{}, nil
	}
	var f failure
	if errors.As(err, &f) && f.status == 401 {
		return student{}, nil
	}
	return user, err
}

func (s *server) discover(w http.ResponseWriter, r *http.Request) error {
	user, err := s.viewer(r)
	if err != nil {
		return err
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	category := r.URL.Query().Get("category")
	var before int64
	if value := r.URL.Query().Get("before"); value != "" {
		before, err = strconv.ParseInt(value, 10, 64)
		if err != nil || before < 1 {
			return failure{400, "Invalid page cursor."}
		}
	}
	if !validText(q, 0, 100) || (category != "" && categoryDays[category] == 0) {
		return failure{400, "Invalid search or category."}
	}
	return s.listProjects(w, r, projectSelect+`
		WHERE p.visibility='public' AND p.ends_at>now()
		AND ($2='' OR p.category=$2)
		AND ($3='' OR strpos(lower(concat_ws(' ',p.title,p.description,array_to_string(p.skills,' '))),lower($3))>0)
		AND ($4::bigint=0 OR p.id<$4)
		ORDER BY p.id DESC LIMIT 25`, user.ID, category, q, before)
}

func (s *server) myProjects(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	return s.listProjects(w, r, projectSelect+`
		WHERE m.student_id IS NOT NULL OR i.student_id IS NOT NULL OR a.student_id IS NOT NULL
		ORDER BY p.id DESC`, user.ID)
}

func (s *server) listProjects(w http.ResponseWriter, r *http.Request, query string, args ...any) error {
	rows, err := s.db.Query(r.Context(), query, args...)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (project, error) { return scanProject(row) })
	if err != nil {
		return err
	}
	if items == nil {
		items = []project{}
	}
	respond(w, 200, items)
	return nil
}

func (s *server) projectDetails(w http.ResponseWriter, r *http.Request) error {
	user, err := s.viewer(r)
	if err != nil {
		return err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return err
	}
	record, err := scanProject(s.db.QueryRow(r.Context(), projectSelect+`
		WHERE p.id=$2 AND (p.visibility='public' OR m.student_id IS NOT NULL OR i.student_id IS NOT NULL)`, user.ID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return failure{404, "Project not found."}
	}
	if err != nil {
		return err
	}
	respond(w, 200, record)
	return nil
}

func (s *server) ensureCapacity(ctx context.Context, tx pgx.Tx, userID int64) error {
	// A per-student row lock serializes all membership additions, including across projects.
	var count int
	if err := tx.QueryRow(ctx, "SELECT id FROM students WHERE id=$1 FOR UPDATE", userID).Scan(&userID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM project_members m JOIN projects p ON p.id=m.project_id
		WHERE m.student_id=$1 AND p.ends_at>now()`, userID).Scan(&count); err != nil {
		return err
	}
	if count >= s.config.ProjectLimit {
		return failure{409, "The student has reached the active project limit."}
	}
	return nil
}

func (s *server) publish(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	var input projectInput
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	input.Title, input.Description = strings.TrimSpace(input.Title), strings.TrimSpace(input.Description)
	days := categoryDays[input.Category]
	if !validText(input.Title, 4, 100) || !validText(input.Description, 20, 2000) || days == 0 ||
		(input.Visibility != "public" && input.Visibility != "private") ||
		(input.JoinMode != "instant" && input.JoinMode != "approval") {
		return failure{400, "Enter a valid title, description, category, visibility and join mode."}
	}
	input.Skills, err = cleanTags(input.Skills)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var id int64
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := s.ensureCapacity(ctx, tx, user.ID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO projects (title,description,category,visibility,join_mode,skills,leader_id,ends_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,now()+make_interval(days=>$8)) RETURNING id`,
			input.Title, input.Description, input.Category, input.Visibility, input.JoinMode, input.Skills, user.ID, days).Scan(&id); err != nil {
			return err
		}
		return addMember(ctx, tx, id, user.ID)
	})
	if err != nil {
		return err
	}
	respond(w, 201, map[string]int64{"id": id})
	return nil
}

type joinPolicy struct {
	leader           int64
	visibility, mode string
	open             bool
}

func lockProject(ctx context.Context, tx pgx.Tx, id int64) (joinPolicy, error) {
	var p joinPolicy
	err := tx.QueryRow(ctx, "SELECT leader_id,visibility,join_mode,ends_at>now() FROM projects WHERE id=$1 FOR UPDATE", id).
		Scan(&p.leader, &p.visibility, &p.mode, &p.open)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, failure{404, "Project not found."}
	}
	return p, err
}

func addMember(ctx context.Context, tx pgx.Tx, id, userID int64) error {
	_, err := tx.Exec(ctx, "INSERT INTO project_members (project_id,student_id) VALUES ($1,$2)", id, userID)
	return err
}

func alreadyMember(ctx context.Context, tx pgx.Tx, id, userID int64) (bool, error) {
	var member bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM project_members WHERE project_id=$1 AND student_id=$2)", id, userID).Scan(&member)
	return member, err
}

func (s *server) join(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return err
	}
	var input struct {
		Note string `json:"note"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	input.Note = strings.TrimSpace(input.Note)
	if !validText(input.Note, 0, 500) {
		return failure{400, "Use at most 500 characters for your note."}
	}
	ctx := r.Context()
	status := "member"
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := lockProject(ctx, tx, id)
		if err != nil {
			return err
		}
		member, err := alreadyMember(ctx, tx, id, user.ID)
		if err != nil || member {
			return err
		}
		var invited bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM invitations WHERE project_id=$1 AND student_id=$2)", id, user.ID).Scan(&invited); err != nil {
			return err
		}
		if p.visibility == "private" && !invited {
			return failure{404, "Project not found."}
		}
		if !p.open {
			return failure{409, "This project has ended."}
		}
		if p.mode == "approval" && !invited {
			status = "pending"
			_, err := tx.Exec(ctx, `INSERT INTO applications (project_id,student_id,note) VALUES ($1,$2,$3)
				ON CONFLICT (project_id,student_id) DO NOTHING`, id, user.ID, input.Note)
			if err != nil {
				return err
			}
			return tx.QueryRow(ctx, "SELECT status FROM applications WHERE project_id=$1 AND student_id=$2", id, user.ID).Scan(&status)
		}
		if err := s.ensureCapacity(ctx, tx, user.ID); err != nil {
			return err
		}
		if err := addMember(ctx, tx, id, user.ID); err != nil {
			return err
		}
		if invited {
			if _, err := tx.Exec(ctx, "DELETE FROM invitations WHERE project_id=$1 AND student_id=$2", id, user.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "UPDATE applications SET status='accepted' WHERE project_id=$1 AND student_id=$2 AND status='pending'", id, user.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	respond(w, 200, map[string]string{"status": status})
	return nil
}

func (s *server) invite(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return err
	}
	var input struct {
		Email string `json:"email"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	email, valid := normalizeEmail(input.Email)
	if !valid {
		return failure{400, "Enter a valid email address."}
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := lockProject(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.leader != user.ID {
			return failure{404, "Project not found."}
		}
		if !p.open {
			return failure{409, "This project has ended."}
		}
		_, err = tx.Exec(ctx, `INSERT INTO invitations (project_id,student_id)
			SELECT $1,u.id FROM students u WHERE u.email=$2 AND NOT EXISTS (
			SELECT 1 FROM project_members m WHERE (m.project_id,m.student_id)=($1,u.id)) ON CONFLICT DO NOTHING`, id, email)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

type application struct {
	StudentID  int64    `json:"studentId"`
	Name       string   `json:"name"`
	University string   `json:"university"`
	Skills     []string `json:"skills"`
	Note       string   `json:"note"`
	Status     string   `json:"status"`
}

func (s *server) applications(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return err
	}
	ctx := r.Context()
	var authorized bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND leader_id=$2)", id, user.ID).Scan(&authorized); err != nil {
		return err
	}
	if !authorized {
		return failure{404, "Project not found."}
	}
	rows, err := s.db.Query(ctx, `SELECT u.id,u.name,u.university,u.skills,a.note,a.status
		FROM applications a JOIN students u ON u.id=a.student_id WHERE a.project_id=$1 ORDER BY a.status='pending' DESC,u.id`, id)
	if err != nil {
		return err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[application])
	if err != nil {
		return err
	}
	if items == nil {
		items = []application{}
	}
	respond(w, 200, items)
	return nil
}

func (s *server) reviewApplication(w http.ResponseWriter, r *http.Request) error {
	user, err := s.verifiedStudent(r)
	if err != nil {
		return err
	}
	id, err := urlID(r, "projectID")
	if err != nil {
		return err
	}
	studentID, err := urlID(r, "studentID")
	if err != nil {
		return err
	}
	var input struct {
		Decision string `json:"decision"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if input.Decision != "accepted" && input.Decision != "declined" {
		return failure{400, "Choose accepted or declined."}
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		p, err := lockProject(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.leader != user.ID {
			return failure{404, "Project not found."}
		}
		var status string
		err = tx.QueryRow(ctx, "SELECT status FROM applications WHERE project_id=$1 AND student_id=$2", id, studentID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return failure{404, "Application not found."}
		}
		if err != nil {
			return err
		}
		if status == input.Decision {
			return nil
		}
		if status != "pending" || !p.open {
			return failure{409, "This application can no longer be reviewed."}
		}
		if input.Decision == "accepted" {
			if err := s.ensureCapacity(ctx, tx, studentID); err != nil {
				return err
			}
			if err := addMember(ctx, tx, id, studentID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM invitations WHERE project_id=$1 AND student_id=$2", id, studentID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE applications SET status=$3 WHERE project_id=$1 AND student_id=$2", id, studentID, input.Decision)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
