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
	s := &Server{db: db, secret: []byte("test-secret"), uploadDir: t.TempDir(), webhookSeen: map[string]time.Time{}, loginGuard: newLoginGuard()}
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

func createAdditionalTestTeam(t *testing.T, s *Server, user User, name string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name, "description": "额外团队"})
	req := httptest.NewRequest(http.MethodPost, "/api/teams", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.token(user.ID, user.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.teamRoute)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create additional team status = %d: %s", res.Code, res.Body.String())
	}
	var team Team
	_ = json.Unmarshal(res.Body.Bytes(), &team)
	return team.ID
}

func ensureTestTeam(t *testing.T, s *Server, user User) string {
	t.Helper()
	teams, err := s.teamsForUser(user)
	if err != nil {
		t.Fatal(err)
	}
	if len(teams) > 0 {
		return teams[0].ID
	}
	body, _ := json.Marshal(map[string]string{"name": user.Name + "的测试团队", "description": "团队隔离测试"})
	req := httptest.NewRequest(http.MethodPost, "/api/teams", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.token(user.ID, user.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.teamRoute)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create team status = %d: %s", res.Code, res.Body.String())
	}
	var team Team
	_ = json.Unmarshal(res.Body.Bytes(), &team)
	return team.ID
}

func addUserToTestTeam(t *testing.T, s *Server, teamID, userID, role string) {
	t.Helper()
	_, err := s.db.Exec("INSERT INTO team_members(team_id,user_id,role,joined_at) VALUES(?,?,?,?)", teamID, userID, role, time.Now().Format("2006-01-02 15:04:05"))
	if err != nil {
		t.Fatal(err)
	}
}

func createTestProject(t *testing.T, s *Server, user User, title string) string {
	t.Helper()
	teamID := ensureTestTeam(t, s, user)
	body, _ := json.Marshal(map[string]any{"teamId": teamID, "title": title, "summary": "用于验证项目流程", "description": "完整的项目描述", "tags": []string{"测试"}, "phase": "development"})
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
	}{{otherID, member, http.StatusNotFound}, {ownID, member, http.StatusOK}, {adminID, member, http.StatusNotFound}, {adminID, admin, http.StatusOK}} {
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

func TestAISettingsPreserveAndClearSearchKey(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	input := aiSettingsInput{
		Model: "test-model", Temperature: 0.3, MaxTokens: 128, TimeoutSeconds: 10,
		SystemPrompt: defaultSystemPrompt, AnalysisPrompt: defaultAnalysisPrompt, DocumentPrompt: defaultDocumentPrompt,
		DesignDocumentPrompt: defaultDesignDocumentPrompt,
		SearchEnabled:        true, SearchAPIKey: "search-key",
	}
	save := func() string {
		t.Helper()
		body, _ := json.Marshal(input)
		req := httptest.NewRequest(http.MethodPut, "/api/settings/ai", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAdmin(s.updateAISettings)(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("save AI settings status = %d: %s", res.Code, res.Body.String())
		}
		return res.Body.String()
	}
	if body := save(); strings.Contains(body, "search-key") || !strings.Contains(body, `"searchApiKeyConfigured":true`) {
		t.Fatalf("search key response = %s", body)
	}
	input.SearchAPIKey = ""
	save()
	if got := s.setting("anysearch_api_key"); got != "search-key" {
		t.Fatalf("preserved search key = %q", got)
	}
	input.ClearSearchAPIKey = true
	save()
	if got := s.setting("anysearch_api_key"); got != "" {
		t.Fatalf("cleared search key = %q", got)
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
	}{{other, http.StatusNotFound}, {creator, http.StatusNoContent}} {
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
	prompts := make(chan string, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if len(payload.Messages) > 1 {
			prompts <- payload.Messages[1].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"comment":"建议使用现有会话表，并先验证过期清理。"}`}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL)
	projectID := createTestProject(t, s, admin, "评论触发")
	submit := func(body string) (string, string) {
		t.Helper()
		payload, _ := json.Marshal(map[string]string{"body": body})
		req := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/comments", bytes.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		var result struct {
			AIStatus string `json:"aiStatus"`
			JobID    string `json:"jobId"`
		}
		_ = json.Unmarshal(res.Body.Bytes(), &result)
		if res.Code != http.StatusCreated {
			t.Fatalf("comment %q status = %d: %s", body, res.Code, res.Body.String())
		}
		return result.AIStatus, result.JobID
	}
	if status, jobID := submit("普通讨论：当前使用 SQLite"); status != "disabled" || jobID != "" {
		t.Fatalf("ordinary comment aiStatus = %q jobId = %q", status, jobID)
	}
	status, jobID := submit("@AI 登录状态应该如何保存？")
	if status != "queued" || jobID == "" {
		t.Fatalf("mentioned comment aiStatus = %q jobId = %q", status, jobID)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		jobs, err := s.aiJobs(10)
		if err != nil {
			t.Fatal(err)
		}
		if len(jobs) == 1 && jobs[0].ID == jobID && jobs[0].Kind == "comment" && jobs[0].Status == "succeeded" {
			break
		}
		if len(jobs) > 0 && jobs[0].Status == "failed" {
			t.Fatalf("comment reply failed: %s", jobs[0].Error)
		}
		if time.Now().After(deadline) {
			t.Fatalf("comment reply jobs = %+v", jobs)
		}
		time.Sleep(10 * time.Millisecond)
	}
	prompt := <-prompts
	for _, expected := range []string{"评论触发", "普通讨论：当前使用 SQLite", "@AI 登录状态应该如何保存？"} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("comment prompt missing %q: %s", expected, prompt)
		}
	}
	if strings.Contains(prompt, "评分综合考虑") {
		t.Fatalf("comment reply used analysis prompt: %s", prompt)
	}
	project, err := s.projectByID(projectID)
	if err != nil {
		t.Fatal(err)
	}
	if project.Status != "idea" || project.AIScore != 0 || project.AILabel != "待分析" {
		t.Fatalf("comment reply changed project analysis: %+v", project)
	}
	if len(project.Comments) != 3 || !project.Comments[2].IsAI || project.Comments[2].Body != "建议使用现有会话表，并先验证过期清理。" {
		t.Fatalf("comment reply comments = %+v", project.Comments)
	}
}

func TestProjectAgentToolsUseValidSchema(t *testing.T) {
	encoded, err := json.Marshal(projectAgentTools())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte(`"required":null`)) {
		t.Fatalf("tool schema contains null required: %s", encoded)
	}
	var tools []chatTool
	if err := json.Unmarshal(encoded, &tools); err != nil {
		t.Fatal(err)
	}
	if len(tools) == 0 || tools[0].Function.Name != "project_list_files" {
		t.Fatalf("unexpected project tools: %+v", tools)
	}
	required, ok := tools[0].Function.Parameters["required"].([]any)
	if !ok || len(required) != 0 {
		t.Fatalf("project_list_files required = %#v", tools[0].Function.Parameters["required"])
	}
}

func TestCommentReplyAgentUsesProjectContextAndAnySearch(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	var aiRequests int
	aiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aiRequests++
		var payload struct {
			Messages []chatMessage `json:"messages"`
			Tools    []chatTool    `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		if len(payload.Tools) != 7 || payload.Tools[5].Function.Name != "anysearch_search" || payload.Tools[6].Function.Name != "anysearch_extract" {
			t.Errorf("agent tools = %+v", payload.Tools)
		}
		if aiRequests == 1 {
			prompt := payload.Messages[1].Content
			for _, expected := range []string{"评论触发", "用于验证项目流程", "完整的项目描述", "普通讨论：当前使用 SQLite", "@AI 登录状态应该如何保存？", "v0.1", "# 架构决策"} {
				if !strings.Contains(prompt, expected) {
					t.Errorf("agent project context missing %q", expected)
				}
			}
		}
		var message map[string]any
		switch aiRequests {
		case 1:
			message = map[string]any{"role": "assistant", "content": "", "tool_calls": []map[string]any{{
				"id": "call-search", "type": "function", "function": map[string]string{"name": "anysearch_search", "arguments": `{"query":"SQLite 会话存储","max_results":3}`},
			}}}
		case 2:
			if !strings.Contains(payload.Messages[len(payload.Messages)-1].Content, "https://example.com/session") {
				t.Errorf("search result was not returned to model: %+v", payload.Messages)
			}
			message = map[string]any{"role": "assistant", "content": "", "tool_calls": []map[string]any{{
				"id": "call-extract", "type": "function", "function": map[string]string{"name": "anysearch_extract", "arguments": `{"url":"https://example.com/session"}`},
			}}}
		default:
			if !strings.Contains(payload.Messages[len(payload.Messages)-1].Content, "会话表需要定期清理过期记录") {
				t.Errorf("extracted page was not returned to model: %+v", payload.Messages)
			}
			message = map[string]any{"role": "assistant", "content": `{"comment":"建议使用会话表并清理过期记录。[参考资料](https://example.com/session)"}`}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": message}}})
	}))
	defer aiServer.Close()
	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if r.Header.Get("Authorization") != "Bearer search-key" || r.Header.Get("X-Anysearch-Client") != "mcp/1.0.0" {
			t.Errorf("unexpected MCP headers: %+v", r.Header)
		}
		switch request.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session-test")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "serverInfo": map[string]string{"name": "anysearch", "version": "test"}}})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			if r.Header.Get("Mcp-Session-Id") != "session-test" {
				t.Errorf("missing MCP session header: %+v", r.Header)
			}
			name, _ := request.Params["name"].(string)
			text := "## Search Results\nhttps://example.com/session"
			if name == "extract" {
				text = "# 会话设计\n会话表需要定期清理过期记录。"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}})
		default:
			t.Errorf("unexpected MCP method: %s", request.Method)
		}
	}))
	defer mcpServer.Close()
	originalEndpoint := anySearchEndpoint
	anySearchEndpoint = mcpServer.URL
	t.Cleanup(func() { anySearchEndpoint = originalEndpoint })
	configureTestAI(t, s, aiServer.URL)
	if err := s.putSettings(map[string]string{"ai_search_enabled": "1", "anysearch_api_key": "search-key"}); err != nil {
		t.Fatal(err)
	}
	projectID := createTestProject(t, s, admin, "评论触发")
	for _, comment := range []struct {
		id   string
		body string
	}{{"c-context", "普通讨论：当前使用 SQLite"}, {"c-question", "@AI 登录状态应该如何保存？"}} {
		if _, err := s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,0)", comment.id, projectID, "测试管理员", "测", comment.body, "刚刚"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec("INSERT INTO document_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,?)", "v-test", projectID, "v0.1", "刚刚", "AI 助手", "# 架构决策\n使用 SQLite。", "初始方案", 1); err != nil {
		t.Fatal(err)
	}
	project, err := s.projectByID(projectID)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := s.requestCommentReply(project, "c-question", admin)
	if err != nil {
		t.Fatal(err)
	}
	if reply != "建议使用会话表并清理过期记录。[参考资料](https://example.com/session)" {
		t.Fatalf("agent reply = %q", reply)
	}
	if aiRequests != 3 {
		t.Fatalf("agent AI requests = %d", aiRequests)
	}
}

func TestCommentEditingHistoryAndSoftDeletePermissions(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	author := addTestUser(t, s, "u-comment-author", "评论作者", "comment-author@example.com", "member")
	other := addTestUser(t, s, "u-comment-other", "其他成员", "comment-other@example.com", "member")
	projectID := createTestProject(t, s, admin, "评论历史")
	project, _ := s.projectByID(projectID)
	addUserToTestTeam(t, s, project.TeamID, author.ID, "member")
	addUserToTestTeam(t, s, project.TeamID, other.ID, "member")
	createBody := bytes.NewBufferString(`{"body":"第一版评论"}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/comments", createBody)
	createReq.Header.Set("Authorization", "Bearer "+s.token(author.ID, author.Role))
	createRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(createRes, createReq)
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createRes.Body.Bytes(), &created)
	if createRes.Code != http.StatusCreated || created.ID == "" {
		t.Fatalf("create comment status = %d: %s", createRes.Code, createRes.Body.String())
	}
	patch := func(user User, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID+"/comments/"+created.ID, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.token(user.ID, user.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		return res
	}
	if res := patch(other, `{"body":"越权修改"}`); res.Code != http.StatusForbidden {
		t.Fatalf("other user edit status = %d", res.Code)
	}
	if res := patch(author, `{"body":"第二版评论"}`); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "updatedAt") {
		t.Fatalf("author edit status = %d: %s", res.Code, res.Body.String())
	}
	historyReq := httptest.NewRequest(http.MethodGet, "/api/projects/"+projectID+"/comments/"+created.ID+"/history", nil)
	historyReq.Header.Set("Authorization", "Bearer "+s.token(other.ID, other.Role))
	historyRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(historyRes, historyReq)
	if historyRes.Code != http.StatusOK || !strings.Contains(historyRes.Body.String(), "第一版评论") || !strings.Contains(historyRes.Body.String(), "第二版评论") {
		t.Fatalf("history status = %d: %s", historyRes.Code, historyRes.Body.String())
	}
	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/projects/"+projectID+"/comments/"+created.ID, nil)
	deleteReq.Header.Set("Authorization", "Bearer "+s.token(author.ID, author.Role))
	deleteRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(deleteRes, deleteReq)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("author delete status = %d: %s", deleteRes.Code, deleteRes.Body.String())
	}
	deleted, err := s.commentByID(projectID, created.ID)
	if err != nil || deleted.DeletedAt == "" || deleted.DeletedBy != author.Name {
		t.Fatalf("soft deleted comment = %+v, err = %v", deleted, err)
	}
	visible, _ := s.projectComments(projectID)
	if len(visible) != 0 {
		t.Fatalf("AI-visible comments include deleted: %+v", visible)
	}
	adminComments, _ := s.projectCommentsIncludingDeleted(projectID)
	if len(adminComments) != 1 || adminComments[0].DeletedAt == "" {
		t.Fatalf("admin deleted comments = %+v", adminComments)
	}
	historyRes = httptest.NewRecorder()
	historyReq = httptest.NewRequest(http.MethodGet, "/api/projects/"+projectID+"/comments/"+created.ID+"/history", nil)
	historyReq.Header.Set("Authorization", "Bearer "+s.token(other.ID, other.Role))
	s.withAuth(s.projectRoute)(historyRes, historyReq)
	if historyRes.Code != http.StatusNotFound {
		t.Fatalf("member deleted history status = %d, want 404", historyRes.Code)
	}
	historyRes = httptest.NewRecorder()
	historyReq = httptest.NewRequest(http.MethodGet, "/api/projects/"+projectID+"/comments/"+created.ID+"/history", nil)
	historyReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	s.withAuth(s.projectRoute)(historyRes, historyReq)
	if historyRes.Code != http.StatusOK || !strings.Contains(historyRes.Body.String(), "第一版评论") {
		t.Fatalf("admin deleted history status = %d: %s", historyRes.Code, historyRes.Body.String())
	}
}

func TestDocumentIntervalInheritance(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "调度继承")
	project, _ := s.projectByID(projectID)
	if got := s.documentIntervalForProject(project); got != 1440 {
		t.Fatalf("system interval = %d", got)
	}
	teamInterval := 90
	if err := s.putSetting("team:"+project.TeamID+":document_interval_minutes", "90"); err != nil {
		t.Fatal(err)
	}
	project.DocumentIntervalMinutes = nil
	if got := s.documentIntervalForProject(project); got != teamInterval {
		t.Fatalf("team interval = %d", got)
	}
	body := bytes.NewBufferString(`{"documentIntervalMinutes":30}`)
	req := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, body)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("project interval status = %d: %s", res.Code, res.Body.String())
	}
	project, _ = s.projectByID(projectID)
	if project.DocumentIntervalMinutes == nil || *project.DocumentIntervalMinutes != 30 || s.documentIntervalForProject(project) != 30 {
		t.Fatalf("project interval = %+v", project.DocumentIntervalMinutes)
	}
	body = bytes.NewBufferString(`{"documentIntervalMinutes":null}`)
	req = httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, body)
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res = httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("clear project interval status = %d", res.Code)
	}
	project, _ = s.projectByID(projectID)
	if project.DocumentIntervalMinutes != nil || s.documentIntervalForProject(project) != teamInterval {
		t.Fatalf("inherited interval = %+v", project.DocumentIntervalMinutes)
	}
	if _, err := parseDocumentIntervalOverride(json.RawMessage(`0`)); err == nil {
		t.Fatal("zero document interval accepted")
	}
}

func TestProjectRepositoryPermissionsCRUDAndAgentAudit(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "工程仓库")
	project, _ := s.projectByID(projectID)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		return res
	}
	res := request(http.MethodGet, "/api/projects/"+projectID+"/files", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "README.md") {
		t.Fatalf("repository README status = %d: %s", res.Code, res.Body.String())
	}
	res = request(http.MethodPost, "/api/projects/"+projectID+"/files", `{"path":"docs/specs/API.md","type":"file","content":"# API\n\n初始接口"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create repository file status = %d: %s", res.Code, res.Body.String())
	}
	res = request(http.MethodPut, "/api/projects/"+projectID+"/files/content", `{"path":"docs/specs/API.md","content":"# API\n\n更新后的接口"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "更新后的接口") {
		t.Fatalf("update repository file status = %d: %s", res.Code, res.Body.String())
	}
	res = request(http.MethodPost, "/api/projects/"+projectID+"/files", `{"path":"../outside.md","type":"file","content":"越界"}`)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("path traversal status = %d", res.Code)
	}
	files, err := s.repositoryFiles(projectID)
	if err != nil || len(files) != 4 {
		t.Fatalf("repository files = %+v, err = %v", files, err)
	}
	if files[0].Path != "docs" || files[1].Path != "docs/specs" || files[2].Path != "docs/specs/API.md" || files[3].Path != "README.md" {
		t.Fatalf("repository hierarchy order = %+v", files)
	}
	call := chatToolCall{ID: "call-write", Type: "function"}
	call.Function.Name = "project_write_file"
	call.Function.Arguments = `{"path":"docs/AGENT.md","content":"# Agent 文档"}`
	if _, err := executeProjectTool(s, project, admin, call); err != nil {
		t.Fatal(err)
	}
	item, err := s.repositoryFileByPath(projectID, "docs/AGENT.md")
	if err != nil || item.Content != "# Agent 文档" || !strings.Contains(item.UpdatedBy, "测试管理员 触发") {
		t.Fatalf("agent file = %+v, err = %v", item, err)
	}
	outside := addTestUser(t, s, "u-outside-repo", "外部用户", "outside-repo@example.com", "member")
	if _, err := executeProjectTool(s, project, outside, call); err == nil {
		t.Fatal("outside user modified repository through agent")
	}
	logs, err := s.logs(100)
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]string{}
	for _, entry := range logs {
		actions[entry.Action] = entry.Actor
	}
	if actions["repo.file.create"] == "" || actions["repo.file.update"] == "" {
		t.Fatalf("repository audit = %+v", actions)
	}
	res = request(http.MethodDelete, "/api/projects/"+projectID+"/files/content?path=docs", "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete repository directory status = %d", res.Code)
	}
	files, _ = s.repositoryFiles(projectID)
	if len(files) != 1 || files[0].Path != "README.md" {
		t.Fatalf("repository files after recursive delete = %+v", files)
	}
}

func TestAdminAssignsMultipleTeamsWithOwnerProtection(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	teamA := ensureTestTeam(t, s, admin)
	teamB := createAdditionalTestTeam(t, s, admin, "第二团队")
	member := addTestUser(t, s, "u-multi-team", "多团队用户", "multi-team@example.com", "member")
	update := func(teamIDs []string) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"teamIds": teamIDs, "teamRole": "owner"})
		req := httptest.NewRequest(http.MethodPatch, "/api/admin/users/"+member.ID, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAdmin(s.updateUser)(res, req)
		return res
	}
	if res := update([]string{teamA, teamB}); res.Code != http.StatusOK {
		t.Fatalf("assign multiple teams status = %d: %s", res.Code, res.Body.String())
	}
	teams, err := s.teamsForUser(member)
	if err != nil || len(teams) != 2 {
		t.Fatalf("member teams = %+v, err = %v", teams, err)
	}
	if res := update([]string{teamA}); res.Code != http.StatusOK {
		t.Fatalf("remove team status = %d: %s", res.Code, res.Body.String())
	}
	teams, _ = s.teamsForUser(member)
	if len(teams) != 1 || teams[0].ID != teamA || teams[0].Role != "owner" {
		t.Fatalf("updated member teams = %+v", teams)
	}
	personalTeam := createAdditionalTestTeam(t, s, member, "个人负责团队")
	if res := update([]string{}); res.Code != http.StatusBadRequest {
		t.Fatalf("remove last owner status = %d, want 400", res.Code)
	}
	if role, _ := s.teamRole(personalTeam, member.ID); role != "owner" {
		t.Fatalf("last owner role = %q", role)
	}
}

func TestProjectMemberManagementChangesEditPermission(t *testing.T) {
	s := testServer(t)
	creator := addTestUser(t, s, "u-creator", "创建者", "creator@example.com", "member")
	member := addTestUser(t, s, "u-member", "协作成员", "member@example.com", "member")
	projectID := createTestProject(t, s, creator, "成员协作")
	project, _ := s.projectByID(projectID)
	addUserToTestTeam(t, s, project.TeamID, member.ID, "member")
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
	admin := testUser(t, s, "admin@example.com")
	teamID := ensureTestTeam(t, s, admin)
	addUserToTestTeam(t, s, teamID, member.ID, "member")
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewBufferString(`{"teamId":"`+teamID+`","title":"无权限项目","summary":"不应创建"}`))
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
	if err := s.putSetting("captcha_enabled", "0"); err != nil {
		t.Fatal(err)
	}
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
	project, _ := s.projectByID(projectID)
	addUserToTestTeam(t, s, project.TeamID, member.ID, "member")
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

func TestAdminCanDeleteAllComments(t *testing.T) {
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
	}{{"member AI", member, "c-ai", http.StatusNotFound}, {"admin human", admin, "c-human", http.StatusNoContent}, {"admin AI", admin, "c-ai", http.StatusNoContent}, {"missing", admin, "c-missing", http.StatusNotFound}} {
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
		t.Fatal("human comment was hard deleted")
	}
}

func TestAllProjectStatusChangesTriggerWebhook(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "全阶段推送")
	requests := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"errcode":0}`))
	}))
	defer receiver.Close()
	if err := s.putSettings(map[string]string{"webhook_url": receiver.URL, "webhook_enabled": "1", "webhook_events": "status_change"}); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"paused", "paused", "analysis", "idea"} {
		req := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, strings.NewReader(`{"status":"`+status+`"}`))
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("status %s response = %d: %s", status, res.Code, res.Body.String())
		}
	}
	if requests != 3 {
		t.Fatalf("status webhook requests = %d, want 3", requests)
	}
}

func TestWebhookMarkdownConvertsGFMTablesAndBalancesTruncation(t *testing.T) {
	input := "### AI 回复\n\n| # | 待明确 | 需要的结论形式 |\n|---|---|---|\n| 1 | 目标用户 | 一句话定位 |\n\n- **列表**\n![架构图](https://example.com/architecture.png)"
	output := sanitizeWebhookMarkdown(input)
	for _, expected := range []string{"**AI 回复**", "**1**", "• **待明确**：目标用户", "• **需要的结论形式**：一句话定位", "• **列表**", "[架构图](https://example.com/architecture.png)"} {
		if !strings.Contains(output, expected) {
			t.Errorf("webhook markdown missing %q:\n%s", expected, output)
		}
	}
	if strings.Contains(output, "|---") || strings.Contains(output, "```") {
		t.Fatalf("unsupported markdown remains: %s", output)
	}
	v2 := sanitizeWebhookMarkdownV2("<font color=\"info\">**重点**</font>\n" + input + "\n```go\nfmt.Println(\"ok\")\n```")
	for _, expected := range []string{"**重点**", "| # | 待明确 | 需要的结论形式 |", "|---|---|---|", "```go", "[架构图](https://example.com/architecture.png)"} {
		if !strings.Contains(v2, expected) {
			t.Errorf("markdown v2 missing %q:\n%s", expected, v2)
		}
	}
	if strings.Contains(v2, "<font") {
		t.Fatalf("markdown v2 contains unsupported font color: %s", v2)
	}
	truncated := limitWebhookContent("**" + strings.Repeat("测", 2000) + "\n[资料](https://example.com)")
	if !strings.HasSuffix(truncated, "…") || strings.Count(truncated, "**")%2 != 0 || !strings.Contains(truncated, "测") {
		t.Fatalf("unbalanced truncated markdown: %q", truncated)
	}
	truncatedV2 := limitWebhookContentV2("```go\n" + strings.Repeat("测", 2000))
	if strings.Count(truncatedV2, "```")%2 != 0 {
		t.Fatalf("unclosed code fence: %q", truncatedV2)
	}
}

func TestRichProjectWebhookMarkdownCards(t *testing.T) {
	s := testServer(t)
	var messages []map[string]any
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		messages = append(messages, payload)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer receiver.Close()
	if err := s.putSettings(map[string]string{"webhook_url": receiver.URL, "webhook_app_url": "https://ideaops.example.com", "webhook_enabled": "1", "webhook_events": "new_idea,ai_analysis,ai_score,comment_create,document_update,status_change"}); err != nil {
		t.Fatal(err)
	}
	project := Project{ID: "p-123", Title: "知识库 *AI*", Summary: "提升 <检索> 质量", Status: "done"}
	analysis := aiAnalysis{Score: 91, Label: "优先推进", Comment: "**先验证核心流程**\n> 控制冷启动风险"}
	if err := s.sendProjectAnalysisWebhook(project, analysis); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectDocumentWebhook(project, DocumentVersion{Label: "v0.2", ChangeSummary: "补充 **评测计划**"}); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectStatusWebhook(project, "已完成"); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectCommentWebhook(project, Comment{Author: "研发成员", Body: "建议补充 **灰度方案**"}); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectScoreWebhook(project, 76, analysis); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectCreatedWebhook(project); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 12 {
		t.Fatalf("messages = %d, want 12", len(messages))
	}
	markdownContent := func(index int) string {
		t.Helper()
		if messages[index]["msgtype"] != "markdown_v2" {
			t.Fatalf("message %d type = %v", index, messages[index]["msgtype"])
		}
		body := messages[index]["markdown_v2"].(map[string]any)
		return body["content"].(string)
	}
	cardContent := func(index int) map[string]any {
		t.Helper()
		if messages[index]["msgtype"] != "template_card" {
			t.Fatalf("message %d type = %v", index, messages[index]["msgtype"])
		}
		return messages[index]["template_card"].(map[string]any)
	}
	analysisCard := cardContent(0)
	if analysisCard["card_type"] != "text_notice" || analysisCard["emphasis_content"].(map[string]any)["title"] != "91 / 100" {
		t.Fatalf("analysis card = %+v", analysisCard)
	}
	if analysisCard["card_action"].(map[string]any)["url"] != "https://ideaops.example.com/project?id=p-123" {
		t.Fatalf("analysis card action = %+v", analysisCard["card_action"])
	}
	analysisMarkdown := markdownContent(1)
	for _, expected := range []string{"# AI 智能分析完成", "## 知识库 \\*AI\\*", "提升 &lt;检索&gt; 质量", "**先验证核心流程**", "> 控制冷启动风险"} {
		if !strings.Contains(analysisMarkdown, expected) {
			t.Errorf("analysis markdown missing %q:\n%s", expected, analysisMarkdown)
		}
	}
	if !strings.Contains(markdownContent(3), "补充 **评测计划**") {
		t.Fatalf("document markdown = %s", markdownContent(3))
	}
	if !strings.Contains(markdownContent(5), "**已完成**") || !strings.Contains(markdownContent(5), "`IDEA-123`") {
		t.Fatalf("status markdown = %s", markdownContent(5))
	}
	if !strings.Contains(markdownContent(7), "灰度方案") {
		t.Fatalf("comment markdown = %s", markdownContent(7))
	}
	if !strings.Contains(markdownContent(9), "76 → 91 / 100") {
		t.Fatalf("score markdown = %s", markdownContent(9))
	}
	if !strings.Contains(markdownContent(11), "项目说明") {
		t.Fatalf("created markdown = %s", markdownContent(11))
	}
}

func TestWebhookRejectsInvalidApplicationURL(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	req := httptest.NewRequest(http.MethodPut, "/api/settings/webhook", bytes.NewBufferString(`{"url":"","appUrl":"javascript:alert(1)","enabled":false,"events":[]}`))
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAdmin(s.updateWebhook)(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid app URL status = %d", res.Code)
	}
}

func TestDefaultPromptUpgradePreservesCustomTemplates(t *testing.T) {
	s := testServer(t)
	if err := s.putSettings(map[string]string{"ai_analysis_prompt": legacyAnalysisPrompt, "ai_document_prompt": legacyDocumentPrompt, "ai_system_prompt": legacySystemPrompt}); err != nil {
		t.Fatal(err)
	}
	if err := s.upgradeDefaultPrompts(); err != nil {
		t.Fatal(err)
	}
	if got := s.setting("ai_analysis_prompt"); got != defaultAnalysisPrompt || !strings.Contains(got, "GitHub 风格 Markdown") {
		t.Fatalf("analysis prompt was not upgraded: %q", got)
	}
	if got := s.setting("ai_document_prompt"); got != defaultDocumentPrompt || !strings.Contains(got, "测试与发布验证") {
		t.Fatalf("document prompt was not upgraded: %q", got)
	}
	if got := s.setting("ai_system_prompt"); got != defaultSystemPrompt {
		t.Fatalf("system prompt was not upgraded: %q", got)
	}
	custom := "我的自定义工程分析 {{title}}"
	if err := s.putSetting("ai_analysis_prompt", custom); err != nil {
		t.Fatal(err)
	}
	if err := s.upgradeDefaultPrompts(); err != nil {
		t.Fatal(err)
	}
	if got := s.setting("ai_analysis_prompt"); got != custom {
		t.Fatalf("custom prompt overwritten: %q", got)
	}
}

func registerTestUser(t *testing.T, s *Server, name, email string) (User, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name, "email": email, "password": "registered-password"})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewReader(body))
	res := httptest.NewRecorder()
	s.register(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("register status = %d: %s", res.Code, res.Body.String())
	}
	var response struct {
		Token string `json:"token"`
		User  User   `json:"user"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &response)
	return response.User, response.Token
}

func TestGuestRegistrationIsolationAndMultipleTeams(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	adminProject := createTestProject(t, s, admin, "管理员私有项目")
	guest, token := registerTestUser(t, s, "新游客", "guest@example.com")
	if guest.Role != "guest" {
		t.Fatalf("registered role = %s", guest.Role)
	}
	state, err := s.projectsForUser(guest)
	if err != nil || len(state) != 0 {
		t.Fatalf("guest projects = %+v", state)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/projects/"+adminProject, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("guest project read status = %d", res.Code)
	}
	first := ensureTestTeam(t, s, guest)
	guest, _ = s.userByID(guest.ID)
	second := createAdditionalTestTeam(t, s, guest, "第二个团队")
	if first == second {
		t.Fatal("ensureTestTeam unexpectedly reused team")
	}
	teams, err := s.teamsForUser(guest)
	if err != nil || len(teams) != 2 {
		t.Fatalf("guest teams = %+v, err = %v", teams, err)
	}
	createBody, _ := json.Marshal(map[string]any{"teamId": first, "title": "游客自己的团队项目", "summary": "验证归属"})
	createReq := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(createBody))
	createReq.Header.Set("Authorization", "Bearer "+token)
	createRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(createRes, createReq)
	if createRes.Code != http.StatusCreated {
		t.Fatalf("guest project create status = %d: %s", createRes.Code, createRes.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(createRes.Body.Bytes(), &created)
	projectID := created.ID
	firstProject, _ := s.projectByID(projectID)
	if firstProject.TeamID != first {
		t.Fatalf("project team = %s, want %s", firstProject.TeamID, first)
	}
	for _, team := range teams {
		if team.Role != "owner" {
			t.Fatalf("creator team role = %s", team.Role)
		}
	}
}

func TestTeamOwnerPermissionsAndWebhookIsolation(t *testing.T) {
	s := testServer(t)
	owner := addTestUser(t, s, "u-owner", "团队负责人", "owner@example.com", "member")
	other := addTestUser(t, s, "u-other", "其他用户", "other@example.com", "member")
	teamA := ensureTestTeam(t, s, owner)
	teamB := createAdditionalTestTeam(t, s, owner, "团队 B")
	addUserToTestTeam(t, s, teamA, other.ID, "member")
	for _, test := range []struct {
		path string
		user User
		want int
	}{{"/api/teams/" + teamA, other, http.StatusForbidden}, {"/api/admin/users", owner, http.StatusForbidden}} {
		req := httptest.NewRequest(http.MethodPatch, test.path, bytes.NewBufferString(`{"name":"越权修改"}`))
		req.Header.Set("Authorization", "Bearer "+s.token(test.user.ID, test.user.Role))
		res := httptest.NewRecorder()
		if test.path == "/api/admin/users" {
			s.withAdmin(s.listUsers)(res, req)
		} else {
			s.withAuth(s.teamRoute)(res, req)
		}
		if res.Code != test.want {
			t.Fatalf("%s status = %d, want %d", test.path, res.Code, test.want)
		}
	}
	projectA := createTestProject(t, s, owner, "团队 A 项目")
	projectB := createTestProject(t, s, owner, "团队 B 项目")
	first, _ := s.projectByID(projectA)
	second, _ := s.projectByID(projectB)
	first.TeamID, second.TeamID = teamA, teamB
	_, _ = s.db.Exec("UPDATE projects SET team_id=? WHERE id=?", teamA, projectA)
	_, _ = s.db.Exec("UPDATE projects SET team_id=? WHERE id=?", teamB, projectB)
	_, _ = s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES('c-owner-ai',?,'AI 助手','AI','内容','刚刚',1)", projectA)
	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/projects/"+projectA+"/comments/c-owner-ai", nil)
	deleteReq.Header.Set("Authorization", "Bearer "+s.token(owner.ID, owner.Role))
	deleteRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(deleteRes, deleteReq)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("team owner delete AI status = %d: %s", deleteRes.Code, deleteRes.Body.String())
	}
	var requestsA, requestsB int
	receiverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { requestsA++; _, _ = w.Write([]byte(`{"errcode":0}`)) }))
	defer receiverA.Close()
	receiverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { requestsB++; _, _ = w.Write([]byte(`{"errcode":0}`)) }))
	defer receiverB.Close()
	if err := s.putSettings(map[string]string{"team:" + teamA + ":url": receiverA.URL, "team:" + teamA + ":enabled": "1", "team:" + teamA + ":events": "ai_analysis", "team:" + teamB + ":url": receiverB.URL, "team:" + teamB + ":enabled": "1", "team:" + teamB + ":events": "ai_analysis"}); err != nil {
		t.Fatal(err)
	}
	if err := s.sendProjectAnalysisWebhook(first, aiAnalysis{Score: 80, Label: "A", Comment: "A"}); err != nil {
		t.Fatal(err)
	}
	if requestsA != 1 || requestsB != 0 {
		t.Fatalf("team A webhook counts = %d/%d", requestsA, requestsB)
	}
	if err := s.sendProjectAnalysisWebhook(second, aiAnalysis{Score: 81, Label: "B", Comment: "B"}); err != nil {
		t.Fatal(err)
	}
	if requestsA != 1 || requestsB != 1 {
		t.Fatalf("team B webhook counts = %d/%d", requestsA, requestsB)
	}
}

func TestProjectCreationRequiresExplicitAIAT(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	var requests int
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": `{"score":80,"label":"完成","comment":"完成"}`}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL)
	_ = s.putSetting("ai_auto_analyze", "1")
	createTestProject(t, s, admin, "不触发 AI")
	jobs, _ := s.aiJobs(10)
	if len(jobs) != 0 || requests != 0 {
		t.Fatalf("project without @AI triggered AI: jobs=%d requests=%d", len(jobs), requests)
	}
	createTestProject(t, s, admin, "明确调用 AI")
	jobs, _ = s.aiJobs(10)
	if len(jobs) != 0 {
		t.Fatal("test factory must not include @AI by default")
	}
	teamID := ensureTestTeam(t, s, admin)
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewBufferString(`{"teamId":"`+teamID+`","title":"明确调用","summary":"调用 AI","description":"请 @AI 分析工程可行性"}`))
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("explicit AI create status = %d", res.Code)
	}
	var created struct {
		JobID string `json:"jobId"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &created)
	if created.JobID == "" {
		t.Fatal("explicit @AI did not queue analysis")
	}
}

func TestAdminDeleteUserProtections(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	owner := addTestUser(t, s, "u-owner", "负责人", "owner@example.com", "member")
	ensureTestTeam(t, s, owner)
	guest := addTestUser(t, s, "u-guest", "游客", "guest@example.com", "guest")
	for _, test := range []struct {
		id   string
		want int
	}{{admin.ID, http.StatusBadRequest}, {owner.ID, http.StatusBadRequest}, {guest.ID, http.StatusNoContent}} {
		req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/"+test.id, nil)
		req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
		res := httptest.NewRecorder()
		s.withAdmin(s.deleteUser)(res, req)
		if res.Code != test.want {
			t.Fatalf("delete %s status = %d, want %d: %s", test.id, res.Code, test.want, res.Body.String())
		}
	}
}

func TestDesignPhaseDocumentFlowAndGraduate(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	member := addTestUser(t, s, "u-design-member", "设计成员", "design-member@example.com", "member")

	var aiRequests atomic.Int32
	aiReceiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aiRequests.Add(1)
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		content := `{"content":"# 设计稿\n\n## 三、需求与功能设计\n| 功能 | 变更 | 优先级 |\n| --- | --- | --- |\n| 登录 | 新增 | P0 |","summary":"吸收讨论中的新增功能"}`
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content}}}})
	}))
	defer aiReceiver.Close()
	configureTestAI(t, s, aiReceiver.URL+"/v1")

	var webhookRequests atomic.Int32
	webhookReceiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		webhookRequests.Add(1)
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer webhookReceiver.Close()
	if err := s.putSettings(map[string]string{
		"webhook_url": webhookReceiver.URL, "webhook_enabled": "1",
		"webhook_events": "design_update,project_graduate,project_delete",
	}); err != nil {
		t.Fatal(err)
	}

	// 创建项目时不传 phase，默认为设计阶段。
	teamID := ensureTestTeam(t, s, admin)
	body, _ := json.Marshal(map[string]any{"teamId": teamID, "title": "设计流程项目", "summary": "验证设计阶段", "description": "详细描述"})
	req := httptest.NewRequest(http.MethodPost, "/api/projects", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", res.Code, res.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &created)
	project, err := s.projectByID(created.ID)
	if err != nil || project.Phase != "design" {
		t.Fatalf("default phase = %q, err = %v", project.Phase, err)
	}

	// 讨论后 AI 生成设计文档（d0.x），写入 design_versions 而非 document_versions。
	commentBody := bytes.NewBufferString(`{"body":"【新增功能】建议增加微信登录"}`)
	commentReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+created.ID+"/comments", commentBody)
	commentReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	commentReq.Header.Set("Content-Type", "application/json")
	commentRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(commentRes, commentReq)
	if commentRes.Code != http.StatusCreated {
		t.Fatalf("comment status = %d: %s", commentRes.Code, commentRes.Body.String())
	}
	version, generated, err := s.generateDocumentForProject(created.ID, true)
	if err != nil || !generated || version.Label != "d0.1" || len(project.DocumentVersions) != 0 {
		t.Fatalf("design generation: generated=%v version=%+v err=%v", generated, version, err)
	}
	project, _ = s.projectByID(created.ID)
	if len(project.DesignVersions) != 1 || !strings.Contains(project.DesignVersions[0].Content, "微信登录") && !strings.Contains(project.DesignVersions[0].Content, "新增") {
		t.Fatalf("design versions = %+v", project.DesignVersions)
	}

	// 手动保存设计文档版本。
	saveBody := bytes.NewBufferString(`{"content":"# 设计稿 v2","changeSummary":"手动调整"}`)
	saveReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+created.ID+"/design", saveBody)
	saveReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	saveReq.Header.Set("Content-Type", "application/json")
	saveRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(saveRes, saveReq)
	if saveRes.Code != http.StatusCreated {
		t.Fatalf("design save status = %d: %s", saveRes.Code, saveRes.Body.String())
	}
	var savedVersion DocumentVersion
	_ = json.Unmarshal(saveRes.Body.Bytes(), &savedVersion)
	if savedVersion.Label != "d0.2" {
		t.Fatalf("manual design version label = %q", savedVersion.Label)
	}

	// 团队成员中的普通成员不能转正。
	addUserToTestTeam(t, s, teamID, member.ID, "member")
	graduate := func(user User) *httptest.ResponseRecorder {
		t.Helper()
		graduateReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+created.ID+"/graduate", nil)
		graduateReq.Header.Set("Authorization", "Bearer "+s.token(user.ID, user.Role))
		graduateRes := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(graduateRes, graduateReq)
		return graduateRes
	}
	if res := graduate(member); res.Code != http.StatusForbidden {
		t.Fatalf("member graduate status = %d", res.Code)
	}
	graduateRes := graduate(admin)
	if graduateRes.Code != http.StatusOK {
		t.Fatalf("admin graduate status = %d: %s", graduateRes.Code, graduateRes.Body.String())
	}
	var graduated Project
	_ = json.Unmarshal(graduateRes.Body.Bytes(), &graduated)
	if graduated.Phase != "development" || graduated.Status != "doing" {
		t.Fatalf("graduated project = %+v", graduated)
	}
	// 转正后设计文档锁定，且定稿设计稿迁移为首个正式项目文档。
	locked := graduate(admin)
	if locked.Code != http.StatusBadRequest {
		t.Fatalf("second graduate status = %d", locked.Code)
	}
	project, _ = s.projectByID(created.ID)
	if len(project.DocumentVersions) != 1 || project.DocumentVersions[0].Label != "v0.1" || !strings.Contains(project.DocumentVersions[0].Content, "设计稿 v2") {
		t.Fatalf("migrated documents = %+v", project.DocumentVersions)
	}
	lockSave := httptest.NewRequest(http.MethodPost, "/api/projects/"+created.ID+"/design", bytes.NewBufferString(`{"content":"x"}`))
	lockSave.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	lockSave.Header.Set("Content-Type", "application/json")
	lockRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(lockRes, lockSave)
	if lockRes.Code != http.StatusBadRequest {
		t.Fatalf("locked design save status = %d", lockRes.Code)
	}

	// 删除项目触发 project_delete 通知；转正与删除的 Webhook 均已送达。
	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/projects/"+created.ID, nil)
	deleteReq.Header.Set("Authorization", "Bearer "+s.token(admin.ID, admin.Role))
	deleteRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(deleteRes, deleteReq)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", deleteRes.Code)
	}
	if webhookRequests.Load() < 2 {
		t.Fatalf("webhook requests = %d", webhookRequests.Load())
	}
	var leftoverDesign int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM design_versions WHERE project_id=?", created.ID).Scan(&leftoverDesign)
	if leftoverDesign != 0 {
		t.Fatalf("design versions left after delete = %d", leftoverDesign)
	}
}

func TestDeliveryPipelineFlow(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "外包交付项目")
	token := s.token(admin.ID, admin.Role)

	call := func(method, path string, body any, want int) []byte {
		t.Helper()
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != want {
			t.Fatalf("%s %s status = %d, want %d: %s", method, path, res.Code, want, res.Body.String())
		}
		return res.Body.Bytes()
	}

	// 需求：录入 → 修改生成新版本 → 确认
	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/requirements",
		map[string]any{"title": "登录功能", "body": "支持账密登录", "acceptanceCriteria": "正确账密可登录", "priority": "p0"}, http.StatusCreated)
	created := call(http.MethodGet, "/api/projects/"+projectID+"/delivery/requirements", nil, http.StatusOK)
	var requirements []Requirement
	_ = json.Unmarshal(created, &requirements)
	if len(requirements) != 1 || requirements[0].Priority != "P0" || requirements[0].Status != "draft" {
		t.Fatalf("requirements = %+v", requirements)
	}
	reqID := requirements[0].ID
	call(http.MethodPatch, "/api/projects/"+projectID+"/delivery/requirements/"+reqID,
		map[string]any{"title": "登录功能", "body": "支持账密+验证码登录", "acceptanceCriteria": "正确账密可登录", "priority": "P0", "changeSummary": "增加验证码"}, http.StatusOK)
	versionsRaw := call(http.MethodGet, "/api/projects/"+projectID+"/delivery/requirements/"+reqID+"/versions", nil, http.StatusOK)
	var versions []RequirementVersion
	_ = json.Unmarshal(versionsRaw, &versions)
	if len(versions) != 2 || versions[0].Version != 2 || versions[0].ChangeSummary == "" {
		t.Fatalf("versions = %+v", versions)
	}
	confirmedRaw := call(http.MethodPost, "/api/projects/"+projectID+"/delivery/requirements/"+reqID+"/confirm", nil, http.StatusOK)
	var confirmed Requirement
	_ = json.Unmarshal(confirmedRaw, &confirmed)
	if confirmed.Status != "confirmed" || confirmed.ConfirmedBy != admin.Name {
		t.Fatalf("confirmed = %+v", confirmed)
	}

	// 测试：失败 → 禁止交付 → 修复 → 允许交付
	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/test-cases",
		map[string]any{"requirementId": reqID, "title": "正确账密登录", "steps": "输入账密", "expected": "进入首页"}, http.StatusCreated)
	var cases []TestCase
	_ = json.Unmarshal(call(http.MethodGet, "/api/projects/"+projectID+"/delivery/test-cases", nil, http.StatusOK), &cases)
	caseID := cases[0].ID
	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/test-cases/"+caseID+"/results",
		map[string]any{"outcome": "fail", "note": "验证码未发送", "log": "sms timeout"}, http.StatusCreated)

	blockedBody := &bytes.Buffer{}
	encoded, _ := json.Marshal(map[string]any{"title": "首版交付", "description": "含登录功能"})
	req := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries", bytes.NewReader(encoded))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(res, req)
	if res.Code != http.StatusConflict {
		t.Fatalf("blocked delivery status = %d: %s", res.Code, res.Body.String())
	}
	_ = blockedBody

	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/test-cases/"+caseID+"/fix", nil, http.StatusOK)
	var delivery Delivery
	_ = json.Unmarshal(call(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries",
		map[string]any{"title": "首版交付", "description": "含登录功能"}, http.StatusCreated), &delivery)
	if delivery.Version != "v1.0" || delivery.Status != "delivered" || len(delivery.Snapshot) == 0 {
		t.Fatalf("delivery = %+v", delivery)
	}
	if len(delivery.Snapshot) == 0 || delivery.Snapshot[0].Path == "" {
		t.Fatalf("delivery snapshot empty: %+v", delivery.Snapshot)
	}

	// 客户验收：添加客户 → 工作台可见 → 驳回必须填意见 → 通过后进入验收阶段
	clientUser := addTestUser(t, s, "u-client", "客户甲", "client@example.com", "guest")
	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/clients", map[string]any{"email": "client@example.com"}, http.StatusOK)
	clientToken := s.token(clientUser.ID, clientUser.Role)
	clientReq := httptest.NewRequest(http.MethodGet, "/api/acceptance", nil)
	clientReq.Header.Set("Authorization", "Bearer "+clientToken)
	clientRes := httptest.NewRecorder()
	s.withAuth(s.acceptanceWorkbench)(clientRes, clientReq)
	var acceptance []struct {
		Delivery
		ProjectTitle string `json:"projectTitle"`
	}
	_ = json.Unmarshal(clientRes.Body.Bytes(), &acceptance)
	if len(acceptance) != 1 || acceptance[0].ProjectTitle != "外包交付项目" {
		t.Fatalf("acceptance = %+v", acceptance)
	}

	deliveryID := delivery.ID
	rejectNoNote := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries/"+deliveryID+"/reject", bytes.NewReader([]byte(`{}`)))
	rejectNoNote.Header.Set("Authorization", "Bearer "+clientToken)
	rejectNoNote.Header.Set("Content-Type", "application/json")
	rejectRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(rejectRes, rejectNoNote)
	if rejectRes.Code != http.StatusBadRequest {
		t.Fatalf("reject without note status = %d", rejectRes.Code)
	}
	rejectReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries/"+deliveryID+"/reject", bytes.NewReader([]byte(`{"note":"验证码流程缺失"}`)))
	rejectReq.Header.Set("Authorization", "Bearer "+clientToken)
	rejectReq.Header.Set("Content-Type", "application/json")
	rejectDone := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(rejectDone, rejectReq)
	if rejectDone.Code != http.StatusOK {
		t.Fatalf("reject status = %d: %s", rejectDone.Code, rejectDone.Body.String())
	}
	var rejected Delivery
	_ = json.Unmarshal(rejectDone.Body.Bytes(), &rejected)
	if rejected.Status != "rejected" {
		t.Fatalf("rejected = %+v", rejected)
	}
	project, _ := s.projectByID(projectID)
	if project.DeliveryStage != "change" {
		t.Fatalf("stage after reject = %s", project.DeliveryStage)
	}

	// 需求变更单：客户发起，开发方确认后生效
	coRaw := call(http.MethodPost, "/api/projects/"+projectID+"/delivery/change-orders",
		map[string]any{"requirementId": reqID, "title": "增加微信登录", "reason": "客户要求", "workload": "3人日", "costImpact": "+5000", "scheduleImpact": "+2天"}, http.StatusCreated)
	var orders []ChangeOrder
	_ = json.Unmarshal(coRaw, &orders)
	if len(orders) != 1 || orders[0].Status != "pending" {
		t.Fatalf("orders = %+v", orders)
	}
	decideRaw := call(http.MethodPost, "/api/projects/"+projectID+"/delivery/change-orders/"+orders[0].ID, map[string]any{"approve": true}, http.StatusOK)
	var decided []ChangeOrder
	_ = json.Unmarshal(decideRaw, &decided)
	if decided[0].Status != "approved" || decided[0].DecidedBy != admin.Name {
		t.Fatalf("decided = %+v", decided[0])
	}

	// 再次交付：有驳回/变更历史 → 阶段记为 redelivery
	var redelivery Delivery
	_ = json.Unmarshal(call(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries",
		map[string]any{"title": "二版交付", "description": "补验证码"}, http.StatusCreated), &redelivery)
	if redelivery.Version != "v1.1" {
		t.Fatalf("redelivery version = %s", redelivery.Version)
	}
	project, _ = s.projectByID(projectID)
	if project.DeliveryStage != "redelivery" {
		t.Fatalf("stage after redelivery = %s", project.DeliveryStage)
	}

	// 客户通过 → acceptance；归档 → archived
	acceptReq := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/deliveries/"+redelivery.ID+"/accept", bytes.NewReader([]byte(`{"note":"验收通过"}`)))
	acceptReq.Header.Set("Authorization", "Bearer "+clientToken)
	acceptReq.Header.Set("Content-Type", "application/json")
	acceptRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(acceptRes, acceptReq)
	if acceptRes.Code != http.StatusOK {
		t.Fatalf("accept status = %d: %s", acceptRes.Code, acceptRes.Body.String())
	}
	project, _ = s.projectByID(projectID)
	if project.DeliveryStage != "acceptance" {
		t.Fatalf("stage after accept = %s", project.DeliveryStage)
	}
	call(http.MethodPost, "/api/projects/"+projectID+"/delivery/pipeline", map[string]any{"stage": "archived"}, http.StatusOK)
	project, _ = s.projectByID(projectID)
	if project.DeliveryStage != "archived" {
		t.Fatalf("stage after archive = %s", project.DeliveryStage)
	}
}

func TestAIBreakdownDraftRequiresApproval(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		content := `{"requirements":[{"title":"登录功能","body":"账密登录","acceptanceCriteria":"正确账密可登录","priority":"P0"}],"tasks":[{"requirementTitle":"登录功能","title":"实现登录接口"}]}`
		if len(payload.Messages) > 1 && strings.Contains(payload.Messages[1].Content, "测试用例") {
			content = `{"cases":[{"requirementTitle":"登录功能","title":"正常登录","steps":"输入账密","expected":"进入首页"}]}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": content}}}})
	}))
	defer receiver.Close()
	configureTestAI(t, s, receiver.URL+"/v1")
	if err := s.putSetting("ai_approval_required", "1"); err != nil {
		t.Fatal(err)
	}
	projectID := createTestProject(t, s, admin, "审批拆解项目")

	s.runBreakdownJob("job-test-1", projectID, admin)
	approvals, _ := s.projectApprovals(projectID)
	if len(approvals) != 1 || approvals[0].Kind != "requirement_breakdown" || approvals[0].Status != "pending" {
		t.Fatalf("approvals = %+v", approvals)
	}
	requirements, _ := s.projectRequirements(projectID)
	if len(requirements) != 0 {
		t.Fatalf("requirements should stay empty before approval: %+v", requirements)
	}

	token := s.token(admin.ID, admin.Role)
	decide := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/approvals/"+approvals[0].ID, bytes.NewReader([]byte(`{"approve":true}`)))
	decide.Header.Set("Authorization", "Bearer "+token)
	decide.Header.Set("Content-Type", "application/json")
	decideRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(decideRes, decide)
	if decideRes.Code != http.StatusOK {
		t.Fatalf("approve status = %d: %s", decideRes.Code, decideRes.Body.String())
	}
	requirements, _ = s.projectRequirements(projectID)
	tasks, _ := s.projectTasks(projectID)
	if len(requirements) != 1 || requirements[0].Source != "ai" || len(tasks) != 1 {
		t.Fatalf("requirements = %+v tasks = %+v", requirements, tasks)
	}

	s.runTestGenJob("job-test-2", projectID, admin)
	approvals, _ = s.projectApprovals(projectID)
	if len(approvals) != 2 || approvals[0].Kind != "test_generation" {
		t.Fatalf("testgen approvals = %+v", approvals)
	}
	reject := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/approvals/"+approvals[0].ID, bytes.NewReader([]byte(`{"approve":false,"note":"用例不够"}`)))
	reject.Header.Set("Authorization", "Bearer "+token)
	reject.Header.Set("Content-Type", "application/json")
	rejectRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(rejectRes, reject)
	if rejectRes.Code != http.StatusOK {
		t.Fatalf("reject status = %d", rejectRes.Code)
	}
	cases, _ := s.projectTestCases(projectID)
	if len(cases) != 0 {
		t.Fatalf("test cases should stay empty after reject: %+v", cases)
	}
}

func TestRequirementPriorityLevels(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "优先级项目")
	token := s.token(admin.ID, admin.Role)
	create := func(input map[string]any) Requirement {
		t.Helper()
		encoded, _ := json.Marshal(input)
		req := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/requirements", bytes.NewReader(encoded))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != http.StatusCreated {
			t.Fatalf("create status = %d: %s", res.Code, res.Body.String())
		}
		var created Requirement
		_ = json.Unmarshal(res.Body.Bytes(), &created)
		return created
	}
	if got := create(map[string]any{"title": "低级需求", "priority": "p3"}); got.Priority != "P3" {
		t.Fatalf("p3 normalized = %q", got.Priority)
	}
	if got := create(map[string]any{"title": "最低需求", "priority": "P4"}); got.Priority != "P4" {
		t.Fatalf("p4 normalized = %q", got.Priority)
	}
	if got := create(map[string]any{"title": "默认需求"}); got.Priority != "P2" {
		t.Fatalf("default priority = %q", got.Priority)
	}
	if got := create(map[string]any{"title": "非法需求", "priority": "P9"}); got.Priority != "P2" {
		t.Fatalf("invalid priority fallback = %q", got.Priority)
	}
}

func TestProjectClientCannotWriteCommentsOrRepository(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "客户权限项目")
	adminToken := s.token(admin.ID, admin.Role)

	addClient := func() (User, string) {
		t.Helper()
		client := addTestUser(t, s, "u-client-2", "客户乙", "client2@example.com", "guest")
		body, _ := json.Marshal(map[string]any{"email": "client2@example.com"})
		req := httptest.NewRequest(http.MethodPost, "/api/projects/"+projectID+"/delivery/clients", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+adminToken)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("add client status = %d: %s", res.Code, res.Body.String())
		}
		return client, s.token(client.ID, client.Role)
	}
	client, clientToken := addClient()

	post := func(token, path, body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		return res.Code
	}

	// 客户可以查看交付数据（验收需要），但不能写评论、改文件、改项目资料
	if code := post(clientToken, "/api/projects/"+projectID+"/comments", `{"body":"客户留言"}`); code != http.StatusForbidden {
		t.Fatalf("client comment status = %d", code)
	}
	patch := httptest.NewRequest(http.MethodPatch, "/api/projects/"+projectID, bytes.NewBufferString(`{"title":"劫持","summary":"x","description":"x"}`))
	patch.Header.Set("Authorization", "Bearer "+clientToken)
	patch.Header.Set("Content-Type", "application/json")
	patchRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(patchRes, patch)
	if patchRes.Code != http.StatusForbidden {
		t.Fatalf("client project patch status = %d", patchRes.Code)
	}
	put := httptest.NewRequest(http.MethodPut, "/api/projects/"+projectID+"/files/content?path=hack.md", bytes.NewBufferString(`{"path":"hack.md","content":"x"}`))
	put.Header.Set("Authorization", "Bearer "+clientToken)
	put.Header.Set("Content-Type", "application/json")
	putRes := httptest.NewRecorder()
	s.withAuth(s.projectRoute)(putRes, put)
	if putRes.Code != http.StatusForbidden {
		t.Fatalf("client file write status = %d", putRes.Code)
	}
	// 团队成员仍正常
	if code := post(adminToken, "/api/projects/"+projectID+"/comments", `{"body":"团队讨论"}`); code != http.StatusCreated {
		t.Fatalf("admin comment status = %d", code)
	}
	project, _ := s.projectByID(projectID)
	if len(project.Comments) != 1 || project.Comments[0].Author != admin.Name {
		t.Fatalf("comments = %+v", project.Comments)
	}
	_ = client
}

func TestLoginRateLimitLocksAfterRepeatedFailures(t *testing.T) {
	s := testServer(t)
	if err := s.putSetting("captcha_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	attempt := func() int {
		t.Helper()
		body := bytes.NewBufferString(`{"email":"admin@example.com","password":"wrong-password"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.login(res, req)
		return res.Code
	}
	for index := 0; index < 5; index++ {
		if code := attempt(); code != http.StatusUnauthorized {
			t.Fatalf("failure %d status = %d", index, code)
		}
	}
	if code := attempt(); code != http.StatusTooManyRequests {
		t.Fatalf("locked status = %d", code)
	}
	// 锁定期间即使密码正确也拒绝
	body := bytes.NewBufferString(`{"email":"admin@example.com","password":"admin-password"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	s.login(res, req)
	if res.Code != http.StatusTooManyRequests {
		t.Fatalf("locked correct-password status = %d", res.Code)
	}
}

func TestCommentLengthAndEvidenceURLValidation(t *testing.T) {
	s := testServer(t)
	admin := testUser(t, s, "admin@example.com")
	projectID := createTestProject(t, s, admin, "输入校验项目")
	token := s.token(admin.ID, admin.Role)
	post := func(path, body string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		return res.Code
	}
	longBody, _ := json.Marshal(map[string]any{"body": strings.Repeat("字", 20001)})
	if code := post("/api/projects/"+projectID+"/comments", string(longBody)); code != http.StatusBadRequest {
		t.Fatalf("oversize comment status = %d", code)
	}
	if code := post("/api/projects/"+projectID+"/delivery/test-cases", `{"title":"用例"}`); code != http.StatusCreated {
		t.Fatalf("test case status = %d", code)
	}
	var cases []TestCase
	_ = json.Unmarshal(func() []byte {
		req := httptest.NewRequest(http.MethodGet, "/api/projects/"+projectID+"/delivery/test-cases", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		s.withAuth(s.projectRoute)(res, req)
		return res.Body.Bytes()
	}(), &cases)
	badURL, _ := json.Marshal(map[string]any{"outcome": "pass", "screenshotUrl": "javascript:alert(1)"})
	if code := post("/api/projects/"+projectID+"/delivery/test-cases/"+cases[0].ID+"/results", string(badURL)); code != http.StatusBadRequest {
		t.Fatalf("javascript screenshot url status = %d", code)
	}
	goodURL, _ := json.Marshal(map[string]any{"outcome": "pass", "screenshotUrl": "/uploads/evidence.png"})
	if code := post("/api/projects/"+projectID+"/delivery/test-cases/"+cases[0].ID+"/results", string(goodURL)); code != http.StatusCreated {
		t.Fatalf("uploads screenshot url status = %d", code)
	}
}

func TestCaptchaRequiredAfterFirstFailure(t *testing.T) {
	s := testServer(t)
	login := func(body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.login(res, req)
		var payload map[string]any
		_ = json.Unmarshal(res.Body.Bytes(), &payload)
		return res.Code, payload
	}
	// 首次失败：401 且提示下次需要验证码
	code, payload := login(`{"email":"admin@example.com","password":"bad"}`)
	if code != http.StatusUnauthorized || payload["captchaRequired"] != true {
		t.Fatalf("first failure: code=%d payload=%v", code, payload)
	}
	// 第二次不带验证码：401 且要求验证码（前端据此展示验证码输入）
	code, payload = login(`{"email":"admin@example.com","password":"bad"}`)
	if code != http.StatusUnauthorized || payload["captchaRequired"] != true {
		t.Fatalf("missing captcha: code=%d payload=%v", code, payload)
	}
	// 错误验证码：同样 401 + captchaRequired
	code, payload = login(`{"email":"admin@example.com","password":"bad","captchaId":"x","captchaValue":"zzzz"}`)
	if code != http.StatusUnauthorized || payload["captchaRequired"] != true {
		t.Fatalf("wrong captcha: code=%d payload=%v", code, payload)
	}
	// 正确验证码 + 错误密码：401 且一次性销毁
	if err := captchaStore.Set("fixed-id", "abcd"); err != nil {
		t.Fatal(err)
	}
	code, payload = login(`{"email":"admin@example.com","password":"bad","captchaId":"fixed-id","captchaValue":"abcd"}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong password with captcha status = %d", code)
	}
	code, payload = login(`{"email":"admin@example.com","password":"admin-password","captchaId":"fixed-id","captchaValue":"abcd"}`)
	if code != http.StatusUnauthorized || payload["captchaRequired"] != true {
		t.Fatalf("reused captcha: code=%d payload=%v", code, payload)
	}
	// 正确验证码 + 正确密码：登录成功并清空失败记录
	if err := captchaStore.Set("fixed-id-2", "wxyz"); err != nil {
		t.Fatal(err)
	}
	code, _ = login(`{"email":"admin@example.com","password":"admin-password","captchaId":"fixed-id-2","captchaValue":"wxyz"}`)
	if code != http.StatusOK {
		t.Fatalf("correct login status = %d", code)
	}
	code, payload = login(`{"email":"admin@example.com","password":"bad"}`)
	if payload["captchaRequired"] != true {
		t.Fatalf("captchaRequired after success+failure = %v", payload)
	}
}

func TestCaptchaCanBeDisabledAndEndpointGeneratesImage(t *testing.T) {
	s := testServer(t)
	// 签发验证码图片
	req := httptest.NewRequest(http.MethodGet, "/api/auth/captcha", nil)
	res := httptest.NewRecorder()
	s.serveCaptcha(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("captcha endpoint status = %d", res.Code)
	}
	var captchaPayload struct {
		CaptchaID string `json:"captchaId"`
		Image     string `json:"image"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &captchaPayload)
	if captchaPayload.CaptchaID == "" || !strings.HasPrefix(captchaPayload.Image, "data:image/png;base64,") {
		t.Fatalf("captcha payload invalid: %+v", captchaPayload)
	}
	// 关闭验证码后失败重试不再要求
	if err := s.putSetting("captcha_enabled", "0"); err != nil {
		t.Fatal(err)
	}
	login := func(body string) (int, map[string]any) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		s.login(res, req)
		var payload map[string]any
		_ = json.Unmarshal(res.Body.Bytes(), &payload)
		return res.Code, payload
	}
	if code, _ := login(`{"email":"admin@example.com","password":"bad"}`); code != http.StatusUnauthorized {
		t.Fatalf("first failure status = %d", code)
	}
	code, payload := login(`{"email":"admin@example.com","password":"bad"}`)
	if code != http.StatusUnauthorized || payload["captchaRequired"] != false {
		t.Fatalf("disabled captcha: code=%d payload=%v", code, payload)
	}
	// 非法干扰线选项被拒绝
	settings := s.workspaceSettings()
	settings.CaptchaLines = 3
	encoded, _ := json.Marshal(settings)
	req = httptest.NewRequest(http.MethodPut, "/api/settings/workspace", bytes.NewReader(encoded))
	req.Header.Set("Authorization", "Bearer "+s.token(testUser(t, s, "admin@example.com").ID, "admin"))
	req.Header.Set("Content-Type", "application/json")
	res = httptest.NewRecorder()
	s.withAdmin(s.updateWorkspace)(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("invalid lines option status = %d", res.Code)
	}
}
