package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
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
	t.Setenv("IDEAOPS_ADMIN_NAME", "测试管理员")
	t.Setenv("IDEAOPS_ADMIN_EMAIL", "admin@example.com")
	t.Setenv("IDEAOPS_ADMIN_PASSWORD", "admin-password")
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

func testUser(t *testing.T, s *Server, email string) User {
	t.Helper()
	user, err := s.userByEmail(email)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func addTestUser(t *testing.T, s *Server, id, name, email, role string) User {
	t.Helper()
	hash, err := hashPassword("member-password")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", id, name, email, role, string([]rune(name)[0]), true, "尚未登录", hash)
	if err != nil {
		t.Fatal(err)
	}
	user, err := s.userByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func createTestProject(t *testing.T, s *Server, user User, title string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"title": title, "summary": "用于验证项目流程", "description": "完整的项目描述", "tags": []string{"测试"}})
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.token(user.ID, user.Role))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", res.Code, res.Body.String())
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.ID
}

func configureTestAI(t *testing.T, s *Server, baseURL string) {
	t.Helper()
	if err := s.putSettings(map[string]string{
		"ai_enabled": "1", "ai_base_url": baseURL, "ai_api_key": "test-key", "ai_model": "test-model",
		"ai_temperature": "0.3", "ai_max_tokens": "4096", "ai_timeout_seconds": "10",
		"ai_system_prompt": defaultSystemPrompt, "ai_analysis_prompt": defaultAnalysisPrompt,
		"ai_document_prompt": defaultDocumentPrompt, "ai_auto_analyze": "0", "ai_auto_document": "0", "ai_comment_reply": "1",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInitialStateHasOnlyEnvironmentAdmin(t *testing.T) {
	s := testServer(t)
	projects, err := s.projects()
	if err != nil || len(projects) != 0 {
		t.Fatalf("initial projects = %d, err = %v", len(projects), err)
	}
	users, err := s.users()
	if err != nil || len(users) != 1 || users[0].Role != "admin" || users[0].Email != "admin@example.com" {
		t.Fatalf("initial users = %+v, err = %v", users, err)
	}
	if checkPassword(users[0].PasswordHash, "demo") {
		t.Fatal("initial admin must not use the legacy demo password")
	}
}

func TestAdminRoutesRejectMembers(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	member := addTestUser(t, s, "u-member", "普通成员", "member@example.com", "member")
	memberReq := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	memberReq.Header.Set("Authorization", "Bearer "+s.token(member.ID, member.Role))
	memberRes := httptest.NewRecorder()
	s.withAdmin(s.listUsers)(memberRes, memberReq)
	if memberRes.Code != http.StatusForbidden {
		t.Fatalf("member status = %d", memberRes.Code)
	}
	adminReq := httptest.NewRequest(http.MethodGet, "/api/admin/users", nil)
	adminReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	adminRes := httptest.NewRecorder()
	s.withAdmin(s.listUsers)(adminRes, adminReq)
	if adminRes.Code != http.StatusOK {
		t.Fatalf("admin status = %d", adminRes.Code)
	}
}

func TestMembersCanOnlyEditParticipatingProjects(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	member := addTestUser(t, s, "u-member", "普通成员", "member@example.com", "member")
	other := addTestUser(t, s, "u-other", "其他成员", "other@example.com", "member")
	ownID := createTestProject(t, s, member, "成员项目")
	otherID := createTestProject(t, s, other, "其他项目")
	adminID := createTestProject(t, s, admin, "管理员项目")
	for _, test := range []struct {
		projectID string
		user      User
		want      int
	}{{otherID, member, http.StatusForbidden}, {ownID, member, http.StatusOK}, {adminID, member, http.StatusForbidden}, {adminID, admin, http.StatusOK}} {
		req := httptest.NewRequest(http.MethodPatch, "/api/projects/"+test.projectID, bytes.NewBufferString(`{"status":"doing"}`))
		req.Header.Set("Authorization", "Bearer "+s.token(test.user.ID, test.user.Role))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != test.want {
			t.Fatalf("edit %s as %s: status = %d: %s", test.projectID, test.user.Name, res.Code, res.Body.String())
		}
	}
}

func TestAIAnalysisAndDocumentGeneration(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	var requests atomic.Int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected AI request path or authorization")
		}
		var payload struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		content := `{"score":88,"label":"值得推进","comment":"建议先验证核心流程。"}`
		if len(payload.Messages) > 1 && strings.Contains(payload.Messages[1].Content, "完整 Markdown") {
			content = `{"content":"# 项目文档\n\n## 执行计划\n验证核心流程。","summary":"整理讨论"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL+"/v1")
	projectID := createTestProject(t, s, admin, "AI 测试项目")
	s.analyzeProjectAsync(projectID, "manual")
	project, err := s.projectByID(projectID)
	if err != nil || project.AIScore != 88 || len(project.Comments) != 1 {
		t.Fatalf("AI analysis did not update project: %+v, err = %v", project, err)
	}
	version, created, err := s.generateDocumentForProject(projectID, true)
	if err != nil || !created || version.Label != "v0.1" || !strings.Contains(version.Content, "执行计划") {
		t.Fatalf("document generation: created=%v version=%+v err=%v", created, version, err)
	}
	if requests.Load() != 2 {
		t.Fatalf("AI requests = %d", requests.Load())
	}
}

func TestAIFailureIsVisibleAndDoesNotInventScore(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid key"}}`))
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL)
	projectID := createTestProject(t, s, admin, "失败分析")
	s.analyzeProjectAsync(projectID, "manual")
	project, _ := s.projectByID(projectID)
	if project.AIScore != 0 || project.AILabel != "分析失败" || len(project.Comments) != 0 {
		t.Fatalf("failed analysis produced fallback data: %+v", project)
	}
	jobs, err := s.aiJobs(10)
	if err != nil || len(jobs) != 1 || jobs[0].Status != "failed" || !strings.Contains(jobs[0].Error, "invalid key") {
		t.Fatalf("AI jobs = %+v, err = %v", jobs, err)
	}
}

func TestAIConnectionTestAndCredentialPreservation(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "OK"}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL)
	body := bytes.NewBufferString(fmt.Sprintf(`{"baseUrl":%q,"model":"test-model","temperature":0.3,"maxTokens":128,"timeoutSeconds":10,"systemPrompt":"测试"}`, receiver.URL))
	req := httptest.NewRequest(http.MethodPost, "/api/settings/ai/test", body)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAdmin(s.testAISettings)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("AI test status = %d: %s", res.Code, res.Body.String())
	}
	bootstrapReq := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
	bootstrapReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	bootstrapRes := httptest.NewRecorder()
	s.withAuth(s.bootstrap)(bootstrapRes, bootstrapReq)
	if strings.Contains(bootstrapRes.Body.String(), "test-key") {
		t.Fatal("bootstrap leaked the AI API key")
	}
}

func TestProjectDeleteRequiresCreatorOrAdmin(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	creator := addTestUser(t, s, "u-creator", "创建者", "creator@example.com", "member")
	other := addTestUser(t, s, "u-other", "其他成员", "other@example.com", "member")
	projectID := createTestProject(t, s, creator, "待删除项目")
	for _, test := range []struct {
		user User
		want int
	}{{other, http.StatusForbidden}, {creator, http.StatusNoContent}} {
		req := httptest.NewRequest(http.MethodDelete, "/api/projects/"+projectID, nil)
		req.Header.Set("Authorization", "Bearer "+s.token(test.user.ID, test.user.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != test.want {
			t.Fatalf("delete as %s: status = %d: %s", test.user.Name, res.Code, res.Body.String())
		}
	}
	projectID = createTestProject(t, s, creator, "管理员删除")
	req := httptest.NewRequest(http.MethodDelete, "/api/projects/"+projectID, nil)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusNoContent {
		t.Fatalf("admin delete status = %d", res.Code)
	}
}

func TestUploadStoresImage(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "test.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("\x89PNG\r\n\x1a\nfixture"))
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/uploads", &body)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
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

func TestLoginAndProtectedBootstrap(t *testing.T) {
	s := testServer(t)
	loginBody := bytes.NewBufferString(`{"email":"admin@example.com","password":"admin-password"}`)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", loginBody)
	loginReq.Header.Set("Content-Type", "application/json")
	loginRes := httptest.NewRecorder()
	s.login(loginRes, loginReq)
	if loginRes.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", loginRes.Code, loginRes.Body.String())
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
		t.Fatalf("bootstrap status = %d: %s", bootstrapRes.Code, bootstrapRes.Body.String())
	}
	unauthorized := httptest.NewRecorder()
	protected(unauthorized, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauthorized.Code)
	}
}

func TestCreateUserRequiresPasswordAndProtectsCurrentAdmin(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	req := httptest.NewRequest(http.MethodPost, "/api/admin/users", bytes.NewBufferString(`{"name":"新成员","email":"new@example.com","role":"member"}`))
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAdmin(s.createUser)(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("passwordless create status = %d", res.Code)
	}
	disable := httptest.NewRequest(http.MethodPatch, "/api/admin/users/"+admin.ID, bytes.NewBufferString(`{"active":false}`))
	disable.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	disableRes := httptest.NewRecorder()
	s.withAdmin(s.updateUser)(disableRes, disable)
	if disableRes.Code != http.StatusBadRequest {
		t.Fatalf("self disable status = %d", disableRes.Code)
	}
}

func TestCommentOnlyQueuesAIWhenMentioned(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"score":80,"label":"完成","comment":"已回复"}`}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL)
	projectID := createTestProject(t, s, admin, "评论触发")
	for _, test := range []struct {
		body string
		want string
	}{{"普通讨论", "disabled"}, {"请 @AI 分析一下", "queued"}} {
		body, _ := json.Marshal(map[string]string{"body": test.body})
		req := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/comments", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		var result struct {
			AIStatus string `json:"aiStatus"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &result)
		if res.Code != http.StatusCreated || result.AIStatus != test.want {
			t.Fatalf("comment %q status = %d aiStatus = %q", test.body, res.Code, result.AIStatus)
		}
	}
}

func TestProjectMemberManagementChangesEditPermission(t *testing.T) {
	s := testServer(t)
	creator := addTestUser(t, s, "u-creator", "创建者", "creator@example.com", "member")
	member := addTestUser(t, s, "u-member", "协作成员", "member@example.com", "member")
	projectID := createTestProject(t, s, creator, "成员协作")
	body := bytes.NewBufferString(`{"title":"成员协作","summary":"用于验证项目流程","description":"完整的项目描述","members":["创建者","协作成员"]}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, body)
	req.Header.Set("Authorization", "Bearer "+s.token(creator.ID, creator.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("member update status = %d: %s", res.Code, res.Body.String())
	}
	edit := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, bytes.NewBufferString(`{"status":"doing"}`))
	edit.Header.Set("Authorization", "Bearer "+s.token(member.ID, member.Role))
	editRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(editRes, edit)
	if editRes.Code != http.StatusOK {
		t.Fatalf("added member edit status = %d: %s", editRes.Code, editRes.Body.String())
	}
}

func TestWorkspaceCanDisableMemberProjectCreation(t *testing.T) {
	s := testServer(t)
	member := addTestUser(t, s, "u-member", "普通成员", "member@example.com", "member")
	if err := s.putSetting("allow_member_project_create", "0"); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewBufferString(`{"title":"无权限项目","summary":"不应创建"}`))
	req.Header.Set("Authorization", "Bearer "+s.token(member.ID, member.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusForbidden {
		t.Fatalf("member create status = %d: %s", res.Code, res.Body.String())
	}
}

func TestAIModelDiscovery(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "model-b"}, {"id": "model-a"}, {"id": "model-a"}}})
	}))
	defer receiver.Close()
	body := bytes.NewBufferString(`{"baseUrl":"` + receiver.URL + `/v1","apiKey":"test-key","timeoutSeconds":10}`)
	req := httptest.NewRequest(http.MethodPost, "/api/settings/ai/models", body)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAdmin(s.listAISettingsModels)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("model discovery status = %d: %s", res.Code, res.Body.String())
	}
	var result struct {
		Models []string `json:"models"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &result)
	if len(result.Models) != 2 || result.Models[0] != "model-a" || result.Models[1] != "model-b" {
		t.Fatalf("models = %+v", result.Models)
	}
}

func TestPasswordChangeRotatesSessionsAndUsesConfiguredExpiry(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	if err := s.putSetting("session_hours", "2"); err != nil {
		t.Fatal(err)
	}
	oldToken := s.token(admin.ID, admin.Role)
	claims, ok := s.parseToken(oldToken)
	if !ok || claims.Expires.Sub(time.Now()) > 2*time.Hour+time.Minute || claims.Expires.Sub(time.Now()) < time.Hour+55*time.Minute {
		t.Fatalf("configured session expiry not applied: %+v", claims)
	}
	wrong := httptest.NewRequest(http.MethodPost, "/api/auth/password", bytes.NewBufferString(`{"currentPassword":"wrong","newPassword":"new-password-123"}`))
	wrong.Header.Set("Authorization", "Bearer "+oldToken)
	wrongRes := httptest.NewRecorder()
	s.withAuth(s.changePassword)(wrongRes, wrong)
	if wrongRes.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password status = %d", wrongRes.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/auth/password", bytes.NewBufferString(`{"currentPassword":"admin-password","newPassword":"new-password-123"}`))
	req.Header.Set("Authorization", "Bearer "+oldToken)
	res := httptest.NewRecorder()
	s.withAuth(s.changePassword)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("change password status = %d: %s", res.Code, res.Body.String())
	}
	var rotated struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &rotated)
	for _, test := range []struct {
		token string
		want  int
	}{{oldToken, http.StatusUnauthorized}, {rotated.Token, http.StatusOK}} {
		request := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
		request.Header.Set("Authorization", "Bearer "+test.token)
		response := httptest.NewRecorder()
		s.withAuth(s.bootstrap)(response, request)
		if response.Code != test.want {
			t.Fatalf("rotated session status = %d, want %d: %s", response.Code, test.want, response.Body.String())
		}
	}
	oldLogin := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"admin@example.com","password":"admin-password"}`))
	oldLoginRes := httptest.NewRecorder()
	s.login(oldLoginRes, oldLogin)
	if oldLoginRes.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d", oldLoginRes.Code)
	}
	newLogin := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(`{"email":"admin@example.com","password":"new-password-123"}`))
	newLoginRes := httptest.NewRecorder()
	s.login(newLoginRes, newLogin)
	if newLoginRes.Code != http.StatusOK {
		t.Fatalf("new password login status = %d", newLoginRes.Code)
	}
}

func TestNotificationProjectLinksAndReadIsolation(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	member := addTestUser(t, s, "u-member", "普通成员", "member@example.com", "member")
	projectID := createTestProject(t, s, admin, "通知跳转")
	s.addNotification("测试项目通知", projectID, "status", false, projectID)
	adminItems, err := s.notifications(admin.ID)
	if err != nil || len(adminItems) != 1 || adminItems[0].ProjectID != projectID {
		t.Fatalf("admin notifications = %+v, err = %v", adminItems, err)
	}
	memberItems, _ := s.notifications(member.ID)
	if len(memberItems) != 1 || memberItems[0].ProjectID != projectID {
		t.Fatalf("member notifications = %+v", memberItems)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/notifications/read", nil)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.markNotificationsRead)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("mark read status = %d", res.Code)
	}
	memberItems, _ = s.notifications(member.ID)
	if len(memberItems) != 1 || memberItems[0].Read {
		t.Fatal("admin read operation changed another user's notification")
	}
}

func TestOnlyAdminsCanDeleteAIComments(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	member := addTestUser(t, s, "u-member", "普通成员", "member@example.com", "member")
	projectID := createTestProject(t, s, admin, "AI 评论管理")
	for _, comment := range []struct {
		id string
		ai bool
	}{{"c-human", false}, {"c-ai", true}} {
		_, err := s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,?)", comment.id, projectID, "作者", "作", "内容", "刚刚", comment.ai)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name      string
		user      User
		commentID string
		want      int
	}{{"member AI", member, "c-ai", http.StatusForbidden}, {"admin human", admin, "c-human", http.StatusForbidden}, {"admin AI", admin, "c-ai", http.StatusNoContent}, {"missing", admin, "c-ai", http.StatusNotFound}} {
		req := httptest.NewRequest(http.MethodDelete, "/api/projects/"+projectID+"/comments/"+test.commentID, nil)
		req.Header.Set("Authorization", "Bearer "+s.token(test.user.ID, test.user.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != test.want {
			t.Fatalf("%s status = %d, want %d: %s", test.name, res.Code, test.want, res.Body.String())
		}
	}
	var humanCount int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM comments WHERE id='c-human'").Scan(&humanCount)
	if humanCount != 1 {
		t.Fatal("human comment was deleted")
	}
}
