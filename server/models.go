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
	ai          AIConfig
	webhookMu   sync.Mutex
	webhookSeen map[string]time.Time
}

type AIConfig struct {
	BaseURL string
	APIKey  string
	Model   string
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
	OwnerInitials    string            `json:"ownerInitials"`
	UpdatedAt        string            `json:"updatedAt"`
	AIScore          int               `json:"aiScore"`
	AILabel          string            `json:"aiLabel"`
	Members          []string          `json:"members"`
	Comments         []Comment         `json:"comments"`
	DocumentVersions []DocumentVersion `json:"documentVersions"`
}

type Notification struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Time   string `json:"time"`
	Read   bool   `json:"read"`
	Type   string `json:"type"`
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
	CurrentUser      User           `json:"currentUser"`
	Users            []User         `json:"users"`
	Projects         []Project      `json:"projects"`
	Notifications    []Notification `json:"notifications"`
	WebhookURL       string         `json:"webhookUrl"`
	WebhookEnabled   bool           `json:"webhookEnabled"`
	WebhookEvents    []string       `json:"webhookEvents"`
	AIAnalysisPrompt string         `json:"aiAnalysisPrompt"`
	AIDocumentPrompt string         `json:"aiDocumentPrompt"`
}

const defaultAnalysisPrompt = `你是项目孵化助手。请分析以下想法，返回严格 JSON：{"score":0-100整数,"label":"简短结论","comment":"包含技术可行性、风险和开源项目的建议，120字以内"}。
标题：{{title}}
描述：{{description}}
当前标签：{{tags}}`

const defaultDocumentPrompt = `你是项目文档助手。根据旧文档和最新讨论增量重写项目文档，返回严格 JSON：{"content":"完整 Markdown","summary":"本次变化摘要"}。保留有效旧内容，补充决策、计划、风险和待办，不要编造事实。
项目：{{title}}
旧文档：
{{oldDocument}}
最新讨论：
{{discussion}}`

type Claims struct {
	Subject string
	Role    string
	Expires time.Time
}
