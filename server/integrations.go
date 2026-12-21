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

func (s *Server) sendProjectAnalysisWebhook(project Project, analysis aiAnalysis) error {
	comment := strings.TrimSpace(analysis.Comment)
	if comment == "" {
		comment = "暂无补充建议"
	}
	return s.sendProjectEvent("ai_analysis", project, wecomCardInput{
		Title: "AI 智能分析完成", Summary: project.Summary,
		Emphasis: &wecomEmphasis{Title: fmt.Sprintf("%d / 100", analysis.Score), Desc: analysis.Label},
		Fields:   []wecomField{{KeyName: "分析结论", Value: analysis.Label}},
	}, comment)
}

func (s *Server) sendProjectCreatedWebhook(project Project) error {
	return s.sendProjectEvent("new_idea", project, wecomCardInput{
		Title: "新项目创建", Summary: project.Summary,
		Emphasis: &wecomEmphasis{Title: "NEW", Desc: "项目已创建"},
		Fields:   []wecomField{{KeyName: "负责人", Value: project.Owner}},
	}, "## 项目说明\n"+project.Description)
}

func (s *Server) sendProjectScoreWebhook(project Project, previousScore int, analysis aiAnalysis) error {
	body := fmt.Sprintf("## 评分变化\n**%d → %d / 100**\n> %s", previousScore, analysis.Score, webhookEscape(analysis.Label))
	return s.sendProjectEvent("ai_score", project, wecomCardInput{
		Title: "AI 评分变更", Summary: analysis.Label,
		Emphasis: &wecomEmphasis{Title: fmt.Sprintf("%d → %d", previousScore, analysis.Score), Desc: "最新可行性评分"},
	}, body)
}

func (s *Server) sendProjectCommentWebhook(project Project, comment Comment) error {
	event := "comment_create"
	title := "新评论"
	if comment.IsAI {
		event = "ai_reply"
		title = "AI 回复"
	}
	return s.sendProjectEvent(event, project, wecomCardInput{
		Title: title, Summary: "来自 " + comment.Author,
		Emphasis: &wecomEmphasis{Title: "讨论", Desc: comment.Author},
	}, strings.TrimSpace(comment.Body))
}

func (s *Server) sendRepositoryWebhook(project Project, actor, action, path string) error {
	body := fmt.Sprintf("## 变更路径\n`%s`\n> 操作者：%s", path, webhookEscape(actor))
	return s.sendProjectEvent("repo_update", project, wecomCardInput{
		Title: "项目文件变更", Summary: action,
		Emphasis: &wecomEmphasis{Title: action, Desc: actor},
		Fields:   []wecomField{{KeyName: "操作者", Value: actor}},
	}, body)
}

func (s *Server) sendProjectDocumentWebhook(project Project, version DocumentVersion) error {
	return s.sendProjectEvent("document_update", project, wecomCardInput{
		Title: "项目文档更新", Summary: version.ChangeSummary,
		Emphasis: &wecomEmphasis{Title: version.Label, Desc: "文档新版本"},
		Fields:   []wecomField{{KeyName: "作者", Value: version.Author}},
	}, strings.TrimSpace(version.ChangeSummary))
}

func (s *Server) sendProjectDesignDocumentWebhook(project Project, version DocumentVersion) error {
	return s.sendProjectEvent("design_update", project, wecomCardInput{
		Title: "设计文档更新", Summary: version.ChangeSummary,
		Emphasis: &wecomEmphasis{Title: version.Label, Desc: "设计文档新版本"},
		Fields:   []wecomField{{KeyName: "作者", Value: version.Author}},
	}, strings.TrimSpace(version.ChangeSummary))
}

func (s *Server) sendProjectGraduatedWebhook(project Project, actor string) error {
	body := fmt.Sprintf("## 操作\n**%s** 确认设计定稿，项目转入正式开发，设计文档已锁定。\n\n`%s`", webhookEscape(actor), projectCodeForWebhook(project.ID))
	return s.sendProjectEvent("project_graduate", project, wecomCardInput{
		Title: "项目转入正式开发", Summary: project.Summary,
		Emphasis: &wecomEmphasis{Title: "正式开发", Desc: "设计阶段已完成"},
		Fields:   []wecomField{{KeyName: "确认人", Value: actor}},
	}, body)
}

func (s *Server) sendProjectDeletedWebhook(project Project, actor string) error {
	body := fmt.Sprintf("## 操作\n**%s** 删除了该项目，讨论、文档与任务记录已一并清除。\n\n`%s`", webhookEscape(actor), projectCodeForWebhook(project.ID))
	return s.sendProjectEvent("project_delete", project, wecomCardInput{
		Title: "项目已删除", Summary: project.Summary,
		Emphasis: &wecomEmphasis{Title: "DELETED", Desc: "项目已删除"},
		Fields:   []wecomField{{KeyName: "操作人", Value: actor}},
	}, body)
}

func projectStatusLabel(status string) string {
	return map[string]string{
		"idea": "想法", "analysis": "分析中", "doing": "开发中", "done": "已完成", "paused": "已暂停",
	}[status]
}

func (s *Server) sendProjectStatusWebhook(project Project, label string) error {
	body := fmt.Sprintf("## 当前阶段\n**%s**\n\n`%s`", webhookEscape(label), projectCodeForWebhook(project.ID))
	return s.sendProjectEvent("status_change", project, wecomCardInput{
		Title: "项目状态更新", Summary: "项目阶段已发生变化",
		Emphasis: &wecomEmphasis{Title: label, Desc: "当前项目阶段"},
	}, body)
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
	content = limitWebhookContentV2(sanitizeWebhookMarkdownV2(content))
	return s.sendWebhookMessages(event, []map[string]any{{"msgtype": "markdown_v2", "markdown_v2": map[string]string{"content": content}}}, teamID)
}

func (s *Server) sendWebhookMessages(event string, messages []map[string]any, teamID string) error {
	if !s.webhookEnabledFor(event, teamID) {
		return nil
	}
	encoded, _ := json.Marshal(messages)
	digest := sha256.Sum256(encoded)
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
	for _, message := range messages {
		if err := s.postWebhookMessage(teamID, message); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) postWebhookMessage(teamID string, message map[string]any) error {
	payload, _ := json.Marshal(message)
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
	appURL := strings.TrimRight(strings.TrimSpace(s.teamSetting(teamID, "app_url")), "/")
	if appURL == "" {
		appURL = "https://work.weixin.qq.com/"
	}
	project := Project{ID: "p-connection-test", Title: "企业微信连接测试", TeamName: "消息集成", Summary: "Template Card 与 Markdown V2 联合验证"}
	card := buildWecomTemplateCard(project, wecomCardInput{
		Title: "IdeaOps 连接成功", Summary: "机器人已可以接收丰富的项目通知",
		Emphasis: &wecomEmphasis{Title: "OK", Desc: "Webhook 连接正常"},
		Fields:   []wecomField{{KeyName: "卡片", Value: "template_card"}, {KeyName: "正文", Value: "markdown_v2"}},
	}, appURL)
	richText := buildWecomMarkdownV2("IdeaOps 格式验证", project.Title, project.Summary, `### 支持的丰富格式
**加粗** · *斜体* · `+"`行内代码`"+`

> 项目摘要、评分与详情入口由模板卡片承载。

- 表格、列表与代码块由 Markdown V2 承载
- AI 长文会按结构安全截断

| 模块 | 状态 | 展示方式 |
| --- | --- | --- |
| 模板卡片 | 正常 | 摘要、评分、属性、按钮 |
| Markdown V2 | 正常 | 表格、列表、代码块 |

`+"```"+`
docs/ARCHITECTURE.md
`+"```"+`
[打开 IdeaOps 工作区](`+appURL+`)`)
	if err := s.postWebhookMessage(teamID, card); err != nil {
		return err
	}
	return s.postWebhookMessage(teamID, richText)
}
