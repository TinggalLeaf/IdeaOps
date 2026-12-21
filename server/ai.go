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

type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type chatCompletionResult struct {
	Content   string
	ToolCalls []chatToolCall
}

func (s *Server) aiConfig() AIConfig {
	temperature, err := strconv.ParseFloat(s.setting("ai_temperature"), 64)
	if err != nil {
		temperature = 0.3
	}
	maxTokens, _ := strconv.Atoi(s.setting("ai_max_tokens"))
	timeoutSeconds, _ := strconv.Atoi(s.setting("ai_timeout_seconds"))
	return AIConfig{
		Enabled:              s.setting("ai_enabled") == "1",
		BaseURL:              strings.TrimSpace(s.setting("ai_base_url")),
		APIKey:               s.setting("ai_api_key"),
		Model:                strings.TrimSpace(s.setting("ai_model")),
		Temperature:          temperature,
		MaxTokens:            max(128, min(32768, maxTokens)),
		TimeoutSeconds:       max(5, min(180, timeoutSeconds)),
		SystemPrompt:         s.setting("ai_system_prompt"),
		AnalysisPrompt:       s.setting("ai_analysis_prompt"),
		DocumentPrompt:       s.setting("ai_document_prompt"),
		DesignDocumentPrompt: s.setting("ai_design_document_prompt"),
		BreakdownPrompt:      s.setting("ai_breakdown_prompt"),
		TestGenPrompt:        s.setting("ai_testgen_prompt"),
		AutoAnalyze:          s.setting("ai_auto_analyze") == "1",
		AutoDocument:         s.setting("ai_auto_document") == "1",
		CommentReply:         s.setting("ai_comment_reply") == "1",
		SearchEnabled:        s.setting("ai_search_enabled") == "1",
		SearchAPIKey:         s.setting("anysearch_api_key"),
		ApprovalRequired:     s.setting("ai_approval_required") == "1",
	}
}

func publicAISettings(config AIConfig) AISettings {
	return AISettings{
		Enabled: config.Enabled, BaseURL: config.BaseURL, APIKeyConfigured: config.APIKey != "",
		Model: config.Model, Temperature: config.Temperature, MaxTokens: config.MaxTokens,
		TimeoutSeconds: config.TimeoutSeconds, SystemPrompt: config.SystemPrompt,
		AnalysisPrompt: config.AnalysisPrompt, DocumentPrompt: config.DocumentPrompt,
		DesignDocumentPrompt: config.DesignDocumentPrompt,
		BreakdownPrompt:      config.BreakdownPrompt,
		TestGenPrompt:        config.TestGenPrompt,
		AutoAnalyze:          config.AutoAnalyze, AutoDocument: config.AutoDocument, CommentReply: config.CommentReply,
		SearchEnabled: config.SearchEnabled, SearchAPIKeyConfigured: config.SearchAPIKey != "",
		ApprovalRequired: config.ApprovalRequired,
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
	if kind != "comment" {
		var existing string
		err := s.db.QueryRow("SELECT id FROM ai_jobs WHERE project_id=? AND kind=? AND status IN ('queued','running') LIMIT 1", projectID, kind).Scan(&existing)
		if err == nil {
			return existing, nil
		}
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
				_ = s.sendProjectAnalysisWebhook(project, analysis)
				if project.AIScore != analysis.Score {
					_ = s.sendProjectScoreWebhook(project, project.AIScore, analysis)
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

func (s *Server) runCommentReplyJob(jobID, projectID, commentID string, actor User) {
	agentActor := "AI 助手（" + actor.Name + " 触发）"
	_, _ = s.db.Exec("UPDATE ai_jobs SET status='running' WHERE id=?", jobID)
	project, err := s.projectByID(projectID)
	var reply string
	if err == nil {
		reply, err = s.requestCommentReply(project, commentID, actor)
	}
	if err == nil {
		var tx *sql.Tx
		tx, err = s.db.Begin()
		if err == nil {
			replyID := fmt.Sprintf("c-%d", time.Now().UnixNano())
			var inserted sql.Result
			inserted, err = tx.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) SELECT ?,?,?,?,?,?,1 WHERE EXISTS(SELECT 1 FROM comments WHERE id=? AND project_id=? AND is_ai=0)", replyID, projectID, "AI 助手", "AI", reply, "刚刚", commentID, projectID)
			if err == nil {
				if count, countErr := inserted.RowsAffected(); countErr != nil || count == 0 {
					err = fmt.Errorf("触发回复的评论已删除")
				}
			}
			if err == nil {
				_, err = tx.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", projectID)
			}
			if err == nil {
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
		}
	}
	if err != nil {
		s.addNotification("AI 回复失败", project.Title+" · "+err.Error(), "comment", false, projectID)
		s.audit(agentActor, "comment.ai.reply.failed", projectID, err.Error())
	} else {
		s.addNotification("AI 回复已完成", project.Title, "comment", false, projectID)
		s.audit(agentActor, "comment.ai.reply", projectID, commentID)
		_ = s.sendProjectCommentWebhook(project, Comment{Author: "AI 助手", Body: reply, IsAI: true})
	}
	s.finishAIJob(jobID, err)
}

func (s *Server) requestCommentReply(project Project, commentID string, actor User) (string, error) {
	config := s.aiConfig()
	if !config.Enabled {
		return "", fmt.Errorf("AI 服务未启用，请由管理员在设置中配置")
	}
	if err := validateAIConnection(config); err != nil {
		return "", err
	}
	projectContext := project
	projectContext.Comments = make([]Comment, 0, len(project.Comments))
	found := false
	for _, comment := range project.Comments {
		projectContext.Comments = append(projectContext.Comments, comment)
		if comment.ID == commentID {
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("触发回复的评论不存在")
	}
	_ = s.ensureProjectRepository(project)
	repositoryFiles, _ := s.repositoryFiles(project.ID)
	contextJSON, _ := json.MarshalIndent(struct {
		Project
		RepositoryFiles []RepositoryFile `json:"repositoryFiles"`
	}{Project: projectContext, RepositoryFiles: repositoryFiles}, "", "  ")
	prompt := renderPrompt(defaultCommentReplyPrompt, map[string]string{
		"project": string(contextJSON), "commentId": commentID,
	}) + "\n只返回符合上述结构的 JSON。"
	messages := []chatMessage{
		{Role: "system", Content: coalesce(config.SystemPrompt, defaultSystemPrompt)},
		{Role: "user", Content: prompt},
	}
	tools := projectAgentTools()
	var searchClient *anySearchClient
	if config.SearchEnabled && config.SearchAPIKey != "" {
		tools = append(tools, anySearchTools()...)
		searchClient = newAnySearchClient(config)
	}
	for range 6 {
		result, err := s.chatCompletionWithTools(config, messages, tools)
		if err != nil {
			return "", err
		}
		if len(result.ToolCalls) == 0 {
			return parseCommentReply(result.Content)
		}
		messages = append(messages, chatMessage{Role: "assistant", Content: result.Content, ToolCalls: result.ToolCalls})
		for _, call := range result.ToolCalls {
			var output string
			if strings.HasPrefix(call.Function.Name, "project_") {
				output, err = executeProjectTool(s, project, actor, call)
			} else {
				output, err = executeAnySearchTool(searchClient, call)
			}
			if err != nil {
				return "", err
			}
			messages = append(messages, chatMessage{Role: "tool", Content: output, ToolCallID: call.ID})
		}
	}
	return "", fmt.Errorf("AI Agent 达到最大检索轮次，请缩小问题范围后重试")
}

func parseCommentReply(content string) (string, error) {
	var result struct {
		Comment string `json:"comment"`
	}
	if err := json.Unmarshal([]byte(extractJSON(content)), &result); err != nil || strings.TrimSpace(result.Comment) == "" {
		return "", fmt.Errorf("模型未返回有效的回复 JSON，请检查系统 Prompt")
	}
	return strings.TrimSpace(result.Comment), nil
}

func projectAgentTools() []chatTool {
	makeTool := func(name, description string, properties map[string]any, required []string) chatTool {
		if required == nil {
			required = []string{}
		}
		tool := chatTool{Type: "function"}
		tool.Function.Name = name
		tool.Function.Description = description
		tool.Function.Parameters = map[string]any{"type": "object", "properties": properties, "required": required}
		return tool
	}
	pathProperty := map[string]any{"type": "string", "description": "当前项目根目录内的相对路径，不能包含 .."}
	return []chatTool{
		makeTool("project_list_files", "列出当前项目的完整文件树、文件大小与最近修改者。", map[string]any{}, nil),
		makeTool("project_read_file", "读取当前项目中的文件内容。", map[string]any{"path": pathProperty}, []string{"path"}),
		makeTool("project_write_file", "新建或完整覆盖当前项目中的文件，会自动创建上级文件夹。用于用户明确要求的文档或文件修改。", map[string]any{"path": pathProperty, "content": map[string]any{"type": "string", "description": "文件的完整新内容"}}, []string{"path", "content"}),
		makeTool("project_create_folder", "在当前项目中新建文件夹，会自动创建上级目录。", map[string]any{"path": pathProperty}, []string{"path"}),
		makeTool("project_delete_path", "删除当前项目中的文件或文件夹；删除文件夹会包含其全部子路径。仅在用户明确要求删除时使用。", map[string]any{"path": pathProperty}, []string{"path"}),
	}
}

func executeProjectTool(s *Server, project Project, actor User, call chatToolCall) (string, error) {
	if !s.canAccessProject(actor, project) {
		return "", fmt.Errorf("当前用户无权操作该项目仓库")
	}
	var arguments map[string]any
	if err := json.Unmarshal([]byte(call.Function.Arguments), &arguments); err != nil {
		return "", fmt.Errorf("AI 返回了无效的文件工具参数")
	}
	agentActor := "AI 助手（" + actor.Name + " 触发）"
	if call.Function.Name == "project_list_files" {
		if err := s.ensureProjectRepository(project); err != nil {
			return "", err
		}
		items, err := s.repositoryFiles(project.ID)
		if err != nil {
			return "", err
		}
		encoded, _ := json.Marshal(items)
		return string(encoded), nil
	}
	rawPath, _ := arguments["path"].(string)
	if call.Function.Name == "project_read_file" {
		if err := s.ensureProjectRepository(project); err != nil {
			return "", err
		}
		item, err := s.repositoryFileByPath(project.ID, rawPath)
		if err != nil {
			return "", fmt.Errorf("读取项目文件失败：%w", err)
		}
		if item.Type != "file" {
			return "", fmt.Errorf("%s 是文件夹", item.Path)
		}
		return item.Content, nil
	}
	switch call.Function.Name {
	case "project_write_file":
		content, _ := arguments["content"].(string)
		item, err := s.writeRepositoryPath(project, agentActor, rawPath, content, "file")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已写入 %s（%d 字节），操作已审计。", item.Path, item.Size), nil
	case "project_create_folder":
		item, err := s.writeRepositoryPath(project, agentActor, rawPath, "", "directory")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("已创建文件夹 %s，操作已审计。", item.Path), nil
	case "project_delete_path":
		if err := s.deleteRepositoryPath(project, agentActor, rawPath); err != nil {
			return "", err
		}
		return fmt.Sprintf("已删除 %s，操作已审计。", rawPath), nil
	default:
		return "", fmt.Errorf("不支持的项目工具：%s", call.Function.Name)
	}
}

func anySearchTools() []chatTool {
	search := chatTool{Type: "function"}
	search.Function.Name = "anysearch_search"
	search.Function.Description = "使用 AnySearch 搜索实时网页、文档和资料。需要项目外部信息、最新资料或来源时调用。"
	search.Function.Parameters = map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query":       map[string]any{"type": "string", "description": "单一意图的自然语言检索词"},
			"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 10, "default": 5},
		},
		"required": []string{"query"},
	}
	extract := chatTool{Type: "function"}
	extract.Function.Name = "anysearch_extract"
	extract.Function.Description = "使用 AnySearch 读取指定网页正文，用于核实搜索结果或获取可引用的完整资料。"
	extract.Function.Parameters = map[string]any{
		"type": "object",
		"properties": map[string]any{
			"url": map[string]any{"type": "string", "description": "HTTP 或 HTTPS 网页地址"},
		},
		"required": []string{"url"},
	}
	return []chatTool{search, extract}
}

func executeAnySearchTool(client *anySearchClient, call chatToolCall) (string, error) {
	if client == nil {
		return "", fmt.Errorf("AnySearch 未配置")
	}
	var arguments map[string]any
	if err := json.Unmarshal([]byte(call.Function.Arguments), &arguments); err != nil {
		return "", fmt.Errorf("AI 返回了无效的搜索参数")
	}
	switch call.Function.Name {
	case "anysearch_search":
		query, _ := arguments["query"].(string)
		if strings.TrimSpace(query) == "" {
			return "", fmt.Errorf("搜索关键词不能为空")
		}
		maxResults := 5
		if value, ok := arguments["max_results"].(float64); ok {
			maxResults = max(1, min(10, int(value)))
		}
		return client.callTool(context.Background(), "search", map[string]any{"query": strings.TrimSpace(query), "max_results": maxResults})
	case "anysearch_extract":
		value, _ := arguments["url"].(string)
		parsed, err := url.Parse(value)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return "", fmt.Errorf("网页地址无效")
		}
		return client.callTool(context.Background(), "extract", map[string]any{"url": value})
	default:
		return "", fmt.Errorf("不支持的 Agent 工具：%s", call.Function.Name)
	}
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

// generateDocumentForProject 按项目阶段生成文档：设计阶段产出设计文档，
// 转入正式开发后产出项目工程文档，两个版本序列彼此独立。
func (s *Server) generateDocumentForProject(projectID string, force bool) (DocumentVersion, bool, error) {
	project, err := s.projectByID(projectID)
	if err != nil {
		return DocumentVersion{}, false, err
	}
	config := s.aiConfig()
	design := project.Phase == "design"
	table := "document_versions"
	labelPrefix := "v0."
	repositoryPath := "docs/ARCHITECTURE.md"
	prompt := config.DocumentPrompt
	if design {
		table = "design_versions"
		labelPrefix = "d0."
		repositoryPath = "docs/DESIGN.md"
		prompt = coalesce(strings.TrimSpace(config.DesignDocumentPrompt), defaultDesignDocumentPrompt)
	}
	versions := project.DocumentVersions
	if design {
		versions = project.DesignVersions
	}
	var sourceCount int
	var oldContent string
	if len(versions) > 0 {
		oldContent = versions[0].Content
		_ = s.db.QueryRow("SELECT source_comment_count FROM "+table+" WHERE project_id=? ORDER BY rowid DESC LIMIT 1", projectID).Scan(&sourceCount)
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
	document, err := s.requestDocument(project, oldContent, newComments, prompt)
	if err != nil {
		return DocumentVersion{}, false, err
	}
	count := len(versions)
	version := DocumentVersion{
		ID: fmt.Sprintf("v-%d", time.Now().UnixNano()), Label: fmt.Sprintf("%s%d", labelPrefix, count+1),
		CreatedAt: "刚刚", Author: "AI 助手", Content: document.Content, ChangeSummary: document.Summary,
	}
	if _, err := s.db.Exec("INSERT INTO "+table+"(id,project_id,label,created_at,author,content,change_summary,source_comment_count) VALUES(?,?,?,?,?,?,?,?)", version.ID, projectID, version.Label, version.CreatedAt, version.Author, version.Content, version.ChangeSummary, len(project.Comments)); err != nil {
		return DocumentVersion{}, false, err
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", projectID)
	notificationTitle := "项目文档已更新"
	if design {
		notificationTitle = "设计文档已更新"
	}
	s.addNotification(notificationTitle, fmt.Sprintf("%s · %s", project.Title, version.Label), "document", false, projectID)
	s.audit("AI 助手", "document.generate", projectID, version.Label+" · "+version.ChangeSummary)
	_, _ = s.writeRepositoryPath(project, "AI 助手", repositoryPath, document.Content, "file")
	if design {
		_ = s.sendProjectDesignDocumentWebhook(project, version)
	} else {
		_ = s.sendProjectDocumentWebhook(project, version)
	}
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

func (s *Server) requestDocument(project Project, oldContent string, comments []Comment, promptTemplate string) (aiDocument, error) {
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
	prompt := renderPrompt(promptTemplate, map[string]string{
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
	result, err := s.chatCompletionWithTools(config, []chatMessage{
		{Role: "system", Content: coalesce(config.SystemPrompt, defaultSystemPrompt)},
		{Role: "user", Content: prompt},
	}, nil)
	if err != nil {
		return "", err
	}
	return result.Content, nil
}

func (s *Server) chatCompletionWithTools(config AIConfig, messages []chatMessage, tools []chatTool) (chatCompletionResult, error) {
	if err := validateAIConnection(config); err != nil {
		return chatCompletionResult{}, err
	}
	payload := map[string]any{
		"model":       config.Model,
		"messages":    messages,
		"temperature": config.Temperature,
		"max_tokens":  config.MaxTokens,
	}
	if len(tools) > 0 {
		payload["tools"] = tools
		payload["tool_choice"] = "auto"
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
		return chatCompletionResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.APIKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return chatCompletionResult{}, fmt.Errorf("无法连接 AI 服务：%w", err)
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
		return chatCompletionResult{}, fmt.Errorf("AI API 返回 HTTP %d：%s", resp.StatusCode, message)
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content   json.RawMessage `json:"content"`
				ToolCalls []chatToolCall  `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || len(result.Choices) == 0 {
		return chatCompletionResult{}, fmt.Errorf("AI 服务返回了无法识别的响应")
	}
	message := result.Choices[0].Message
	content := decodeAIContent(message.Content)
	if strings.TrimSpace(content) == "" && len(message.ToolCalls) == 0 {
		return chatCompletionResult{}, fmt.Errorf("AI 服务返回了空内容")
	}
	return chatCompletionResult{Content: content, ToolCalls: message.ToolCalls}, nil
}

func decodeAIContent(raw json.RawMessage) string {
	var content string
	if err := json.Unmarshal(raw, &content); err == nil {
		return content
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		for _, part := range parts {
			content += part.Text
		}
	}
	return content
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
