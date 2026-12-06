package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type testClient struct {
	*http.Client
	base string
}

func isolatedAPI(t *testing.T, limit int, mailers ...VerificationMailer) (string, *pgxpool.Pool) {
	t.Helper()
	conn := os.Getenv("TEST_DATABASE_URL")
	if conn == "" {
		t.Skip("Set TEST_DATABASE_URL to run PostgreSQL integration tests.")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(conn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for range 2 {
		if err := Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	configAPI := Config{Origin: "http://localhost:3000", ProjectLimit: limit}
	if len(mailers) > 0 {
		configAPI.VerificationMailer = mailers[0]
	}
	server := httptest.NewServer(New(db, configAPI))
	t.Cleanup(server.Close)
	return server.URL, db
}

func newClient(base string) testClient {
	jar, _ := cookiejar.New(nil)
	return testClient{&http.Client{Jar: jar, Timeout: 10 * time.Second}, base}
}

func (c testClient) send(method, path string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(method, c.base+"/api"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	return c.Do(request)
}

func (c testClient) expect(t *testing.T, method, path string, payload any, status int, result any) {
	t.Helper()
	res, err := c.send(method, path, payload)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != status {
		var detail map[string]any
		_ = json.NewDecoder(res.Body).Decode(&detail)
		t.Fatalf("%s %s: got %d (%v), want %d", method, path, res.StatusCode, detail, status)
	}
	if result != nil {
		if err := json.NewDecoder(res.Body).Decode(result); err != nil {
			t.Fatal(err)
		}
	}
}

func registerUnverified(t *testing.T, base, name string) (testClient, student) {
	t.Helper()
	client := newClient(base)
	var user student
	client.expect(t, "POST", "/auth/register", map[string]any{
		"email": name + "@example.test", "password": "a strong password", "name": name, "university": "SLIIT", "skills": []string{"Go"},
	}, 201, &user)
	return client, user
}

func registerClient(t *testing.T, base string, db *pgxpool.Pool, name string) (testClient, student) {
	t.Helper()
	client, user := registerUnverified(t, base, name)
	if _, err := db.Exec(t.Context(), "UPDATE students SET email_verified_at=now() WHERE id=$1", user.ID); err != nil {
		t.Fatal(err)
	}
	client.expect(t, "GET", "/me", nil, 200, &user)
	return client, user
}

func publishProject(t *testing.T, client testClient, title, visibility, mode string) string {
	t.Helper()
	var result struct{ ID int64 }
	client.expect(t, "POST", "/projects", projectInput{
		Title: title, Description: "Build a campus tool with a cross-university team.", Category: "hackathon", Visibility: visibility, JoinMode: mode, Skills: []string{"Go"},
	}, 201, &result)
	return fmt.Sprintf("/projects/%d", result.ID)
}

func TestTeamFormationAndWorkspace(t *testing.T) {
	base, db := isolatedAPI(t, 3)
	lead, _ := registerClient(t, base, db, "Leader")
	teammate, user := registerClient(t, base, db, "Member")
	other, _ := registerClient(t, base, db, "Outsider")
	guest := newClient(base)
	project := publishProject(t, lead, "Build a transport app", "public", "approval")
	private := publishProject(t, lead, "Private experiment", "private", "instant")
	var public []struct{ Title string }
	guest.expect(t, "GET", "/projects?q=transport&category=hackathon", nil, 200, &public)
	if len(public) != 1 || public[0].Title != "Build a transport app" {
		t.Fatalf("unexpected discovery results: %+v", public)
	}
	guest.expect(t, "GET", private, nil, 404, nil)
	other.expect(t, "POST", private+"/join", map[string]string{}, 404, nil)
	other.expect(t, "POST", private+"/invitations", map[string]string{"email": user.Email}, 404, nil)
	lead.expect(t, "POST", private+"/invitations", map[string]string{"email": user.Email}, 204, nil)
	var invited projectInput
	teammate.expect(t, "GET", private, nil, 200, &invited)
	teammate.expect(t, "GET", private+"/workspace", nil, 404, nil)
	teammate.expect(t, "POST", private+"/join", map[string]string{}, 200, nil)
	teammate.expect(t, "GET", private+"/workspace", nil, 200, nil)
	other.expect(t, "GET", private+"/workspace", nil, 404, nil)
	teammate.expect(t, "POST", project+"/join", map[string]string{"note": "I can help with Go."}, 200, nil)
	teammate.expect(t, "GET", project+"/workspace", nil, 404, nil)
	var applicants []application
	lead.expect(t, "GET", project+"/applications", nil, 200, &applicants)
	if len(applicants) != 1 || applicants[0].Note != "I can help with Go." {
		t.Fatalf("unexpected applications: %+v", applicants)
	}
	review := fmt.Sprintf("%s/applications/%d", project, user.ID)
	decision := map[string]string{"decision": "accepted"}
	other.expect(t, "PUT", review, decision, 404, nil)
	lead.expect(t, "PUT", review, decision, 204, nil)
	lead.expect(t, "PUT", review, decision, 204, nil)
	lead.expect(t, "PUT", review, map[string]string{"decision": "declined"}, 409, nil)
	room := project + "/workspace"
	teammate.expect(t, "POST", room+"/milestones", planningInput{Title: "Build an MVP"}, 403, nil)
	var milestone, task struct{ ID int64 }
	lead.expect(t, "POST", room+"/milestones", planningInput{Title: "Build an MVP"}, 201, &milestone)
	teammate.expect(t, "POST", room+"/tasks", map[string]any{
		"title": "Sketch a prototype", "assigneeId": user.ID, "milestoneId": milestone.ID, "dueDate": "2020-01-01",
	}, 201, &task)
	teammate.expect(t, "POST", private+"/workspace/tasks", map[string]any{
		"title": "Cross-room milestone", "milestoneId": milestone.ID,
	}, 400, nil)
	lead.expect(t, "POST", room+"/links", map[string]string{"title": "Shared reference", "url": "https://example.com"}, 204, nil)
	lead.expect(t, "POST", room+"/links", map[string]string{"title": "Invalid reference", "url": "javascript:alert(1)"}, 400, nil)
	teammate.expect(t, "POST", room+"/messages", map[string]string{"body": "@Nexus status"}, 204, nil)
	var chat []chatMessage
	lead.expect(t, "GET", room+"/messages", nil, 200, &chat)
	if len(chat) != 2 || !chat[1].Nexus {
		t.Fatalf("unexpected chat: %+v", chat)
	}
	teammate.expect(t, "PUT", fmt.Sprintf("%s/tasks/%d", room, task.ID), map[string]bool{"done": true}, 204, nil)
	other.expect(t, "GET", room+"/messages", nil, 404, nil)
	teammate.expect(t, "POST", "/auth/logout", nil, 204, nil)
	teammate.expect(t, "GET", room, nil, 401, nil)
	teammate.expect(t, "POST", "/auth/login", map[string]string{"email": user.Email, "password": "a strong password"}, 200, nil)
	teammate.expect(t, "GET", room, nil, 200, nil)
}

func TestConcurrentJoinsRespectActiveLimit(t *testing.T) {
	base, db := isolatedAPI(t, 2)
	lead, _ := registerClient(t, base, db, "Lead")
	member, _ := registerClient(t, base, db, "Teammate")
	projects := []string{
		publishProject(t, lead, "Project one", "public", "instant"),
		publishProject(t, lead, "Project two", "public", "instant"),
		publishProject(t, member, "Owned project", "public", "instant"),
	}
	statuses := make(chan int, 2)
	var group sync.WaitGroup
	for _, path := range projects[:2] {
		group.Go(func() {
			res, err := member.send("POST", path+"/join", map[string]string{})
			if err != nil {
				t.Error(err)
				return
			}
			defer res.Body.Close()
			statuses <- res.StatusCode
		})
	}
	group.Wait()
	close(statuses)
	var accepted, rejected int
	for status := range statuses {
		switch status {
		case 200:
			accepted++
		case 409:
			rejected++
		default:
			t.Errorf("unexpected join status %d", status)
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatalf("got %d accepted and %d rejected joins", accepted, rejected)
	}
	var mine []project
	member.expect(t, "GET", "/projects/mine", nil, 200, &mine)
	if len(mine) != 2 {
		t.Fatalf("got %d projects at limit 2", len(mine))
	}
}

func TestMutationOrigin(t *testing.T) {
	base, _ := isolatedAPI(t, 3)
	client := newClient(base)
	req, err := http.NewRequest("POST", base+"/api/auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://other.example")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("got %d, want 403", res.StatusCode)
	}
}

func TestNexusSuggestionsAndFollowUp(t *testing.T) {
	base, db := isolatedAPI(t, 3)
	lead, leader := registerClient(t, base, db, "Lead")
	teammate, member := registerClient(t, base, db, "Member")
	outsider, external := registerClient(t, base, db, "Other")
	path := publishProject(t, lead, "Nexus coordination", "public", "instant")
	teammate.expect(t, "POST", path+"/join", map[string]string{}, 200, nil)
	room := path + "/workspace"
	lead.expect(t, "POST", room+"/tasks", map[string]any{"title": "Write API tests", "requiredSkill": "go"}, 201, nil)

	var board struct{ Tasks []task }
	lead.expect(t, "GET", room, nil, 200, &board)
	if len(board.Tasks) != 1 || board.Tasks[0].AssigneeID != nil || board.Tasks[0].SuggestedAssigneeID == nil ||
		*board.Tasks[0].SuggestedAssigneeID != leader.ID {
		t.Fatalf("expected a suggestion without an assignment: %+v", board.Tasks)
	}
	target := fmt.Sprintf("%s/tasks/%d/assignee", room, board.Tasks[0].ID)
	teammate.expect(t, "PUT", target, map[string]any{"assigneeId": member.ID}, 403, nil)
	outsider.expect(t, "PUT", target, map[string]any{"assigneeId": external.ID}, 404, nil)
	lead.expect(t, "PUT", target, map[string]any{"assigneeId": external.ID}, 404, nil)
	lead.expect(t, "PUT", target, map[string]any{"assigneeId": member.ID}, 204, nil)
	lead.expect(t, "GET", room, nil, 200, &board)
	if board.Tasks[0].AssigneeID == nil || *board.Tasks[0].AssigneeID != member.ID || board.Tasks[0].SuggestedAssigneeID != nil {
		t.Fatalf("expected the confirmed team member as assignee: %+v", board.Tasks)
	}

	if _, err := db.Exec(t.Context(), "UPDATE project_members SET joined_at=now()-interval '8 days' WHERE student_id=$1", member.ID); err != nil {
		t.Fatal(err)
	}
	lead.expect(t, "POST", room+"/messages", map[string]string{"body": "Starting the next sprint."}, 204, nil)
	lead.expect(t, "POST", room+"/messages", map[string]string{"body": "Here is the plan."}, 204, nil)
	var chat []chatMessage
	lead.expect(t, "GET", room+"/messages", nil, 200, &chat)
	if len(chat) != 3 || !chat[1].Nexus || !strings.Contains(chat[1].Body, "Member — could you share a progress update") {
		t.Fatalf("expected one inactivity follow-up with a cooldown: %+v", chat)
	}
	if _, err := db.Exec(t.Context(), "UPDATE projects SET ends_at=now()-interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	teammate.expect(t, "GET", room, nil, 200, nil)
	teammate.expect(t, "POST", room+"/messages", map[string]string{"body": "Late message"}, 409, nil)
}

func TestVerifiedEmailRequiredForPrivateInvitesAndTeamActions(t *testing.T) {
	links := make(chan string, 4)
	base, db := isolatedAPI(t, 3, func(_ context.Context, _ string, link string) error {
		links <- link
		return nil
	})
	lead, _ := registerClient(t, base, db, "Lead")
	pending, user := registerUnverified(t, base, "Pending")
	outsider, _ := registerUnverified(t, base, "Outsider")
	guest := newClient(base)
	private := publishProject(t, lead, "Invite-only workspace", "private", "instant")
	public := publishProject(t, lead, "Public opportunity", "public", "approval")
	lead.expect(t, "POST", private+"/invitations", map[string]string{"email": user.Email}, 204, nil)
	pending.expect(t, "GET", private, nil, 404, nil)
	pending.expect(t, "GET", public, nil, 200, nil)
	pending.expect(t, "GET", "/projects/mine", nil, 403, nil)
	pending.expect(t, "POST", "/projects", projectInput{}, 403, nil)
	pending.expect(t, "POST", private+"/join", map[string]string{}, 403, nil)
	pending.expect(t, "POST", public+"/join", map[string]string{}, 403, nil)

	pending.expect(t, "POST", "/auth/email/request", nil, 204, nil)
	pending.expect(t, "POST", "/auth/email/request", nil, 429, nil)
	link := <-links
	token := strings.TrimPrefix(link, "http://localhost:3000/verify-email#")
	body := map[string]string{"token": token}
	guest.expect(t, "POST", "/auth/email/verify", body, 401, nil)
	outsider.expect(t, "POST", "/auth/email/verify", body, 400, nil)
	pending.expect(t, "GET", private, nil, 404, nil)
	hash := sha256.Sum256([]byte(token))
	var plaintextStored bool
	if err := db.QueryRow(t.Context(), "SELECT EXISTS(SELECT 1 FROM email_verification_tokens WHERE token_hash=$1)", []byte(token)).Scan(&plaintextStored); err != nil || plaintextStored {
		t.Fatalf("expected only the token digest to be stored, plaintext=%v error=%v", plaintextStored, err)
	}
	if _, err := db.Exec(t.Context(), "UPDATE email_verification_tokens SET expires_at=now()-interval '1 second' WHERE token_hash=$1", hash[:]); err != nil {
		t.Fatal(err)
	}
	pending.expect(t, "POST", "/auth/email/verify", body, 400, nil)
	if _, err := db.Exec(t.Context(), "UPDATE email_verification_tokens SET created_at=now()-interval '2 minutes' WHERE token_hash=$1", hash[:]); err != nil {
		t.Fatal(err)
	}
	pending.expect(t, "POST", "/auth/email/request", nil, 204, nil)
	body["token"] = strings.TrimPrefix(<-links, "http://localhost:3000/verify-email#")
	pending.expect(t, "POST", "/auth/email/verify", body, 200, &user)
	if !user.EmailVerified {
		t.Fatal("email ownership was not marked verified")
	}
	pending.expect(t, "POST", "/auth/email/verify", body, 400, nil)
	pending.expect(t, "GET", private, nil, 200, nil)
	pending.expect(t, "POST", private+"/join", map[string]string{}, 200, nil)
	pending.expect(t, "GET", private+"/workspace", nil, 200, nil)
}

func TestDailyNexusPostsOnlyOneActionableReminder(t *testing.T) {
	base, db := isolatedAPI(t, 3)
	lead, _ := registerClient(t, base, db, "Leader")
	teammate, member := registerClient(t, base, db, "Teammate")
	room := publishProject(t, lead, "Quiet working group", "private", "instant")
	empty := publishProject(t, lead, "No actions yet", "public", "instant")
	lead.expect(t, "POST", room+"/invitations", map[string]string{"email": member.Email}, 204, nil)
	teammate.expect(t, "POST", room+"/join", map[string]string{}, 200, nil)
	lead.expect(t, "POST", room+"/workspace/tasks", map[string]any{"title": "Test the demo", "assigneeId": member.ID, "dueDate": "2026-05-31"}, 201, nil)
	lead.expect(t, "POST", room+"/workspace/tasks", map[string]any{"title": "Schedule demo", "dueDate": "2026-06-02"}, 201, nil)
	if _, err := db.Exec(t.Context(), "UPDATE project_members SET joined_at='2026-05-25T02:00:00Z' WHERE student_id=$1", member.ID); err != nil {
		t.Fatal(err)
	}
	// May 31 UTC is already June 1 in Colombo.
	runAt := time.Date(2026, 5, 31, 20, 0, 0, 0, time.UTC)
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			if err := SendDailyNexusCheckIns(t.Context(), db, runAt); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	var chat []chatMessage
	lead.expect(t, "GET", room+"/workspace/messages", nil, 200, &chat)
	if len(chat) != 1 || !chat[0].Nexus {
		t.Fatalf("expected exactly one scheduled Nexus message: %+v", chat)
	}
	for _, want := range []string{"Test the demo (Teammate) — overdue", "Schedule demo (Unassigned) — due tomorrow", "Teammate — could you share"} {
		if !strings.Contains(chat[0].Body, want) {
			t.Errorf("reminder lacks %q: %s", want, chat[0].Body)
		}
	}
	lead.expect(t, "GET", empty+"/workspace/messages", nil, 200, &chat)
	if len(chat) != 0 {
		t.Fatal("Nexus posted in a room with nothing to follow up on")
	}
}
