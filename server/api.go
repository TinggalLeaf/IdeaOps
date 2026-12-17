package main

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "ideaops-api"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) || input.Email == "" || input.Password == "" {
		return
	}
	user, err := s.userByEmail(strings.TrimSpace(input.Email))
	if errors.Is(err, sql.ErrNoRows) || err != nil || !user.Active || !checkPassword(user.PasswordHash, input.Password) {
		writeError(w, http.StatusUnauthorized, "邮箱或密码错误")
		return
	}
	s.audit(user.Name, "auth.login", user.ID, "登录工作区")
	writeJSON(w, http.StatusOK, map[string]any{"token": s.token(user.ID, user.Role), "user": user})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	current, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	projects, err := s.projects()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	users, err := s.users()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	notifications, err := s.notifications()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, Bootstrap{
		CurrentUser: current, Users: users, Projects: projects, Notifications: notifications,
		WebhookURL: s.setting("webhook_url"), WebhookEnabled: s.setting("webhook_enabled") == "1",
		WebhookEvents: splitCSV(s.setting("webhook_events")), AIAnalysisPrompt: s.setting("ai_analysis_prompt"),
		AIDocumentPrompt: s.setting("ai_document_prompt"),
	})
}

func (s *Server) projectRoute(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 && parts[1] == "projects" && r.Method == http.MethodPost {
		s.createProject(w, r)
		return
	}
	if len(parts) < 3 || parts[1] != "projects" {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	id := parts[2]
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			project, err := s.projectByID(id)
			if err != nil {
				writeError(w, http.StatusNotFound, "项目不存在")
				return
			}
			writeJSON(w, http.StatusOK, project)
		case http.MethodPatch:
			s.updateProject(w, r, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) == 4 && r.Method == http.MethodPost {
		switch parts[3] {
		case "comments":
			s.createComment(w, r, id)
		case "analyze":
			s.analyzeProject(w, r, id)
		case "documents":
			s.createDocument(w, r, id)
		default:
			writeError(w, http.StatusNotFound, "接口不存在")
		}
		return
	}
	if len(parts) == 5 && parts[3] == "documents" && parts[4] == "generate" && r.Method == http.MethodPost {
		s.generateDocument(w, r, id)
		return
	}
	writeError(w, http.StatusNotFound, "接口不存在")
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Title       string   `json:"title"`
		Summary     string   `json:"summary"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Title) == "" || strings.TrimSpace(input.Summary) == "" {
		writeError(w, http.StatusBadRequest, "标题和描述不能为空")
		return
	}
	current, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	if input.Description == "" {
		input.Description = input.Summary
	}
	id := fmt.Sprintf("p-%d", time.Now().UnixNano())
	_, err = s.db.Exec("INSERT INTO projects(id,title,summary,description,status,tags,owner,owner_initials,updated_at,ai_score,ai_label) VALUES(?,?,?,?,?,?,?,?,?,?,?)", id, input.Title, input.Summary, input.Description, "idea", strings.Join(input.Tags, ","), current.Name, current.Initials, "刚刚", 0, "AI 分析中")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("INSERT OR IGNORE INTO project_members(project_id,user_name) VALUES(?,?)", id, current.Name)
	s.audit(current.Name, "project.create", id, input.Title)
	s.addNotification("新想法已创建", input.Title+" · AI 正在分析", "status", true)
	go s.analyzeProjectAsync(id, "new_idea")
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "aiStatus": "queued"})
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	if !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "只能编辑自己参与的项目")
		return
	}
	var input struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	valid := map[string]bool{"idea": true, "analysis": true, "doing": true, "done": true, "paused": true}
	if !valid[input.Status] {
		writeError(w, http.StatusBadRequest, "无效的项目状态")
		return
	}
	_, err = s.db.Exec("UPDATE projects SET status=?,updated_at=? WHERE id=?", input.Status, "刚刚", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "project.status", id, project.Status+" -> "+input.Status)
	if input.Status == "doing" || input.Status == "done" {
		label := "开发中"
		if input.Status == "done" {
			label = "已完成"
		}
		s.addNotification("项目状态已更新", project.Title+" · "+label, "status", false)
		_ = s.sendWebhook("status_change", "项目状态已更新", fmt.Sprintf("**%s**\n\n状态：%s", project.Title, label))
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	var input struct {
		Body    string `json:"body"`
		ReplyTo string `json:"replyTo"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Body) == "" {
		return
	}
	current, _ := s.currentUser(r)
	commentID := fmt.Sprintf("c-%d", time.Now().UnixNano())
	_, err = s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,0)", commentID, id, current.Name, current.Initials, strings.TrimSpace(input.Body), "刚刚")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", id)
	s.audit(current.Name, "comment.create", id, project.Title)
	if strings.Contains(input.Body, "@") {
		s.addNotification("有人在项目里提到了你", project.Title+" · "+current.Name, "mention", false)
	}
	if input.ReplyTo != "" {
		s.addNotification("收到评论回复", project.Title+" · "+input.ReplyTo, "comment", false)
	}
	go s.analyzeProjectAsync(id, "comment")
	writeJSON(w, http.StatusCreated, map[string]string{"id": commentID, "aiStatus": "queued"})
}

func (s *Server) analyzeProject(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	if !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "只能分析自己参与的项目")
		return
	}
	go s.analyzeProjectAsync(id, "manual")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func (s *Server) createDocument(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	if !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "只能编辑自己参与的项目文档")
		return
	}
	var input struct {
		Content       string `json:"content"`
		ChangeSummary string `json:"changeSummary"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Content) == "" {
		return
	}
	current, _ := s.currentUser(r)
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM document_versions WHERE project_id=?", id).Scan(&count)
	version := DocumentVersion{ID: fmt.Sprintf("v-%d", time.Now().UnixNano()), Label: fmt.Sprintf("v0.%d", count+1), CreatedAt: "刚刚", Author: current.Name, Content: input.Content, ChangeSummary: coalesce(input.ChangeSummary, "手动编辑项目文档")}
	_, err = s.db.Exec("INSERT INTO document_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,0)", version.ID, id, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", id)
	s.audit(current.Name, "document.save", id, version.Label)
	writeJSON(w, http.StatusCreated, version)
}

func (s *Server) generateDocument(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	if !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "只能生成自己参与项目的文档")
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "document.generate.queued", id, "手动触发生成")
	go func() {
		_, _, _ = s.generateDocumentForProject(id, true)
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}

func (s *Server) canEditProject(r *http.Request, project Project) bool {
	claims := currentClaims(r)
	if claims.Role == "admin" {
		return true
	}
	current, err := s.currentUser(r)
	if err != nil {
		return false
	}
	for _, member := range project.Members {
		if member == current.Name {
			return true
		}
	}
	return project.Owner == current.Name
}

func (s *Server) listUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := s.users()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.Email) == "" {
		return
	}
	password := coalesce(input.Password, "demo")
	hash, err := hashPassword(password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := fmt.Sprintf("u-%d", time.Now().UnixNano())
	initials := string([]rune(input.Name)[0])
	_, err = s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", id, input.Name, input.Email, coalesce(input.Role, "member"), initials, true, "刚刚", hash)
	if err != nil {
		writeError(w, http.StatusConflict, "邮箱已存在")
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "user.create", id, input.Email)
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id := pathID(r.URL.Path, "/api/admin/users/")
	var input struct {
		Active   *bool   `json:"active"`
		Password *string `json:"password"`
		Role     *string `json:"role"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Active != nil {
		_, _ = s.db.Exec("UPDATE users SET active=? WHERE id=?", *input.Active, id)
	}
	if input.Password != nil && *input.Password != "" {
		hash, err := hashPassword(*input.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_, _ = s.db.Exec("UPDATE users SET password_hash=? WHERE id=?", hash, id)
	}
	if input.Role != nil && (*input.Role == "admin" || *input.Role == "member") {
		_, _ = s.db.Exec("UPDATE users SET role=? WHERE id=?", *input.Role, id)
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "user.update", id, "更新成员权限")
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) listLogs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	logs, err := s.logs(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

func (s *Server) markNotificationsRead(w http.ResponseWriter, _ *http.Request) {
	_, err := s.db.Exec("UPDATE notifications SET read=1")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	var input struct {
		URL     string   `json:"url"`
		Enabled bool     `json:"enabled"`
		Events  []string `json:"events"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	for key, value := range map[string]string{"webhook_url": input.URL, "webhook_enabled": boolString(input.Enabled), "webhook_events": strings.Join(input.Events, ",")} {
		if err := s.putSetting(key, value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "webhook.update", "settings", "更新企业微信配置")
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) testWebhook(w http.ResponseWriter, _ *http.Request) {
	if err := s.sendTestWebhook(); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

func (s *Server) updateAIPrompts(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AnalysisPrompt string `json:"analysisPrompt"`
		DocumentPrompt string `json:"documentPrompt"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.AnalysisPrompt) == "" || strings.TrimSpace(input.DocumentPrompt) == "" {
		writeError(w, http.StatusBadRequest, "Prompt 不能为空")
		return
	}
	if err := s.putSetting("ai_analysis_prompt", input.AnalysisPrompt); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.putSetting("ai_document_prompt", input.DocumentPrompt); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "prompt.update", "settings", "更新 AI Prompt")
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) runDocumentJobs(w http.ResponseWriter, _ *http.Request) {
	projects, err := s.projects()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	generated := 0
	for _, project := range projects {
		_, created, _ := s.generateDocumentForProject(project.ID, false)
		if created {
			generated++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"generated": generated, "scanned": len(projects)})
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "图片不能超过 10MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "缺少图片文件")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowed := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
	if !allowed[ext] {
		writeError(w, http.StatusBadRequest, "仅支持 JPG、PNG、GIF、WebP 图片")
		return
	}
	headerBytes := make([]byte, 512)
	read, readErr := file.Read(headerBytes)
	if readErr != nil && readErr != io.EOF {
		writeError(w, http.StatusBadRequest, "无法读取图片")
		return
	}
	contentType := http.DetectContentType(headerBytes[:read])
	allowedTypes := map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}
	if !allowedTypes[contentType] {
		writeError(w, http.StatusBadRequest, "文件内容不是有效图片")
		return
	}
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	name := time.Now().Format("20060102") + "-" + hex.EncodeToString(random) + ext
	destination := filepath.Join(s.uploadDir, name)
	out, err := os.Create(destination)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, io.MultiReader(bytes.NewReader(headerBytes[:read]), file)); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "upload.create", name, header.Filename)
	writeJSON(w, http.StatusCreated, map[string]string{"url": "/uploads/" + name, "name": name})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "请求体不是有效 JSON")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func pathID(path, prefix string) string {
	return strings.Trim(strings.TrimPrefix(path, prefix), "/")
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	values := strings.Split(value, ",")
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
	return values
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func coalesce(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
