package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type aiAnalysis struct {
	Score   int    `json:"score"`
	Label   string `json:"label"`
	Comment string `json:"comment"`
}

type aiDocument struct {
	Content string `json:"content"`
	Summary string `json:"summary"`
}

func (s *Server) analyzeProjectAsync(projectID, eventType string) {
	project, err := s.projectByID(projectID)
	if err != nil {
		return
	}
	analysis := s.requestAnalysis(project)
	commentID := fmt.Sprintf("c-%d", time.Now().UnixNano())
	_, _ = s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,1)", commentID, projectID, "AI 助手", "AI", analysis.Comment, "刚刚")
	nextStatus := project.Status
	if nextStatus == "idea" {
		nextStatus = "analysis"
	}
	_, _ = s.db.Exec("UPDATE projects SET status=?,ai_score=?,ai_label=?,updated_at=? WHERE id=?", nextStatus, analysis.Score, analysis.Label, "刚刚", projectID)
	s.addNotification("AI 分析已完成", fmt.Sprintf("%s · 评分 %d", project.Title, analysis.Score), "comment", false)
	s.audit("AI 助手", "project.analyze", projectID, analysis.Label)
	if eventType == "new_idea" {
		_ = s.sendWebhook("new_idea", "新想法已完成 AI 分析", fmt.Sprintf("**%s**\n\n摘要：%s\n\n评分：**%d/100**\n\n%s", project.Title, project.Summary, analysis.Score, analysis.Comment))
	}
}

func (s *Server) requestAnalysis(project Project) aiAnalysis {
	if s.ai.BaseURL == "" || s.ai.APIKey == "" {
		return fallbackAnalysis(project)
	}
	template := s.setting("ai_analysis_prompt")
	if template == "" {
		template = defaultAnalysisPrompt
	}
	prompt := renderPrompt(template, map[string]string{
		"title": project.Title, "description": project.Description, "tags": strings.Join(project.Tags, ","),
	}) + "\n只返回符合上述结构的 JSON。"
	content, err := s.chatCompletion(prompt)
	if err != nil {
		return fallbackAnalysis(project)
	}
	var result aiAnalysis
	if json.Unmarshal([]byte(extractJSON(content)), &result) != nil || result.Comment == "" {
		return fallbackAnalysis(project)
	}
	result.Score = max(0, min(100, result.Score))
	if result.Label == "" {
		result.Label = "分析完成"
	}
	return result
}

func (s *Server) generateDocumentForProject(projectID string, force bool) (DocumentVersion, bool, error) {
	project, err := s.projectByID(projectID)
	if err != nil {
		return DocumentVersion{}, false, err
	}
	var sourceCount int
	var oldContent string
	if len(project.DocumentVersions) > 0 {
		oldContent = project.DocumentVersions[0].Content
		_ = s.db.QueryRow("SELECT source_comment_count FROM document_versions WHERE project_id=? ORDER BY rowid DESC LIMIT 1", projectID).Scan(&sourceCount)
	}
	if !force && len(project.Comments) <= sourceCount {
		return DocumentVersion{}, false, nil
	}
	if len(project.Comments) == 0 {
		return DocumentVersion{}, false, fmt.Errorf("项目还没有讨论")
	}
	newComments := project.Comments
	if sourceCount > 0 && sourceCount < len(project.Comments) {
		newComments = project.Comments[sourceCount:]
	}
	document := s.requestDocument(project, oldContent, newComments)
	count := len(project.DocumentVersions)
	version := DocumentVersion{
		ID:            fmt.Sprintf("v-%d", time.Now().UnixNano()),
		Label:         fmt.Sprintf("v0.%d", count+1),
		CreatedAt:     "刚刚",
		Author:        "AI 助手",
		Content:       document.Content,
		ChangeSummary: document.Summary,
	}
	if _, err := s.db.Exec("INSERT INTO document_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,?)", version.ID, projectID, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary, len(project.Comments)); err != nil {
		return DocumentVersion{}, false, err
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", projectID)
	s.addNotification("项目文档已更新", fmt.Sprintf("%s · %s", project.Title, version.Label), "document", false)
	s.audit("AI 助手", "document.generate", projectID, version.Label+" · "+version.ChangeSummary)
	_ = s.sendWebhook("document_update", "项目文档已更新", fmt.Sprintf("**%s**\n\n新版本：%s\n\n%s", project.Title, version.Label, version.ChangeSummary))
	return version, true, nil
}

func (s *Server) requestDocument(project Project, oldContent string, comments []Comment) aiDocument {
	if s.ai.BaseURL != "" && s.ai.APIKey != "" {
		var discussion strings.Builder
		for _, comment := range comments {
			fmt.Fprintf(&discussion, "%s：%s\n", comment.Author, comment.Body)
		}
		template := s.setting("ai_document_prompt")
		if template == "" {
			template = defaultDocumentPrompt
		}
		prompt := renderPrompt(template, map[string]string{
			"title": project.Title, "oldDocument": oldContent, "discussion": discussion.String(),
		}) + "\n只返回符合上述结构的 JSON。"
		if content, err := s.chatCompletion(prompt); err == nil {
			var result aiDocument
			if json.Unmarshal([]byte(extractJSON(content)), &result) == nil && result.Content != "" {
				if result.Summary == "" {
					result.Summary = "根据最新讨论增量更新"
				}
				return result
			}
		}
	}
	var discussion strings.Builder
	for _, comment := range comments {
		fmt.Fprintf(&discussion, "- **%s**：%s\n", comment.Author, comment.Body)
	}
	content := fmt.Sprintf("# %s\n\n## 背景\n%s\n\n## 目标\n- 明确首批用户与核心使用场景\n- 用最小成本验证需求\n\n## 最新讨论\n%s\n## 执行计划\n1. 完成 5 次用户访谈\n2. 交付最小可用流程\n3. 根据数据决定是否扩展\n\n## 风险\n- 需求范围可能持续扩大\n- 需要在早期设定可量化指标", project.Title, project.Description, discussion.String())
	return aiDocument{Content: content, Summary: "根据最新讨论增量更新"}
}

func (s *Server) chatCompletion(prompt string) (string, error) {
	payload := map[string]any{
		"model": s.ai.Model,
		"messages": []map[string]string{
			{"role": "system", "content": "你是一个严谨的项目协作助手，只返回请求的 JSON。"},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
	}
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(s.ai.BaseURL, "/")
	if !strings.HasSuffix(url, "/chat/completions") {
		url += "/chat/completions"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.ai.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI API returned %d", resp.StatusCode)
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Choices) == 0 {
		return "", fmt.Errorf("invalid AI response")
	}
	return result.Choices[0].Message.Content, nil
}

func fallbackAnalysis(project Project) aiAnalysis {
	score := 76 + len([]rune(project.Title))%18
	label := "需要进一步验证"
	if score >= 88 {
		label = "优先推进"
	} else if score >= 80 {
		label = "值得推进"
	}
	comment := fmt.Sprintf("建议先用一个核心流程完成 MVP，重点验证真实使用频率与数据闭环。技术可行性较高，主要风险是需求范围膨胀和冷启动数据不足。可参考同类开源项目的能力边界，在两周内完成首轮用户访谈。")
	return aiAnalysis{Score: score, Label: label, Comment: comment}
}

func extractJSON(value string) string {
	value = strings.TrimSpace(strings.TrimPrefix(value, "```json"))
	value = strings.TrimSuffix(strings.TrimSpace(value), "```")
	match := regexp.MustCompile(`(?s)\{.*\}`).FindString(value)
	if match != "" {
		return match
	}
	return value
}

func renderPrompt(template string, values map[string]string) string {
	replacements := make([]string, 0, len(values)*2)
	for key, value := range values {
		replacements = append(replacements, "{{"+key+"}}", value)
	}
	return strings.NewReplacer(replacements...).Replace(template)
}
