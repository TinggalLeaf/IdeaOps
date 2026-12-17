package main

import (
	"database/sql"
	"sync"
	"time"
)

type Server struct {
	db          *sql.DB
	secret      []byte
	uploadDir   string
	webhookMu   sync.Mutex
	webhookSeen map[string]time.Time
}

type AIConfig struct {
	Enabled        bool
	BaseURL        string
	APIKey         string
	Model          string
	Temperature    float64
	MaxTokens      int
	TimeoutSeconds int
	SystemPrompt   string
	AnalysisPrompt string
	DocumentPrompt string
	AutoAnalyze    bool
	AutoDocument   bool
	CommentReply   bool
}

type AISettings struct {
	Enabled          bool    `json:"enabled"`
	BaseURL          string  `json:"baseUrl"`
	APIKeyConfigured bool    `json:"apiKeyConfigured"`
	Model            string  `json:"model"`
	Temperature      float64 `json:"temperature"`
	MaxTokens        int     `json:"maxTokens"`
	TimeoutSeconds   int     `json:"timeoutSeconds"`
	SystemPrompt     string  `json:"systemPrompt"`
	AnalysisPrompt   string  `json:"analysisPrompt"`
	DocumentPrompt   string  `json:"documentPrompt"`
	AutoAnalyze      bool    `json:"autoAnalyze"`
	AutoDocument     bool    `json:"autoDocument"`
	CommentReply     bool    `json:"commentReply"`
}

type WorkspaceSettings struct {
	Name                     string `json:"name"`
	Description              string `json:"description"`
	DocumentIntervalMinutes  int    `json:"documentIntervalMinutes"`
	UploadMaxMB              int    `json:"uploadMaxMB"`
	SessionHours             int    `json:"sessionHours"`
	AllowMemberProjectCreate bool   `json:"allowMemberProjectCreate"`
}

type AIJob struct {
	ID           string `json:"id"`
	ProjectID    string `json:"projectId"`
	ProjectTitle string `json:"projectTitle"`
	Kind         string `json:"kind"`
	Status       string `json:"status"`
	Error        string `json:"error"`
	CreatedAt    string `json:"createdAt"`
	CompletedAt  string `json:"completedAt"`
}

type User struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Email        string `json:"email"`
	Role         string `json:"role"`
	Initials     string `json:"initials"`
	Active       bool   `json:"active"`
	LastSeen     string `json:"lastSeen"`
	PasswordHash string `json:"-"`
}

type Comment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Initials  string `json:"initials"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	IsAI      bool   `json:"isAI"`
}

type DocumentVersion struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	CreatedAt     string `json:"createdAt"`
	Author        string `json:"author"`
	Content       string `json:"content"`
	ChangeSummary string `json:"changeSummary"`
}

type Project struct {
	ID               string            `json:"id"`
	Title            string            `json:"title"`
	Summary          string            `json:"summary"`
	Description      string            `json:"description"`
	Status           string            `json:"status"`
	Tags             []string          `json:"tags"`
	Owner            string            `json:"owner"`
	OwnerID          string            `json:"ownerId"`
	OwnerInitials    string            `json:"ownerInitials"`
	UpdatedAt        string            `json:"updatedAt"`
	AIScore          int               `json:"aiScore"`
	AILabel          string            `json:"aiLabel"`
	Members          []string          `json:"members"`
	Comments         []Comment         `json:"comments"`
	DocumentVersions []DocumentVersion `json:"documentVersions"`
}

type Notification struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Time      string `json:"time"`
	Read      bool   `json:"read"`
	Type      string `json:"type"`
}

type AuditLog struct {
	ID        string `json:"id"`
	Actor     string `json:"actor"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

type Bootstrap struct {
	CurrentUser    User              `json:"currentUser"`
	Users          []User            `json:"users"`
	Projects       []Project         `json:"projects"`
	Notifications  []Notification    `json:"notifications"`
	Workspace      WorkspaceSettings `json:"workspace"`
	AIEnabled      bool              `json:"aiEnabled"`
	AI             AISettings        `json:"ai"`
	AIJobs         []AIJob           `json:"aiJobs"`
	WebhookURL     string            `json:"webhookUrl"`
	WebhookEnabled bool              `json:"webhookEnabled"`
	WebhookEvents  []string          `json:"webhookEvents"`
}

const defaultAnalysisPrompt = `你是项目孵化助手。请基于提供的信息分析想法，不要编造事实，返回严格 JSON：{"score":0-100整数,"label":"简短结论","comment":"技术可行性、主要风险和下一步建议，180字以内"}。
标题：{{title}}
描述：{{description}}
当前标签：{{tags}}`

const defaultDocumentPrompt = `你是项目文档助手。根据旧文档和最新讨论增量重写项目文档，返回严格 JSON：{"content":"完整 Markdown","summary":"本次变化摘要"}。保留有效旧内容，补充已确认的决策、计划、风险和待办，不要编造事实。
项目：{{title}}
项目描述：{{description}}
旧文档：
{{oldDocument}}
最新讨论：
{{discussion}}`

const defaultSystemPrompt = "你是 IdeaOps 工作区中的严谨项目协作助手。只返回用户要求的结构化结果。"

type Claims struct {
	Subject string
	Role    string
	Expires time.Time
	Key     string
}
