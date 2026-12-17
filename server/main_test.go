package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		t.Fatal(err)
	}
	s := &Server{db: db, secret: []byte("test-secret"), uploadDir: t.TempDir(), webhookSeen: map[string]time.Time{}}
	if err := s.migrate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return s
}

func TestAdminRoutesRejectMembers(t *testing.T) {
	s := testServer(t)
	member := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	member.Header.Set("Authorization", "Bearer "+s.token("u-2", "member"))
	memberRes := httptest.NewRecorder()
	s.withAdmin(s.listUsers)(memberRes, member)
	if memberRes.Code != http.StatusForbidden {
		t.Fatalf("member status = %d", memberRes.Code)
	}

	admin := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	admin.Header.Set("Authorization", "Bearer "+s.token("u-1", "admin"))
	adminRes := httptest.NewRecorder()
	s.withAdmin(s.listUsers)(adminRes, admin)
	if adminRes.Code != http.StatusOK {
		t.Fatalf("admin status = %d", adminRes.Code)
	}
}

func TestMembersCanOnlyEditParticipatingProjects(t *testing.T) {
	s := testServer(t)
	token := s.token("u-2", "member")

	forbiddenReq := httptest.NewRequest(http.MethodPatch, "/api/projects/p-2", bytes.NewBufferString(`{"status":"done"}`))
	forbiddenReq.Header.Set("Authorization", "Bearer "+token)
	forbiddenReq.Header.Set("Content-Type", "application/json")
	forbiddenRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(forbiddenRes, forbiddenReq)
	if forbiddenRes.Code != http.StatusForbidden {
		t.Fatalf("non-member edit status = %d: %s", forbiddenRes.Code, forbiddenRes.Body.String())
	}

	allowedReq := httptest.NewRequest(http.MethodPatch, "/api/projects/p-1", bytes.NewBufferString(`{"status":"doing"}`))
	allowedReq.Header.Set("Authorization", "Bearer "+token)
	allowedReq.Header.Set("Content-Type", "application/json")
	allowedRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(allowedRes, allowedReq)
	if allowedRes.Code != http.StatusOK {
		t.Fatalf("member edit status = %d: %s", allowedRes.Code, allowedRes.Body.String())
	}
}

func TestAIAnalysisAndDocumentGeneration(t *testing.T) {
	s := testServer(t)
	before, err := s.projectByID("p-1")
	if err != nil {
		t.Fatal(err)
	}
	s.analyzeProjectAsync("p-1", "manual")
	after, err := s.projectByID("p-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Comments) <= len(before.Comments) || after.AIScore == 0 {
		t.Fatalf("AI analysis did not update project: %+v", after)
	}
	version, created, err := s.generateDocumentForProject("p-1", true)
	if err != nil || !created {
		t.Fatalf("document generation: created=%v err=%v", created, err)
	}
	if version.Label != "v0.1" || !strings.Contains(version.Content, "执行计划") {
		t.Fatalf("unexpected document: %+v", version)
	}
}

func TestUploadStoresImage(t *testing.T) {
	s := testServer(t)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\nfixture"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	req.Header.Set("Authorization", "Bearer "+s.token("u-1", "admin"))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res := httptest.NewRecorder()
	s.withAuth(s.upload)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("upload status = %d: %s", res.Code, res.Body.String())
	}
	var payload struct{ URL, Name string }
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil || payload.Name == "" {
		t.Fatalf("invalid upload payload: %s", res.Body.String())
	}
	if _, err := os.Stat(filepath.Join(s.uploadDir, payload.Name)); err != nil {
		t.Fatalf("uploaded file missing: %v", err)
	}
}

func TestWebhookSendsConfiguredEvent(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer receiver.Close()
	if err := s.putSetting("webhook_url", receiver.URL); err != nil {
		t.Fatal(err)
	}
	_ = s.putSetting("webhook_enabled", "1")
	_ = s.putSetting("webhook_events", "new_idea,document_update,status_change")
	if err := s.sendWebhook("new_idea", "测试想法", "评分 88"); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 {
		t.Fatalf("webhook requests = %d", requests.Load())
	}
}

func TestPromptManagementUpdatesSettings(t *testing.T) {
	s := testServer(t)
	body := bytes.NewBufferString(`{"analysisPrompt":"分析 {{title}}","documentPrompt":"整理 {{discussion}}"}`)
	req := httptest.NewRequest(http.MethodPut, "/api/settings/ai", body)
	req.Header.Set("Authorization", "Bearer "+s.token("u-1", "admin"))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.withAdmin(s.updateAIPrompts)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("prompt update status = %d: %s", res.Code, res.Body.String())
	}
	if got := s.setting("ai_analysis_prompt"); got != "分析 {{title}}" {
		t.Fatalf("analysis prompt = %q", got)
	}
	if got := renderPrompt("分析 {{title}}", map[string]string{"title": "IdeaOps"}); got != "分析 IdeaOps" {
		t.Fatalf("rendered prompt = %q", got)
	}
}

func TestLoginAndProtectedBootstrap(t *testing.T) {
	s := testServer(t)
	loginBody := bytes.NewBufferString(`{"Email":"linmo@ideaops.local","Password":"demo"}`)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginReq.Header.Set("Content-Type", "application/json")
	loginRes := httptest.NewRecorder()
	s.login(loginRes, loginReq)
	if loginRes.Code != http.StatusOK {
		t.Fatalf("login status = %d", loginRes.Code)
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(loginRes.Body.Bytes(), &login); err != nil || login.Token == "" {
		t.Fatalf("missing token: %s", loginRes.Body.String())
	}

	protected := s.withAuth(s.bootstrap)
	bootstrapReq := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	bootstrapReq.Header.Set("Authorization", "Bearer "+login.Token)
	bootstrapRes := httptest.NewRecorder()
	protected(bootstrapRes, bootstrapReq)
	if bootstrapRes.Code != http.StatusOK {
		t.Fatalf("bootstrap status = %d", bootstrapRes.Code)
	}

	unauthorized := httptest.NewRecorder()
	protected(unauthorized, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauthorized.Code)
	}
}

func TestProjectRouteCreatesAndUpdatesProject(t *testing.T) {
	s := testServer(t)
	token := s.token("u-1", "admin")
	create := httptest.NewRequest(http.MethodPost, "/api/projects/", bytes.NewBufferString(`{"title":"测试项目","summary":"测试持久化","tags":["测试"]}`))
	create.Header.Set("Authorization", "Bearer "+token)
	create.Header.Set("Content-Type", "application/json")
	created := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(created, create)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", created.Code, created.Body.String())
	}

	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.ID == "" {
		t.Fatalf("missing project id: %s", created.Body.String())
	}
	update := httptest.NewRequest(http.MethodPatch, "/api/projects/"+result.ID, bytes.NewBufferString(`{"status":"doing"}`))
	update.Header.Set("Authorization", "Bearer "+token)
	update.Header.Set("Content-Type", "application/json")
	updated := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(updated, update)
	if updated.Code != http.StatusOK {
		t.Fatalf("update status = %d: %s", updated.Code, updated.Body.String())
	}

	comment := httptest.NewRequest(http.MethodPost, "/api/projects/"+result.ID+"/comments", bytes.NewBufferString(`{"body":"补充一条讨论","replyTo":"周宁"}`))
	comment.Header.Set("Authorization", "Bearer "+token)
	comment.Header.Set("Content-Type", "application/json")
	commented := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(commented, comment)
	if commented.Code != http.StatusCreated {
		t.Fatalf("comment status = %d: %s", commented.Code, commented.Body.String())
	}
	var replyNotifications int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM notifications WHERE title='收到评论回复'").Scan(&replyNotifications); err != nil || replyNotifications != 1 {
		t.Fatalf("reply notification count = %d, err = %v", replyNotifications, err)
	}
}
