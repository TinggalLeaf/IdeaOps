package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type aiSettingsInput struct {
	Enabled              bool    `json:"enabled"`
	BaseURL              string  `json:"baseUrl"`
	APIKey               string  `json:"apiKey"`
	ClearAPIKey          bool    `json:"clearApiKey"`
	Model                string  `json:"model"`
	Temperature          float64 `json:"temperature"`
	MaxTokens            int     `json:"maxTokens"`
	TimeoutSeconds       int     `json:"timeoutSeconds"`
	SystemPrompt         string  `json:"systemPrompt"`
	AnalysisPrompt       string  `json:"analysisPrompt"`
	DocumentPrompt       string  `json:"documentPrompt"`
	DesignDocumentPrompt string  `json:"designDocumentPrompt"`
	BreakdownPrompt      string  `json:"breakdownPrompt"`
	TestGenPrompt        string  `json:"testGenPrompt"`
	AutoAnalyze          bool    `json:"autoAnalyze"`
	AutoDocument         bool    `json:"autoDocument"`
	CommentReply         bool    `json:"commentReply"`
	SearchEnabled        bool    `json:"searchEnabled"`
	SearchAPIKey         string  `json:"searchApiKey"`
	ClearSearchAPIKey    bool    `json:"clearSearchApiKey"`
	ApprovalRequired     bool    `json:"approvalRequired"`
}

func (s *Server) workspaceSettings() WorkspaceSettings {
	interval, _ := strconv.Atoi(s.setting("document_interval_minutes"))
	uploadMaxMB, _ := strconv.Atoi(s.setting("upload_max_mb"))
	sessionHours, _ := strconv.Atoi(s.setting("session_hours"))
	return WorkspaceSettings{
		Name: s.setting("workspace_name"), Description: s.setting("workspace_description"),
		DocumentIntervalMinutes: max(1, min(43200, interval)), UploadMaxMB: max(1, min(100, uploadMaxMB)),
		SessionHours:             max(1, min(720, sessionHours)),
		AllowMemberProjectCreate: s.setting("allow_member_project_create") == "1",
		CaptchaEnabled:           s.setting("captcha_enabled") == "1",
		CaptchaLength:            atoiClamp(s.setting("captcha_length"), 4, 4, 8),
		CaptchaWidth:             atoiClamp(s.setting("captcha_width"), 240, 200, 400),
		CaptchaHeight:            atoiClamp(s.setting("captcha_height"), 80, 60, 120),
		CaptchaNoise:             atoiClamp(s.setting("captcha_noise"), 30, 0, 200),
		CaptchaLines:             atoiClamp(s.setting("captcha_lines"), 14, 0, 14),
	}
}

func (s *Server) updateWorkspace(w http.ResponseWriter, r *http.Request) {
	var input WorkspaceSettings
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" || len([]rune(input.Name)) > 40 || len([]rune(input.Description)) > 160 {
		writeError(w, http.StatusBadRequest, "工作区名称需为 1–40 字，描述不能超过 160 字")
		return
	}
	if input.DocumentIntervalMinutes < 1 || input.DocumentIntervalMinutes > 43200 || input.UploadMaxMB < 1 || input.UploadMaxMB > 100 || input.SessionHours < 1 || input.SessionHours > 720 {
		writeError(w, http.StatusBadRequest, "文档间隔、上传大小或登录有效期超出允许范围")
		return
	}
	if input.CaptchaLength < 4 || input.CaptchaLength > 8 || input.CaptchaWidth < 200 || input.CaptchaWidth > 400 || input.CaptchaHeight < 60 || input.CaptchaHeight > 120 || input.CaptchaNoise < 0 || input.CaptchaNoise > 200 {
		writeError(w, http.StatusBadRequest, "验证码长度、尺寸或噪点数量超出允许范围")
		return
	}
	for _, option := range []int{0, 2, 4, 8, 14} {
		if input.CaptchaLines == option {
			goto linesValid
		}
	}
	writeError(w, http.StatusBadRequest, "无效的验证码干扰线选项")
	return
linesValid:
	values := map[string]string{
		"workspace_name":              input.Name,
		"workspace_description":       input.Description,
		"document_interval_minutes":   strconv.Itoa(input.DocumentIntervalMinutes),
		"upload_max_mb":               strconv.Itoa(input.UploadMaxMB),
		"session_hours":               strconv.Itoa(input.SessionHours),
		"allow_member_project_create": boolString(input.AllowMemberProjectCreate),
		"captcha_enabled":             boolString(input.CaptchaEnabled),
		"captcha_length":              strconv.Itoa(input.CaptchaLength),
		"captcha_width":               strconv.Itoa(input.CaptchaWidth),
		"captcha_height":              strconv.Itoa(input.CaptchaHeight),
		"captcha_noise":               strconv.Itoa(input.CaptchaNoise),
		"captcha_lines":               strconv.Itoa(input.CaptchaLines),
	}
	if err := s.putSettings(values); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "workspace.update", "settings", "更新工作区设置")
	writeJSON(w, http.StatusOK, input)
}

func validateAISettings(input aiSettingsInput) error {
	if input.Temperature < 0 || input.Temperature > 2 {
		return fmt.Errorf("Temperature 需在 0–2 之间")
	}
	if input.MaxTokens < 128 || input.MaxTokens > 32768 || input.TimeoutSeconds < 5 || input.TimeoutSeconds > 180 {
		return fmt.Errorf("最大 Token 需为 128–32768，超时需为 5–180 秒")
	}
	if strings.TrimSpace(input.SystemPrompt) == "" || strings.TrimSpace(input.AnalysisPrompt) == "" || strings.TrimSpace(input.DocumentPrompt) == "" {
		return fmt.Errorf("系统、分析和文档 Prompt 均不能为空")
	}
	if strings.TrimSpace(input.DesignDocumentPrompt) == "" {
		return fmt.Errorf("设计文档 Prompt 不能为空")
	}
	if input.Enabled {
		config := AIConfig{BaseURL: strings.TrimSpace(input.BaseURL), APIKey: input.APIKey, Model: strings.TrimSpace(input.Model)}
		if err := validateAIConnection(config); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) updateAISettings(w http.ResponseWriter, r *http.Request) {
	var input aiSettingsInput
	if !decodeJSON(w, r, &input) {
		return
	}
	input.BaseURL = strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	input.Model = strings.TrimSpace(input.Model)
	apiKey := s.setting("ai_api_key")
	if input.ClearAPIKey {
		apiKey = ""
	} else if input.APIKey != "" {
		apiKey = strings.TrimSpace(input.APIKey)
	}
	input.APIKey = apiKey
	searchAPIKey := s.setting("anysearch_api_key")
	if input.ClearSearchAPIKey {
		searchAPIKey = ""
	} else if input.SearchAPIKey != "" {
		searchAPIKey = strings.TrimSpace(input.SearchAPIKey)
	}
	if err := validateAISettings(input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	values := map[string]string{
		"ai_enabled": boolString(input.Enabled), "ai_base_url": input.BaseURL, "ai_api_key": apiKey,
		"ai_model": input.Model, "ai_temperature": strconv.FormatFloat(input.Temperature, 'f', -1, 64),
		"ai_max_tokens": strconv.Itoa(input.MaxTokens), "ai_timeout_seconds": strconv.Itoa(input.TimeoutSeconds),
		"ai_system_prompt": input.SystemPrompt, "ai_analysis_prompt": input.AnalysisPrompt,
		"ai_document_prompt": input.DocumentPrompt, "ai_design_document_prompt": input.DesignDocumentPrompt,
		"ai_breakdown_prompt": input.BreakdownPrompt, "ai_testgen_prompt": input.TestGenPrompt,
		"ai_approval_required": boolString(input.ApprovalRequired),
		"ai_auto_analyze":      boolString(input.AutoAnalyze),
		"ai_auto_document":     boolString(input.AutoDocument), "ai_comment_reply": boolString(input.CommentReply),
		"ai_search_enabled": boolString(input.SearchEnabled), "anysearch_api_key": searchAPIKey,
	}
	if err := s.putSettings(values); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "ai.update", "settings", "更新 AI 服务、搜索 Agent、参数与自动化设置")
	writeJSON(w, http.StatusOK, publicAISettings(s.aiConfig()))
}

func (s *Server) configForAIInput(input aiSettingsInput) AIConfig {
	config := s.aiConfig()
	config.BaseURL = strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	config.Model = strings.TrimSpace(input.Model)
	config.Temperature = input.Temperature
	config.MaxTokens = input.MaxTokens
	config.TimeoutSeconds = input.TimeoutSeconds
	config.SystemPrompt = input.SystemPrompt
	config.DesignDocumentPrompt = input.DesignDocumentPrompt
	config.BreakdownPrompt = input.BreakdownPrompt
	config.TestGenPrompt = input.TestGenPrompt
	config.ApprovalRequired = input.ApprovalRequired
	if input.ClearAPIKey {
		config.APIKey = ""
	} else if strings.TrimSpace(input.APIKey) != "" {
		config.APIKey = strings.TrimSpace(input.APIKey)
	}
	return config
}

func (s *Server) testAISettings(w http.ResponseWriter, r *http.Request) {
	var input aiSettingsInput
	if !decodeJSON(w, r, &input) {
		return
	}
	config := s.configForAIInput(input)
	latency, err := s.testAIConnection(config)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	current, _ := s.currentUser(r)
	s.audit(current.Name, "ai.test", "settings", fmt.Sprintf("%s · %dms", config.Model, latency))
	writeJSON(w, http.StatusOK, map[string]any{"connected": true, "latencyMs": latency, "model": config.Model})
}

func (s *Server) listAISettingsModels(w http.ResponseWriter, r *http.Request) {
	var input aiSettingsInput
	if !decodeJSON(w, r, &input) {
		return
	}
	models, err := s.listAIModels(s.configForAIInput(input))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models, "count": len(models)})
}

func (s *Server) putSettings(values map[string]string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, value := range values {
		if _, err := tx.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
