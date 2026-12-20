package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Server) addNotification(title, detail, kind string, read bool, projectIDs ...string) {
	users, err := s.users()
	if err != nil {
		return
	}
	projectID := ""
	if len(projectIDs) > 0 {
		projectID = projectIDs[0]
	}
	if projectID != "" {
		if project, err := s.projectByID(projectID); err == nil {
			visible := make([]User, 0, len(users))
			for _, user := range users {
				if user.Role == "admin" || s.canAccessTeam(user, project.TeamID) {
					visible = append(visible, user)
				}
			}
			users = visible
		}
	}
	for _, user := range users {
		if !user.Active {
			continue
		}
		_, _ = s.db.Exec("INSERT INTO notifications(id,user_id,project_id,title,detail,time,read,type) VALUES(?,?,?,?,?,?,?,?)", fmt.Sprintf("n-%d-%s", time.Now().UnixNano(), user.ID), user.ID, projectID, title, detail, "刚刚", read, kind)
	}
}

func (s *Server) audit(actor, action, target, detail string) {
	_, _ = s.db.Exec("INSERT INTO audit_logs(id,actor,action,target,detail,created_at) VALUES(?,?,?,?,?,?)", fmt.Sprintf("log-%d", time.Now().UnixNano()), actor, action, target, detail, time.Now().Format("2006-01-02 15:04:05"))
}

func (s *Server) webhookEnabledFor(event string, teamIDs ...string) bool {
	teamID := ""
	if len(teamIDs) > 0 {
		teamID = teamIDs[0]
	}
	if s.teamSetting(teamID, "enabled") != "1" || s.teamSetting(teamID, "url") == "" {
		return false
	}
	for _, enabled := range splitCSV(s.teamSetting(teamID, "events")) {
		if enabled == event {
			return true
		}
	}
	return false
}

func validAbsoluteHTTPURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil
}

func webhookEscape(value string) string {
	escaped := strings.NewReplacer("\\", "\\\\", "*", "\\*", "[", "\\[", "]", "\\]", "`", "\\`").Replace(strings.TrimSpace(value))
	return html.EscapeString(escaped)
}

func limitWebhookContent(value string) string {
	const limit = 3700
	for index := range value {
		if index > limit {
			return strings.TrimSpace(value[:index]) + "\n\n…"
		}
	}
	return value
}

func (s *Server) webhookProjectLink(projectID string, teamIDs ...string) string {
	teamID := ""
	if len(teamIDs) > 0 {
		teamID = teamIDs[0]
	}
	baseURL := strings.TrimRight(strings.TrimSpace(s.teamSetting(teamID, "app_url")), "/")
	if baseURL == "" {
		return ""
	}
	return fmt.Sprintf("%s/project?id=%s", baseURL, url.QueryEscape(projectID))
}

func (s *Server) appendWebhookProjectLink(content, projectID string, teamIDs ...string) string {
	link := s.webhookProjectLink(projectID, teamIDs...)
	if link == "" {
		return content
	}
	return content + fmt.Sprintf("\n\n[查看项目详情 · 打开 IdeaOps](%s)", link)
}

func scoreWebhookColor(score int) string {
	if score >= 85 {
		return "info"
	}
	if score >= 70 {
		return "warning"
	}
	return "comment"
}

func (s *Server) sendProjectAnalysisWebhook(project Project, analysis aiAnalysis) error {
	comment := strings.TrimSpace(analysis.Comment)
	if comment == "" {
		comment = "暂无补充建议"
	}
	content := fmt.Sprintf(`### IdeaOps · AI 智能分析完成
**%s**
> %s

**AI 可行性评分**
<font color="%s">**%d / 100 · %s**</font>

**分析与建议**
%s`, webhookEscape(project.Title), webhookEscape(project.Summary), scoreWebhookColor(analysis.Score), analysis.Score, webhookEscape(analysis.Label), comment)
	return s.sendWebhookMarkdown("ai_analysis", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func (s *Server) sendProjectCreatedWebhook(project Project) error {
	content := fmt.Sprintf(`### IdeaOps · 新项目创建
**%s**
> %s

**负责人**：%s
**所属团队**：%s`, webhookEscape(project.Title), webhookEscape(project.Summary), webhookEscape(project.Owner), webhookEscape(project.TeamName))
	return s.sendWebhookMarkdown("new_idea", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func (s *Server) sendProjectScoreWebhook(project Project, previousScore int, analysis aiAnalysis) error {
	content := fmt.Sprintf(`### IdeaOps · AI 评分变更
**%s**

<font color="%s">**%d → %d / 100**</font>
> %s`, webhookEscape(project.Title), scoreWebhookColor(analysis.Score), previousScore, analysis.Score, webhookEscape(analysis.Label))
	return s.sendWebhookMarkdown("ai_score", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func (s *Server) sendProjectCommentWebhook(project Project, comment Comment) error {
	event := "comment_create"
	title := "新评论"
	if comment.IsAI {
		event = "ai_reply"
		title = "AI 回复"
	}
	content := fmt.Sprintf(`### IdeaOps · %s
**%s**
> %s

%s`, title, webhookEscape(project.Title), webhookEscape(comment.Author), strings.TrimSpace(comment.Body))
	return s.sendWebhookMarkdown(event, s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func (s *Server) sendRepositoryWebhook(project Project, actor, action, path string) error {
	content := fmt.Sprintf(`### IdeaOps · 项目文件变更
**%s**
> %s

**操作者**：%s
`+"`%s`", webhookEscape(project.Title), webhookEscape(action), webhookEscape(actor), path)
	return s.sendWebhookMarkdown("repo_update", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func (s *Server) sendProjectDocumentWebhook(project Project, version DocumentVersion) error {
	content := fmt.Sprintf(`### IdeaOps · 项目文档更新
**%s**
> 新版本：%s

**本次变更**
<font color="info">%s</font>`, webhookEscape(project.Title), webhookEscape(version.Label), strings.TrimSpace(version.ChangeSummary))
	return s.sendWebhookMarkdown("document_update", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func projectStatusLabel(status string) string {
	return map[string]string{
		"idea": "想法", "analysis": "分析中", "doing": "开发中", "done": "已完成", "paused": "已暂停",
	}[status]
}

func (s *Server) sendProjectStatusWebhook(project Project, label string) error {
	color := "comment"
	if project.Status == "done" {
		color = "info"
	} else if project.Status == "doing" || project.Status == "analysis" {
		color = "warning"
	}
	content := fmt.Sprintf(`### IdeaOps · 项目状态更新
**%s**
> 项目阶段已发生变化

**当前阶段**
<font color="%s">**%s**</font>

`+"`%s`", webhookEscape(project.Title), color, webhookEscape(label), projectCodeForWebhook(project.ID))
	return s.sendWebhookMarkdown("status_change", s.appendWebhookProjectLink(content, project.ID, project.TeamID), project.TeamID)
}

func projectCodeForWebhook(projectID string) string {
	parts := strings.Split(projectID, "-")
	if len(parts) < 2 {
		return projectID
	}
	return "IDEA-" + parts[len(parts)-1]
}

func (s *Server) sendWebhook(event, title, detail string) error {
	return s.sendWebhookMarkdown(event, fmt.Sprintf("### %s\n\n%s", webhookEscape(title), detail))
}

func (s *Server) sendWebhookMarkdown(event, content string, teamIDs ...string) error {
	teamID := ""
	if len(teamIDs) > 0 {
		teamID = teamIDs[0]
	}
	if !s.webhookEnabledFor(event, teamID) {
		return nil
	}
	content = limitWebhookContent(content)
	digest := sha256.Sum256([]byte(content))
	key := teamID + "|" + event + "|" + fmt.Sprintf("%x", digest[:8])
	s.webhookMu.Lock()
	now := time.Now()
	for itemKey, seen := range s.webhookSeen {
		if now.Sub(seen) > 5*time.Minute {
			delete(s.webhookSeen, itemKey)
		}
	}
	if seen, ok := s.webhookSeen[key]; ok && now.Sub(seen) < 5*time.Minute {
		s.webhookMu.Unlock()
		return nil
	}
	s.webhookSeen[key] = now
	s.webhookMu.Unlock()
	payload, _ := json.Marshal(map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": content}})
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequest(http.MethodPost, s.teamSetting(teamID, "url"), bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Do(req)
		if err == nil {
			var result struct {
				ErrCode int    `json:"errcode"`
				ErrMsg  string `json:"errmsg"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 && result.ErrCode == 0 {
				return nil
			}
			lastErr = fmt.Errorf("webhook returned %d %s", resp.StatusCode, result.ErrMsg)
		} else {
			lastErr = err
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
		}
	}
	return lastErr
}

func (s *Server) sendTestWebhook(teamIDs ...string) error {
	teamID := ""
	if len(teamIDs) > 0 {
		teamID = teamIDs[0]
	}
	webhookURL := s.teamSetting(teamID, "url")
	if strings.TrimSpace(webhookURL) == "" {
		return fmt.Errorf("请先配置 Webhook 地址")
	}
	content := `### IdeaOps · 企业微信连接测试
<font color="info">**机器人配置成功**</font>
> 工作区现在可以通过 Markdown 卡片接收项目进展。

**卡片能力**
标题、加粗、引用、字体颜色、行内代码与项目链接

` + "`msgtype = markdown`"
	if appURL := strings.TrimRight(strings.TrimSpace(s.teamSetting(teamID, "app_url")), "/"); appURL != "" {
		content += fmt.Sprintf("\n\n[打开 IdeaOps 工作区](%s)", appURL)
	}
	payload, _ := json.Marshal(map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": content}})
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(webhookURL, "application/json", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&result)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.ErrCode != 0 {
		return fmt.Errorf("Webhook 返回 HTTP %d：%s", resp.StatusCode, result.ErrMsg)
	}
	return nil
}
