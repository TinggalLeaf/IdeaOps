package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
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

func (s *Server) aiConfig() AIConfig {
	temperature, err := strconv.ParseFloat(s.setting("ai_temperature"), 64)
	if err != nil {
		temperature = 0.3
	}
	maxTokens, _ := strconv.Atoi(s.setting("ai_max_tokens"))
	timeoutSeconds, _ := strconv.Atoi(s.setting("ai_timeout_seconds"))
	return AIConfig{
		Enabled:        s.setting("ai_enabled") == "1",
		BaseURL:        strings.TrimSpace(s.setting("ai_base_url")),
		APIKey:         s.setting("ai_api_key"),
		Model:          strings.TrimSpace(s.setting("ai_model")),
		Temperature:    temperature,
		MaxTokens:      max(128, min(32768, maxTokens)),
		TimeoutSeconds: max(5, min(180, timeoutSeconds)),
		SystemPrompt:   s.setting("ai_system_prompt"),
		AnalysisPrompt: s.setting("ai_analysis_prompt"),
		DocumentPrompt: s.setting("ai_document_prompt"),
		AutoAnalyze:    s.setting("ai_auto_analyze") == "1",
		AutoDocument:   s.setting("ai_auto_document") == "1",
		CommentReply:   s.setting("ai_comment_reply") == "1",
	}
}

func publicAISettings(config AIConfig) AISettings {
	return AISettings{
		Enabled: config.Enabled, BaseURL: config.BaseURL, APIKeyConfigured: config.APIKey != "",
		Model: config.Model, Temperature: config.Temperature, MaxTokens: config.MaxTokens,
		TimeoutSeconds: config.TimeoutSeconds, SystemPrompt: config.SystemPrompt,
		AnalysisPrompt: config.AnalysisPrompt, DocumentPrompt: config.DocumentPrompt,
		AutoAnalyze: config.AutoAnalyze, AutoDocument: config.AutoDocument, CommentReply: config.CommentReply,
	}
}

func validateAIEndpoint(config AIConfig) error {
	if config.BaseURL == "" || config.APIKey == "" {
		return fmt.Errorf("请填写 API 地址和 API Key")
	}
	parsed, err := url.Parse(config.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("API 地址必须是有效的 HTTP 或 HTTPS 地址")
	}
	if parsed.User != nil {
		return fmt.Errorf("API 地址不能包含用户名或密码")
	}
	return nil
}

func validateAIConnection(config AIConfig) error {
	if err := validateAIEndpoint(config); err != nil {
		return err
	}
	if strings.TrimSpace(config.Model) == "" {
		return fmt.Errorf("请填写模型名称")
	}
	return nil
}

func (s *Server) aiReady() bool {
	config := s.aiConfig()
	return config.Enabled && validateAIConnection(config) == nil
}

func (s *Server) queueAIJob(projectID, kind string) (string, error) {
	var existing string
	err := s.db.QueryRow("SELECT id FROM ai_jobs WHERE project_id=? AND kind=? AND status IN ('queued','running') LIMIT 1", projectID, kind).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	jobID := fmt.Sprintf("job-%d", time.Now().UnixNano())
	if _, err := s.db.Exec("INSERT INTO ai_jobs(id,project_id,kind,status,created_at) VALUES(?,?,?,'queued',?)", jobID, projectID, kind, time.Now().Format("2006-01-02 15:04:05")); err != nil {
		return "", err
	}
	if kind == "analysis" {
		_, _ = s.db.Exec("UPDATE projects SET ai_label='AI 分析排队中' WHERE id=?", projectID)
	}
	return jobID, nil
}

func (s *Server) finishAIJob(jobID string, err error) {
	status := "succeeded"
	message := ""
	if err != nil {
		status = "failed"
		message = err.Error()
	}
	_, _ = s.db.Exec("UPDATE ai_jobs SET status=?,error=?,completed_at=? WHERE id=?", status, message, time.Now().Format("2006-01-02 15:04:05"), jobID)
}

func (s *Server) analyzeProjectAsync(projectID, eventType string) {
	jobID, err := s.queueAIJob(projectID, "analysis")
	if err != nil {
		return
	}
	s.runAnalysisJob(jobID, projectID, eventType)
}

func (s *Server) runAnalysisJob(jobID, projectID, eventType string) {
	_, _ = s.db.Exec("UPDATE ai_jobs SET status='running' WHERE id=?", jobID)
	_, _ = s.db.Exec("UPDATE projects SET ai_label='AI 分析中' WHERE id=?", projectID)
	project, err := s.projectByID(projectID)
	if err == nil {
		var analysis aiAnalysis
		analysis, err = s.requestAnalysis(project)
		if err == nil {
			var tx *sql.Tx
			tx, err = s.db.Begin()
			if err == nil {
				commentID := fmt.Sprintf("c-%d", time.Now().UnixNano())
				var inserted sql.Result
				inserted, err = tx.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) SELECT ?,?,?,?,?,?,1 WHERE EXISTS(SELECT 1 FROM projects WHERE id=?)", commentID, projectID, "AI 助手", "AI", analysis.Comment, "刚刚", projectID)
				if err == nil {
					if count, countErr := inserted.RowsAffected(); countErr != nil || count == 0 {
						err = fmt.Errorf("项目已删除")
					}
				}
				if err == nil {
					nextStatus := project.Status
					if nextStatus == "idea" {
						nextStatus = "analysis"
					}
					_, err = tx.Exec("UPDATE projects SET status=?,ai_score=?,ai_label=?,updated_at=? WHERE id=?", nextStatus, analysis.Score, analysis.Label, "刚刚", projectID)
				}
				if err == nil {
					err = tx.Commit()
				} else {
					_ = tx.Rollback()
				}
			}
			if err == nil {
				s.addNotification("AI 分析已完成", fmt.Sprintf("%s · 评分 %d", project.Title, analysis.Score), "comment", false, projectID)
				s.audit("AI 助手", "project.analyze", projectID, analysis.Label)
				if eventType == "new_idea" {
					_ = s.sendWebhook("new_idea", "新想法已完成 AI 分析", fmt.Sprintf("**%s**\n\n摘要：%s\n\n评分：**%d/100**\n\n%s", project.Title, project.Summary, analysis.Score, analysis.Comment))
				}
			}
		}
	}
	if err != nil {
		_, _ = s.db.Exec("UPDATE projects SET ai_label='分析失败',updated_at='刚刚' WHERE id=?", projectID)
		s.addNotification("AI 分析失败", project.Title+" · "+err.Error(), "comment", false, projectID)
		s.audit("AI 助手", "project.analyze.failed", projectID, err.Error())
	}
	s.finishAIJob(jobID, err)
}

func (s *Server) requestAnalysis(project Project) (aiAnalysis, error) {
	config := s.aiConfig()
	if !config.Enabled {
		return aiAnalysis{}, fmt.Errorf("AI 服务未启用，请由管理员在设置中配置")
	}
	if err := validateAIConnection(config); err != nil {
		return aiAnalysis{}, err
	}
	prompt := renderPrompt(config.AnalysisPrompt, map[string]string{
		"title": project.Title, "description": project.Description, "tags": strings.Join(project.Tags, ","),
	}) + "\n只返回符合上述结构的 JSON。"
	content, err := s.chatCompletion(config, prompt)
	if err != nil {
		return aiAnalysis{}, err
	}
	var result aiAnalysis
	if err := json.Unmarshal([]byte(extractJSON(content)), &result); err != nil || strings.TrimSpace(result.Comment) == "" {
		return aiAnalysis{}, fmt.Errorf("模型未返回有效的分析 JSON，请检查分析 Prompt")
	}
	result.Score = max(0, min(100, result.Score))
	result.Label = coalesce(strings.TrimSpace(result.Label), "分析完成")
	return result, nil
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
	document, err := s.requestDocument(project, oldContent, newComments)
	if err != nil {
		return DocumentVersion{}, false, err
	}
	count := len(project.DocumentVersions)
	version := DocumentVersion{
		ID: fmt.Sprintf("v-%d", time.Now().UnixNano()), Label: fmt.Sprintf("v0.%d", count+1),
		CreatedAt: "刚刚", Author: "AI 助手", Content: document.Content, ChangeSummary: document.Summary,
	}
	if _, err := s.db.Exec("INSERT INTO document_versions(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,?)", version.ID, projectID, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary, len(project.Comments)); err != nil {
		return DocumentVersion{}, false, err
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", projectID)
	s.addNotification("项目文档已更新", fmt.Sprintf("%s · %s", project.Title, version.Label), "document", false, projectID)
	s.audit("AI 助手", "document.generate", projectID, version.Label+" · "+version.ChangeSummary)
	_ = s.sendWebhook("document_update", "项目文档已更新", fmt.Sprintf("**%s**\n\n新版本：%s\n\n%s", project.Title, version.Label, version.ChangeSummary))
	return version, true, nil
}

func (s *Server) generateDocumentAsync(projectID string) {
	jobID, err := s.queueAIJob(projectID, "document")
	if err != nil {
		return
	}
	_, _ = s.db.Exec("UPDATE ai_jobs SET status='running' WHERE id=?", jobID)
	_, _, err = s.generateDocumentForProject(projectID, true)
	if err != nil {
		if project, projectErr := s.projectByID(projectID); projectErr == nil {
			s.addNotification("AI 文档生成失败", project.Title+" · "+err.Error(), "document", false, projectID)
		}
	}
	s.finishAIJob(jobID, err)
}

func (s *Server) requestDocument(project Project, oldContent string, comments []Comment) (aiDocument, error) {
	config := s.aiConfig()
	if !config.Enabled {
		return aiDocument{}, fmt.Errorf("AI 服务未启用，请由管理员在设置中配置")
	}
	if err := validateAIConnection(config); err != nil {
		return aiDocument{}, err
	}
	var discussion strings.Builder
	for _, comment := range comments {
		fmt.Fprintf(&discussion, "%s：%s\n", comment.Author, comment.Body)
	}
	prompt := renderPrompt(config.DocumentPrompt, map[string]string{
		"title": project.Title, "description": project.Description,
		"oldDocument": oldContent, "discussion": discussion.String(),
	}) + "\n只返回符合上述结构的 JSON。"
	content, err := s.chatCompletion(config, prompt)
	if err != nil {
		return aiDocument{}, err
	}
	var result aiDocument
	if err := json.Unmarshal([]byte(extractJSON(content)), &result); err != nil || strings.TrimSpace(result.Content) == "" {
		return aiDocument{}, fmt.Errorf("模型未返回有效的文档 JSON，请检查文档 Prompt")
	}
	result.Summary = coalesce(strings.TrimSpace(result.Summary), "根据最新讨论增量更新")
	return result, nil
}

func (s *Server) chatCompletion(config AIConfig, prompt string) (string, error) {
	if err := validateAIConnection(config); err != nil {
		return "", err
	}
	payload := map[string]any{
		"model": config.Model,
		"messages": []map[string]string{
			{"role": "system", "content": coalesce(config.SystemPrompt, defaultSystemPrompt)},
			{"role": "user", "content": prompt},
		},
		"temperature": config.Temperature,
		"max_tokens":  config.MaxTokens,
	}
	body, _ := json.Marshal(payload)
	endpoint := strings.TrimRight(config.BaseURL, "/")
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	timeout := config.TimeoutSeconds
	if timeout < 5 || timeout > 180 {
		timeout = 60
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("无法连接 AI 服务：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiError struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &apiError)
		message := strings.TrimSpace(apiError.Error.Message)
		if message == "" {
			message = strings.TrimSpace(string(raw))
		}
		if len(message) > 500 {
			message = message[:500]
		}
		return "", fmt.Errorf("AI API 返回 HTTP %d：%s", resp.StatusCode, message)
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Choices) == 0 {
		return "", fmt.Errorf("AI 服务返回了无法识别的响应")
	}
	var content string
	if err := json.Unmarshal(result.Choices[0].Message.Content, &content); err != nil {
		var parts []struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(result.Choices[0].Message.Content, &parts) == nil {
			for _, part := range parts {
				content += part.Text
			}
		}
	}
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("AI 服务返回了空内容")
	}
	return content, nil
}

func (s *Server) listAIModels(config AIConfig) ([]string, error) {
	if err := validateAIEndpoint(config); err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(config.BaseURL, "/")
	endpoint = strings.TrimSuffix(endpoint, "/chat/completions")
	if !strings.HasSuffix(endpoint, "/models") {
		endpoint += "/models"
	}
	timeout := config.TimeoutSeconds
	if timeout < 5 || timeout > 180 {
		timeout = 30
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+config.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 AI 服务：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("模型列表接口返回 HTTP %d", resp.StatusCode)
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("模型列表响应格式无效")
	}
	seen := map[string]bool{}
	models := []string{}
	for _, item := range result.Data {
		id := strings.TrimSpace(item.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("服务未返回可用模型，可继续手动填写模型名称")
	}
	sort.Strings(models)
	if len(models) > 200 {
		models = models[:200]
	}
	return models, nil
}

func (s *Server) testAIConnection(config AIConfig) (int64, error) {
	if config.MaxTokens <= 0 {
		config.MaxTokens = 128
	}
	if config.TimeoutSeconds <= 0 {
		config.TimeoutSeconds = 30
	}
	started := time.Now()
	if _, err := s.chatCompletion(config, "连接测试。只回复 OK。"); err != nil {
		return 0, err
	}
	return time.Since(started).Milliseconds(), nil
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
