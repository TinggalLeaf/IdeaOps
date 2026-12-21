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
	"net/mail"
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
		Email        string `json:"email"`
		Password     string `json:"password"`
		CaptchaID    string `json:"captchaId"`
		CaptchaValue string `json:"captchaValue"`
	}
	if !decodeJSON(w, r, &input) || input.Email == "" || input.Password == "" {
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if s.loginGuard.locked(email) {
		writeError(w, http.StatusTooManyRequests, "尝试次数过多，账号已临时锁定，请 10 分钟后再试")
		return
	}
	if s.captchaRequiredFor(email) && !s.verifyCaptcha(input.CaptchaID, input.CaptchaValue) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":           "请输入图形验证码",
			"captchaRequired": true,
		})
		return
	}
	user, err := s.userByEmail(email)
	if errors.Is(err, sql.ErrNoRows) || err != nil || !user.Active || !checkPassword(user.PasswordHash, input.Password) {
		s.loginGuard.failure(email)
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":           "邮箱或密码错误",
			"captchaRequired": s.captchaRequiredFor(email),
		})
		return
	}
	s.loginGuard.success(email)
	user.LastSeen = time.Now().Format("2006-01-02 15:04")
	_, _ = s.db.Exec("UPDATE users SET last_seen=? WHERE id=?", user.LastSeen, user.ID)
	s.audit(user.Name, "auth.login", user.ID, "登录工作区")
	writeJSON(w, http.StatusOK, map[string]any{"token": s.token(user.ID, user.Role), "user": user})
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request) {
	current, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	projects, err := s.projectsForUser(current)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	users, err := s.usersVisibleTo(current)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	teams, err := s.teamsForUser(current)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	notifications, err := s.notifications(current.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	config := s.aiConfig()
	response := Bootstrap{
		CurrentUser: current, Users: users, Projects: projects, Teams: teams, Notifications: notifications,
		Workspace: s.workspaceSettings(), AIEnabled: config.Enabled && validateAIConnection(config) == nil,
		WebhookURL: s.setting("webhook_url"), WebhookAppURL: s.setting("webhook_app_url"), WebhookEnabled: s.setting("webhook_enabled") == "1",
		WebhookEvents: splitCSV(s.setting("webhook_events")),
	}
	response.AIJobs, _ = s.aiJobsForUser(current, 30)
	if current.Role == "admin" {
		response.AI = publicAISettings(config)
	}
	writeJSON(w, http.StatusOK, response)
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
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	current, err := s.currentUser(r)
	if err != nil || (!s.canAccessProject(current, project) && !s.isProjectClient(current.ID, project.ID)) {
		writeError(w, http.StatusNotFound, "项目不存在或你无权访问")
		return
	}
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			project, err := s.projectByID(id)
			if err != nil {
				writeError(w, http.StatusNotFound, "项目不存在")
				return
			}
			if current.Role == "admin" {
				project.Comments, _ = s.projectCommentsIncludingDeleted(id)
			}
			writeJSON(w, http.StatusOK, project)
		case http.MethodPatch:
			s.updateProject(w, r, id)
		case http.MethodDelete:
			s.deleteProject(w, r, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) == 4 && parts[3] == "files" {
		s.repositoryRoute(w, r, project, false)
		return
	}
	if len(parts) == 5 && parts[3] == "files" && parts[4] == "content" {
		s.repositoryRoute(w, r, project, true)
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
		case "design":
			s.createDesignDocument(w, r, id)
		case "graduate":
			s.graduateProject(w, r, id)
		default:
			writeError(w, http.StatusNotFound, "接口不存在")
		}
		return
	}
	if len(parts) == 5 && parts[3] == "comments" {
		switch r.Method {
		case http.MethodPatch:
			s.updateComment(w, r, project, parts[4])
		case http.MethodDelete:
			s.deleteComment(w, r, project, parts[4])
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) == 6 && parts[3] == "comments" && parts[5] == "history" && r.Method == http.MethodGet {
		s.commentHistoryView(w, r, project, parts[4])
		return
	}
	if len(parts) == 5 && parts[3] == "documents" && parts[4] == "generate" && r.Method == http.MethodPost {
		s.generateDocument(w, r, id)
		return
	}
	if len(parts) == 5 && parts[3] == "design" && parts[4] == "generate" && r.Method == http.MethodPost {
		s.generateDocument(w, r, id)
		return
	}
	if len(parts) >= 4 && parts[3] == "delivery" {
		s.deliverProject(w, r, project, parts)
		return
	}
	writeError(w, http.StatusNotFound, "接口不存在")
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TeamID      string   `json:"teamId"`
		Title       string   `json:"title"`
		Summary     string   `json:"summary"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		Members     []string `json:"members"`
		Phase       string   `json:"phase"`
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
	workspace := s.workspaceSettings()
	if input.TeamID == "" {
		writeError(w, http.StatusBadRequest, "请选择项目所属团队")
		return
	}
	if _, err := s.teamByID(input.TeamID); err != nil || !s.canAccessTeam(current, input.TeamID) {
		writeError(w, http.StatusForbidden, "你不是该团队成员，不能创建项目")
		return
	}
	if current.Role != "admin" && !workspace.AllowMemberProjectCreate && !s.canManageTeam(current, input.TeamID) {
		writeError(w, http.StatusForbidden, "当前仅团队负责人或管理员可以创建项目")
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	input.Summary = strings.TrimSpace(input.Summary)
	input.Description = strings.TrimSpace(input.Description)
	if input.Description == "" {
		input.Description = input.Summary
	}
	if len([]rune(input.Title)) > 100 || len([]rune(input.Summary)) > 500 || len([]rune(input.Description)) > 20000 {
		writeError(w, http.StatusBadRequest, "项目内容超出长度限制")
		return
	}
	members, err := s.activeProjectMembers(input.Members, current.Name, input.TeamID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	config := s.aiConfig()
	aiStatus := "disabled"
	aiLabel := "待分析"
	if config.Enabled && config.AutoAnalyze && validateAIConnection(config) == nil && strings.Contains(strings.ToLower(input.Description), "@ai") {
		aiStatus = "queued"
		aiLabel = "AI 分析排队中"
	}
	id := fmt.Sprintf("p-%d", time.Now().UnixNano())
	phase := strings.TrimSpace(input.Phase)
	if phase != "development" {
		phase = "design"
	}
	_, err = s.db.Exec("INSERT INTO projects(id,team_id,title,summary,description,status,phase,tags,owner,owner_id,owner_initials,updated_at,ai_score,ai_label) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)", id, input.TeamID, input.Title, input.Summary, input.Description, "idea", phase, strings.Join(input.Tags, ","), current.Name, current.ID, current.Initials, "刚刚", 0, aiLabel)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, member := range members {
		_, _ = s.db.Exec("INSERT OR IGNORE INTO project_members(project_id,user_name) VALUES(?,?)", id, member)
	}
	s.audit(current.Name, "project.create", id, input.Title)
	createdProject, _ := s.projectByID(id)
	_ = s.ensureProjectRepository(createdProject)
	_ = s.sendProjectCreatedWebhook(createdProject)
	jobID := ""
	if aiStatus == "queued" {
		s.addNotification("新想法已创建", input.Title+" · AI 正在分析", "status", true, id)
		jobID, err = s.queueAIJob(id, "analysis")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		go s.runAnalysisJob(jobID, id, "new_idea")
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id, "aiStatus": aiStatus, "jobId": jobID})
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
	previousStatus := project.Status
	var input struct {
		Status                  *string         `json:"status"`
		Title                   *string         `json:"title"`
		Summary                 *string         `json:"summary"`
		Description             *string         `json:"description"`
		Tags                    *[]string       `json:"tags"`
		Members                 *[]string       `json:"members"`
		DocumentIntervalMinutes json.RawMessage `json:"documentIntervalMinutes"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Status != nil {
		valid := map[string]bool{"idea": true, "analysis": true, "doing": true, "done": true, "paused": true}
		if !valid[*input.Status] {
			writeError(w, http.StatusBadRequest, "无效的项目状态")
			return
		}
		project.Status = *input.Status
	}
	if input.Title != nil {
		project.Title = strings.TrimSpace(*input.Title)
	}
	if input.Summary != nil {
		project.Summary = strings.TrimSpace(*input.Summary)
	}
	if input.Description != nil {
		project.Description = strings.TrimSpace(*input.Description)
	}
	if input.Tags != nil {
		project.Tags = *input.Tags
	}
	if input.Members != nil {
		project.Members, err = s.activeProjectMembers(*input.Members, project.Owner, project.TeamID)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if input.DocumentIntervalMinutes != nil {
		interval, err := parseDocumentIntervalOverride(input.DocumentIntervalMinutes)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		value := ""
		if interval != nil {
			value = strconv.Itoa(*interval)
		}
		if err := s.putSetting("project:"+id+":document_interval_minutes", value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		project.DocumentIntervalMinutes = interval
	}
	if project.Title == "" || project.Summary == "" || project.Description == "" {
		writeError(w, http.StatusBadRequest, "标题、摘要和详细描述不能为空")
		return
	}
	_, err = s.db.Exec("UPDATE projects SET title=?,summary=?,description=?,status=?,tags=?,updated_at=? WHERE id=?", project.Title, project.Summary, project.Description, project.Status, strings.Join(project.Tags, ","), "刚刚", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if input.Members != nil {
		if _, err := s.db.Exec("DELETE FROM project_members WHERE project_id=?", id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		for _, member := range project.Members {
			if _, err := s.db.Exec("INSERT INTO project_members(project_id,user_name) VALUES(?,?)", id, member); err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
		}
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "project.update", id, project.Title)
	if input.Status != nil && previousStatus != project.Status {
		label := projectStatusLabel(project.Status)
		s.addNotification("项目状态已更新", project.Title+" · "+label, "status", false, id)
		_ = s.sendProjectStatusWebhook(project, label)
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	current, err := s.currentUser(r)
	if err != nil || !s.canManageProject(current, project) {
		writeError(w, http.StatusForbidden, "仅管理员、项目创建者或团队负责人可以删除项目")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	for _, query := range []string{
		"DELETE FROM comment_history WHERE project_id=?", "DELETE FROM comments WHERE project_id=?", "DELETE FROM document_versions WHERE project_id=?", "DELETE FROM design_versions WHERE project_id=?", "DELETE FROM project_files WHERE project_id=?",
		"DELETE FROM requirement_versions WHERE project_id=?", "DELETE FROM requirements WHERE project_id=?", "DELETE FROM tasks WHERE project_id=?",
		"DELETE FROM milestones WHERE project_id=?", "DELETE FROM deliveries WHERE project_id=?", "DELETE FROM acceptance_logs WHERE project_id=?",
		"DELETE FROM change_orders WHERE project_id=?", "DELETE FROM test_results WHERE project_id=?", "DELETE FROM test_cases WHERE project_id=?",
		"DELETE FROM approvals WHERE project_id=?", "DELETE FROM project_clients WHERE project_id=?",
		"DELETE FROM project_members WHERE project_id=?", "DELETE FROM ai_jobs WHERE project_id=?",
		"DELETE FROM projects WHERE id=?",
	} {
		if _, err := tx.Exec(query, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "project.delete", id, project.Title)
	s.addNotification("项目已删除", project.Title+" · 由 "+current.Name+" 删除", "status", false)
	_ = s.sendProjectDeletedWebhook(project, current.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createComment(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	current, err := s.currentUser(r)
	if err != nil || !s.canAccessTeam(current, project.TeamID) {
		writeError(w, http.StatusForbidden, "只有团队成员可以参与讨论")
		return
	}
	var input struct {
		Body    string `json:"body"`
		ReplyTo string `json:"replyTo"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Body) == "" {
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	if len([]rune(input.Body)) > 20000 {
		writeError(w, http.StatusBadRequest, "评论内容不能超过 20000 字")
		return
	}
	commentID := fmt.Sprintf("c-%d", time.Now().UnixNano())
	_, err = s.db.Exec("INSERT INTO comments(id,project_id,author,author_id,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,?,0)", commentID, id, current.Name, current.ID, current.Initials, input.Body, "刚刚")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", id)
	s.audit(current.Name, "comment.create", id, project.Title)
	_ = s.sendProjectCommentWebhook(project, Comment{ID: commentID, Author: current.Name, Body: strings.TrimSpace(input.Body)})
	if strings.Contains(input.Body, "@") {
		s.addNotification("有人在项目里提到了你", project.Title+" · "+current.Name, "mention", false, id)
	}
	if input.ReplyTo != "" {
		s.addNotification("收到评论回复", project.Title+" · "+input.ReplyTo, "comment", false, id)
	}
	aiStatus := "disabled"
	jobID := ""
	if s.aiReady() && s.aiConfig().CommentReply && strings.Contains(strings.ToLower(input.Body), "@ai") {
		var pending int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM ai_jobs WHERE project_id=? AND kind='comment' AND status IN ('queued','running')", id).Scan(&pending)
		if pending >= 5 {
			s.addNotification("AI 回复暂不可用", project.Title+" · 项目内排队中的 AI 任务过多，请稍后再试", "comment", false, id)
		} else {
			aiStatus = "queued"
			jobID, err = s.queueAIJob(id, "comment")
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			go s.runCommentReplyJob(jobID, id, commentID, current)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": commentID, "aiStatus": aiStatus, "jobId": jobID})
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
	if !s.aiReady() {
		writeError(w, http.StatusBadRequest, "AI 尚未启用或配置不完整，请联系管理员")
		return
	}
	jobID, err := s.queueAIJob(id, "analysis")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.runAnalysisJob(jobID, id, "manual")
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued", "jobId": jobID})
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
	if len([]rune(input.Content)) > 100000 {
		writeError(w, http.StatusBadRequest, "文档内容不能超过 100000 字")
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

func (s *Server) createDesignDocument(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	if project.Phase != "design" {
		writeError(w, http.StatusBadRequest, "项目已转入正式开发，设计文档已锁定")
		return
	}
	if !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "只能编辑自己参与的项目设计文档")
		return
	}
	var input struct {
		Content       string `json:"content"`
		ChangeSummary string `json:"changeSummary"`
	}
	if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Content) == "" {
		return
	}
	if len([]rune(input.Content)) > 100000 {
		writeError(w, http.StatusBadRequest, "设计文档内容不能超过 100000 字")
		return
	}
	current, _ := s.currentUser(r)
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM design_versions WHERE project_id=?", id).Scan(&count)
	version := DocumentVersion{ID: fmt.Sprintf("v-%d", time.Now().UnixNano()), Label: fmt.Sprintf("d0.%d", count+1), CreatedAt: "刚刚", Author: current.Name, Content: input.Content, ChangeSummary: coalesce(input.ChangeSummary, "手动编辑设计文档")}
	_, err = s.db.Exec("INSERT INTO design_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,0)", version.ID, id, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", id)
	s.audit(current.Name, "design.save", id, version.Label)
	_ = s.sendProjectDesignDocumentWebhook(project, version)
	writeJSON(w, http.StatusCreated, version)
}

func (s *Server) graduateProject(w http.ResponseWriter, r *http.Request, id string) {
	project, err := s.projectByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "项目不存在")
		return
	}
	current, err := s.currentUser(r)
	if err != nil || !s.canManageProject(current, project) {
		writeError(w, http.StatusForbidden, "仅管理员、项目创建者或团队负责人可以转入正式开发")
		return
	}
	if project.Phase != "design" {
		writeError(w, http.StatusBadRequest, "项目已处于正式开发阶段")
		return
	}
	nextStatus := project.Status
	if nextStatus == "idea" || nextStatus == "analysis" {
		nextStatus = "doing"
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE projects SET phase='development',status=?,updated_at=? WHERE id=?", nextStatus, "刚刚", id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 将定稿设计文档迁移为首个正式项目文档，保留完整设计演进历史。
	if len(project.DocumentVersions) == 0 && len(project.DesignVersions) > 0 {
		design := project.DesignVersions[0]
		version := DocumentVersion{ID: fmt.Sprintf("v-%d", time.Now().UnixNano()), Label: "v0.1", CreatedAt: "刚刚", Author: current.Name, Content: design.Content, ChangeSummary: "由设计文档转入正式开发"}
		if _, err := tx.Exec("INSERT INTO document_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,0)", version.ID, id, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "project.graduate", id, project.Title)
	s.addNotification("项目转入正式开发", project.Title+" · "+current.Name+" 确认了设计定稿", "status", false, id)
	_ = s.sendProjectGraduatedWebhook(project, current.Name)
	updated, _ := s.projectByID(id)
	writeJSON(w, http.StatusOK, updated)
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
	if !s.aiReady() {
		writeError(w, http.StatusBadRequest, "AI 尚未启用或配置不完整，请联系管理员")
		return
	}
	jobID, err := s.queueAIJob(id, "document")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "document.generate.queued", id, "手动触发生成")
	go s.generateDocumentAsync(id)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued", "jobId": jobID})
}

func (s *Server) activeProjectMembers(requested []string, owner, teamID string) ([]string, error) {
	rows, err := s.db.Query("SELECT DISTINCT u.name FROM users u LEFT JOIN team_members tm ON tm.user_id=u.id AND tm.team_id=? WHERE u.active=1 AND (tm.user_id IS NOT NULL OR u.role='admin')", teamID)
	if err != nil {
		return nil, err
	}
	active := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		active[name] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !active[owner] {
		return nil, fmt.Errorf("项目负责人账号不可用")
	}
	members := []string{owner}
	seen := map[string]bool{owner: true}
	for _, name := range requested {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		if !active[name] {
			return nil, fmt.Errorf("成员 %s 不存在或已被禁用", name)
		}
		seen[name] = true
		members = append(members, name)
	}
	return members, nil
}

func (s *Server) canEditProject(r *http.Request, project Project) bool {
	current, err := s.currentUser(r)
	return err == nil && s.canAccessProject(current, project)
}

// acceptanceWorkbench 客户验收工作台：客户用户待验收的交付包列表。
func (s *Server) acceptanceWorkbench(w http.ResponseWriter, r *http.Request) {
	current, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	deliveries, err := s.pendingDeliveriesForUser(current.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type acceptanceItem struct {
		Delivery
		ProjectTitle string `json:"projectTitle"`
	}
	items := make([]acceptanceItem, 0, len(deliveries))
	for _, item := range deliveries {
		entry := acceptanceItem{Delivery: item}
		if project, err := s.projectByID(item.ProjectID); err == nil {
			entry.ProjectTitle = project.Title
		}
		items = append(items, entry)
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) listUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := s.users()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) replaceUserTeams(actor User, target User, teamIDs []string, defaultRole string) error {
	if defaultRole != "member" && defaultRole != "owner" {
		return fmt.Errorf("无效的团队角色")
	}
	unique := make([]string, 0, len(teamIDs))
	seen := map[string]bool{}
	for _, teamID := range teamIDs {
		teamID = strings.TrimSpace(teamID)
		if teamID == "" || seen[teamID] {
			continue
		}
		if _, err := s.teamByID(teamID); err != nil {
			return fmt.Errorf("所选团队不存在或已停用")
		}
		seen[teamID] = true
		unique = append(unique, teamID)
	}
	existingRoles := map[string]string{}
	rows, err := s.db.Query("SELECT team_id,role FROM team_members WHERE user_id=?", target.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var teamID, role string
		if err := rows.Scan(&teamID, &role); err != nil {
			rows.Close()
			return err
		}
		existingRoles[teamID] = role
	}
	rows.Close()
	for teamID, role := range existingRoles {
		if seen[teamID] || role != "owner" {
			continue
		}
		var owners int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM team_members WHERE team_id=? AND role='owner'", teamID).Scan(&owners)
		if owners <= 1 {
			return fmt.Errorf("团队必须至少保留一名负责人，不能移除该用户的负责人身份")
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM team_members WHERE user_id=?", target.ID); err != nil {
		return err
	}
	for _, teamID := range unique {
		role := existingRoles[teamID]
		if role == "" {
			role = defaultRole
		}
		if _, err := tx.Exec("INSERT INTO team_members(team_id,user_id,role,joined_at) VALUES(?,?,?,?)", teamID, target.ID, role, time.Now().Format("2006-01-02 15:04:05")); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.audit(actor.Name, "user.teams.update", target.ID, strings.Join(unique, ","))
	return nil
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string   `json:"name"`
		Email    string   `json:"email"`
		Role     string   `json:"role"`
		Password string   `json:"password"`
		TeamIDs  []string `json:"teamIds"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.Role = coalesce(input.Role, "member")
	address, emailErr := mail.ParseAddress(input.Email)
	if input.Name == "" || emailErr != nil || address.Address != input.Email {
		writeError(w, http.StatusBadRequest, "请填写有效姓名和邮箱")
		return
	}
	if len([]byte(input.Password)) < 8 || len([]byte(input.Password)) > 72 {
		writeError(w, http.StatusBadRequest, "初始密码需为 8–72 字节")
		return
	}
	if input.Role != "admin" && input.Role != "member" && input.Role != "guest" {
		writeError(w, http.StatusBadRequest, "无效的成员角色")
		return
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id := fmt.Sprintf("u-%d", time.Now().UnixNano())
	initials := string([]rune(input.Name)[0])
	_, err = s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", id, input.Name, input.Email, input.Role, initials, true, "尚未登录", hash)
	if err != nil {
		writeError(w, http.StatusConflict, "邮箱已存在")
		return
	}
	current, _ := s.currentUser(r)
	if len(input.TeamIDs) > 0 {
		target, _ := s.userByID(id)
		if err := s.replaceUserTeams(current, target, input.TeamIDs, "member"); err != nil {
			_, _ = s.db.Exec("DELETE FROM users WHERE id=?", id)
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.audit(current.Name, "user.create", id, input.Email)
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id := pathID(r.URL.Path, "/api/admin/users/")
	target, err := s.userByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "成员不存在")
		return
	}
	var input struct {
		Active   *bool     `json:"active"`
		Password *string   `json:"password"`
		Role     *string   `json:"role"`
		TeamIDs  *[]string `json:"teamIds"`
		TeamRole string    `json:"teamRole"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	current, _ := s.currentUser(r)
	if current.ID == id && ((input.Active != nil && !*input.Active) || (input.Role != nil && *input.Role != "admin")) {
		writeError(w, http.StatusBadRequest, "不能禁用或降级当前登录的管理员账号")
		return
	}
	if input.Role != nil && *input.Role != "admin" && *input.Role != "member" && *input.Role != "guest" {
		writeError(w, http.StatusBadRequest, "无效的成员角色")
		return
	}
	if input.Password != nil && (len([]byte(*input.Password)) < 8 || len([]byte(*input.Password)) > 72) {
		writeError(w, http.StatusBadRequest, "新密码需为 8–72 字节")
		return
	}
	if target.Role == "admin" && ((input.Active != nil && !*input.Active) || (input.Role != nil && *input.Role != "admin")) {
		var admins int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM users WHERE role='admin' AND active=1").Scan(&admins)
		if admins <= 1 {
			writeError(w, http.StatusBadRequest, "工作区必须保留至少一名可用管理员")
			return
		}
	}
	if input.Active != nil {
		_, _ = s.db.Exec("UPDATE users SET active=? WHERE id=?", *input.Active, id)
	}
	if input.Password != nil {
		hash, err := hashPassword(*input.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		_, _ = s.db.Exec("UPDATE users SET password_hash=? WHERE id=?", hash, id)
	}
	if input.Role != nil {
		_, _ = s.db.Exec("UPDATE users SET role=? WHERE id=?", *input.Role, id)
	}
	if input.TeamIDs != nil {
		if err := s.replaceUserTeams(current, target, *input.TeamIDs, coalesce(input.TeamRole, "member")); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.audit(current.Name, "user.update", id, "更新成员权限")
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := pathID(r.URL.Path, "/api/admin/users/")
	target, err := s.userByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	current, _ := s.currentUser(r)
	if current.ID == id {
		writeError(w, http.StatusBadRequest, "不能删除当前登录账号")
		return
	}
	if target.Role == "admin" {
		var admins int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM users WHERE role='admin' AND active=1").Scan(&admins)
		if admins <= 1 {
			writeError(w, http.StatusBadRequest, "工作区必须保留至少一名管理员")
			return
		}
	}
	var ownedTeams int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM team_members WHERE user_id=? AND role='owner'", id).Scan(&ownedTeams)
	if ownedTeams > 0 {
		writeError(w, http.StatusBadRequest, "该用户仍是团队负责人，请先调整团队负责人")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	for _, query := range []string{"DELETE FROM notifications WHERE user_id=?", "DELETE FROM team_members WHERE user_id=?", "DELETE FROM project_members WHERE user_name=?", "DELETE FROM users WHERE id=?"} {
		var value any = id
		if query == "DELETE FROM project_members WHERE user_name=?" {
			value = target.Name
		}
		if _, err := tx.Exec(query, value); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "user.delete", id, target.Email)
	w.WriteHeader(http.StatusNoContent)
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

func (s *Server) markNotificationsRead(w http.ResponseWriter, r *http.Request) {
	current, err := s.currentUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "用户不存在")
		return
	}
	_, err = s.db.Exec("UPDATE notifications SET read=1 WHERE user_id=?", current.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	var input struct {
		URL     string   `json:"url"`
		AppURL  string   `json:"appUrl"`
		Enabled bool     `json:"enabled"`
		Events  []string `json:"events"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.URL = strings.TrimSpace(input.URL)
	input.AppURL = strings.TrimRight(strings.TrimSpace(input.AppURL), "/")
	if input.Enabled && input.URL == "" {
		writeError(w, http.StatusBadRequest, "启用推送前请填写 Webhook 地址")
		return
	}
	if input.URL != "" && !validAbsoluteHTTPURL(input.URL) {
		writeError(w, http.StatusBadRequest, "Webhook 地址必须是有效的 HTTP 或 HTTPS 地址")
		return
	}
	if input.AppURL != "" && !validAbsoluteHTTPURL(input.AppURL) {
		writeError(w, http.StatusBadRequest, "工作区访问地址必须是有效的 HTTP 或 HTTPS 地址")
		return
	}
	if err := s.putSettings(map[string]string{"webhook_url": input.URL, "webhook_app_url": input.AppURL, "webhook_enabled": boolString(input.Enabled), "webhook_events": strings.Join(input.Events, ",")}); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "webhook.update", "settings", "更新企业微信 Markdown 与项目链接配置")
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

func (s *Server) testWebhook(w http.ResponseWriter, _ *http.Request) {
	if err := s.sendTestWebhook(); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

func (s *Server) runDocumentJobs(w http.ResponseWriter, _ *http.Request) {
	if !s.aiReady() {
		writeError(w, http.StatusBadRequest, "AI 尚未启用或配置不完整")
		return
	}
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
	maxBytes := int64(s.workspaceSettings().UploadMaxMB) << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := r.ParseMultipartForm(maxBytes); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("图片不能超过 %dMB", s.workspaceSettings().UploadMaxMB))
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
