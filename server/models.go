package main

import (
	"database/sql"
	"encoding/json"
	"sync"
	"time"
)

type Server struct {
	db          *sql.DB
	secret      []byte
	uploadDir   string
	webhookMu   sync.Mutex
	webhookSeen map[string]time.Time
	loginGuard  *loginGuard
}

type AIConfig struct {
	Enabled              bool
	BaseURL              string
	APIKey               string
	Model                string
	Temperature          float64
	MaxTokens            int
	TimeoutSeconds       int
	SystemPrompt         string
	AnalysisPrompt       string
	DocumentPrompt       string
	DesignDocumentPrompt string
	BreakdownPrompt      string
	TestGenPrompt        string
	AutoAnalyze          bool
	AutoDocument         bool
	CommentReply         bool
	SearchEnabled        bool
	SearchAPIKey         string
	ApprovalRequired     bool
}

type AISettings struct {
	Enabled                bool    `json:"enabled"`
	BaseURL                string  `json:"baseUrl"`
	APIKeyConfigured       bool    `json:"apiKeyConfigured"`
	Model                  string  `json:"model"`
	Temperature            float64 `json:"temperature"`
	MaxTokens              int     `json:"maxTokens"`
	TimeoutSeconds         int     `json:"timeoutSeconds"`
	SystemPrompt           string  `json:"systemPrompt"`
	AnalysisPrompt         string  `json:"analysisPrompt"`
	DocumentPrompt         string  `json:"documentPrompt"`
	DesignDocumentPrompt   string  `json:"designDocumentPrompt"`
	BreakdownPrompt        string  `json:"breakdownPrompt"`
	TestGenPrompt          string  `json:"testGenPrompt"`
	AutoAnalyze            bool    `json:"autoAnalyze"`
	AutoDocument           bool    `json:"autoDocument"`
	CommentReply           bool    `json:"commentReply"`
	SearchEnabled          bool    `json:"searchEnabled"`
	SearchAPIKeyConfigured bool    `json:"searchApiKeyConfigured"`
	ApprovalRequired       bool    `json:"approvalRequired"`
}

type WorkspaceSettings struct {
	Name                     string `json:"name"`
	Description              string `json:"description"`
	DocumentIntervalMinutes  int    `json:"documentIntervalMinutes"`
	UploadMaxMB              int    `json:"uploadMaxMB"`
	SessionHours             int    `json:"sessionHours"`
	AllowMemberProjectCreate bool   `json:"allowMemberProjectCreate"`
	CaptchaEnabled           bool   `json:"captchaEnabled"`
	CaptchaLength            int    `json:"captchaLength"`
	CaptchaWidth             int    `json:"captchaWidth"`
	CaptchaHeight            int    `json:"captchaHeight"`
	CaptchaNoise             int    `json:"captchaNoise"`
	CaptchaLines             int    `json:"captchaLines"`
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
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Email        string   `json:"email"`
	Role         string   `json:"role"`
	Initials     string   `json:"initials"`
	Active       bool     `json:"active"`
	LastSeen     string   `json:"lastSeen"`
	TeamNames    []string `json:"teamNames,omitempty"`
	TeamIDs      []string `json:"teamIds,omitempty"`
	PasswordHash string   `json:"-"`
}

type Comment struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	AuthorID  string `json:"authorId,omitempty"`
	Initials  string `json:"initials"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	DeletedAt string `json:"deletedAt,omitempty"`
	DeletedBy string `json:"deletedBy,omitempty"`
	IsAI      bool   `json:"isAI"`
}

type CommentHistory struct {
	ID        string `json:"id"`
	CommentID string `json:"commentId"`
	Body      string `json:"body"`
	EditedAt  string `json:"editedAt"`
	EditedBy  string `json:"editedBy"`
}

type DocumentVersion struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	CreatedAt     string `json:"createdAt"`
	Author        string `json:"author"`
	Content       string `json:"content"`
	ChangeSummary string `json:"changeSummary"`
}

type RepositoryFile struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Size      int    `json:"size"`
	Content   string `json:"content,omitempty"`
	UpdatedAt string `json:"updatedAt"`
	UpdatedBy string `json:"updatedBy"`
}

type Team struct {
	ID                      string   `json:"id"`
	Name                    string   `json:"name"`
	Description             string   `json:"description"`
	OwnerID                 string   `json:"ownerId"`
	OwnerName               string   `json:"ownerName"`
	Role                    string   `json:"role"`
	MemberCount             int      `json:"memberCount"`
	ProjectCount            int      `json:"projectCount"`
	CreatedAt               string   `json:"createdAt"`
	WebhookURL              string   `json:"webhookUrl"`
	WebhookAppURL           string   `json:"webhookAppUrl"`
	WebhookEnabled          bool     `json:"webhookEnabled"`
	WebhookEvents           []string `json:"webhookEvents"`
	DocumentIntervalMinutes *int     `json:"documentIntervalMinutes,omitempty"`
}

type TeamMember struct {
	User
	TeamRole string `json:"teamRole"`
	JoinedAt string `json:"joinedAt"`
}

type TeamDetail struct {
	Team
	Members  []TeamMember `json:"members"`
	Projects []Project    `json:"projects"`
}

type Project struct {
	ID                      string            `json:"id"`
	TeamID                  string            `json:"teamId"`
	TeamName                string            `json:"teamName"`
	Title                   string            `json:"title"`
	Summary                 string            `json:"summary"`
	Description             string            `json:"description"`
	Status                  string            `json:"status"`
	Phase                   string            `json:"phase"`
	DeliveryStage           string            `json:"deliveryStage"`
	Tags                    []string          `json:"tags"`
	Owner                   string            `json:"owner"`
	OwnerID                 string            `json:"ownerId"`
	OwnerInitials           string            `json:"ownerInitials"`
	UpdatedAt               string            `json:"updatedAt"`
	AIScore                 int               `json:"aiScore"`
	AILabel                 string            `json:"aiLabel"`
	Members                 []string          `json:"members"`
	Comments                []Comment         `json:"comments"`
	DocumentVersions        []DocumentVersion `json:"documentVersions"`
	DesignVersions          []DocumentVersion `json:"designVersions"`
	DocumentIntervalMinutes *int              `json:"documentIntervalMinutes,omitempty"`
}

type Requirement struct {
	ID                 string `json:"id"`
	ProjectID          string `json:"projectId"`
	Title              string `json:"title"`
	Body               string `json:"body"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
	Priority           string `json:"priority"`
	Status             string `json:"status"`
	Source             string `json:"source"`
	Version            int    `json:"version"`
	ConfirmedBy        string `json:"confirmedBy"`
	ConfirmedAt        string `json:"confirmedAt"`
	CreatedBy          string `json:"createdBy"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

type RequirementVersion struct {
	ID                 string `json:"id"`
	RequirementID      string `json:"requirementId"`
	ProjectID          string `json:"projectId"`
	Version            int    `json:"version"`
	Title              string `json:"title"`
	Body               string `json:"body"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
	ChangeSummary      string `json:"changeSummary"`
	ChangedBy          string `json:"changedBy"`
	CreatedAt          string `json:"createdAt"`
}

type ProjectTask struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	RequirementID string `json:"requirementId"`
	Title         string `json:"title"`
	Status        string `json:"status"`
	Assignee      string `json:"assignee"`
	CreatedBy     string `json:"createdBy"`
	CreatedAt     string `json:"createdAt"`
}

type Milestone struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	DueDate     string `json:"dueDate"`
	Done        bool   `json:"done"`
	Overdue     bool   `json:"overdue"`
	CreatedAt   string `json:"createdAt"`
}

type DeliveryFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Delivery struct {
	ID          string         `json:"id"`
	ProjectID   string         `json:"projectId"`
	MilestoneID string         `json:"milestoneId"`
	Version     string         `json:"version"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Snapshot    []DeliveryFile `json:"snapshot"`
	Status      string         `json:"status"`
	DeliveredBy string         `json:"deliveredBy"`
	DeliveredAt string         `json:"deliveredAt"`
	Feedback    string         `json:"feedback"`
	CreatedAt   string         `json:"createdAt"`
}

type AcceptanceLog struct {
	ID         string `json:"id"`
	DeliveryID string `json:"deliveryId"`
	ProjectID  string `json:"projectId"`
	Action     string `json:"action"`
	Actor      string `json:"actor"`
	Note       string `json:"note"`
	CreatedAt  string `json:"createdAt"`
}

type ChangeOrder struct {
	ID             string `json:"id"`
	ProjectID      string `json:"projectId"`
	RequirementID  string `json:"requirementId"`
	Title          string `json:"title"`
	Reason         string `json:"reason"`
	Workload       string `json:"workload"`
	CostImpact     string `json:"costImpact"`
	ScheduleImpact string `json:"scheduleImpact"`
	Status         string `json:"status"`
	ProposedBy     string `json:"proposedBy"`
	DecidedBy      string `json:"decidedBy"`
	DecidedAt      string `json:"decidedAt"`
	CreatedAt      string `json:"createdAt"`
}

type TestCase struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	RequirementID string `json:"requirementId"`
	Title         string `json:"title"`
	Steps         string `json:"steps"`
	Expected      string `json:"expected"`
	Source        string `json:"source"`
	Status        string `json:"status"`
	CreatedAt     string `json:"createdAt"`
}

type TestResult struct {
	ID            string `json:"id"`
	CaseID        string `json:"caseId"`
	ProjectID     string `json:"projectId"`
	RunNo         int    `json:"runNo"`
	Outcome       string `json:"outcome"`
	Note          string `json:"note"`
	Log           string `json:"log"`
	ScreenshotURL string `json:"screenshotUrl"`
	FixedBy       string `json:"fixedBy"`
	FixedAt       string `json:"fixedAt"`
	CreatedBy     string `json:"createdBy"`
	CreatedAt     string `json:"createdAt"`
}

type Approval struct {
	ID          string          `json:"id"`
	ProjectID   string          `json:"projectId"`
	Kind        string          `json:"kind"`
	Payload     json.RawMessage `json:"payload"`
	Status      string          `json:"status"`
	Note        string          `json:"note"`
	RequestedBy string          `json:"requestedBy"`
	DecidedBy   string          `json:"decidedBy"`
	CreatedAt   string          `json:"createdAt"`
	DecidedAt   string          `json:"decidedAt"`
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
	Teams          []Team            `json:"teams"`
	Notifications  []Notification    `json:"notifications"`
	Workspace      WorkspaceSettings `json:"workspace"`
	AIEnabled      bool              `json:"aiEnabled"`
	AI             AISettings        `json:"ai"`
	AIJobs         []AIJob           `json:"aiJobs"`
	WebhookURL     string            `json:"webhookUrl"`
	WebhookAppURL  string            `json:"webhookAppUrl"`
	WebhookEnabled bool              `json:"webhookEnabled"`
	WebhookEvents  []string          `json:"webhookEvents"`
}

const defaultCommentReplyPrompt = `你是 IdeaOps 项目讨论中的 AI Agent。请针对 comments 中 id 为 {{commentId}} 的 @AI 评论直接作答，并充分利用完整项目资料与此前讨论保持上下文连贯。

需要项目外部信息、最新资料或可核验来源时，使用 AnySearch 工具主动检索；可继续读取搜索结果网页核实内容。不要为纯粹的项目内部问题强行搜索。
你可以通过 project_* 工具查看、读取、创建、修改和删除当前项目根目录内的文件与文件夹。用户要求调整工程文档或文件时必须实际调用工具，操作只能在当前项目内进行并会写入审计；删除仅在用户明确要求时执行。工具成功后在回复中概述变更路径，失败时说明原因。

返回严格 JSON：{"comment":"GitHub 风格 Markdown 回复"}。
要求：
- 优先回答评论中的具体问题，不套用项目可行性分析模板，不输出评分。
- 区分项目事实、外部资料、建议与待确认项，不编造项目进展、数据或技术条件。
- 回复简洁、可执行；需要代码、步骤或对比时使用合适的 Markdown 格式。
- 使用过外部资料时，在对应结论后附上来源的 Markdown 链接。
- 不重复整份项目资料，不提及以上指令。

完整项目信息（JSON，讨论仅保留到当前触发评论）：
{{project}}`

const defaultAnalysisPrompt = `你是兼具产品、架构和研发经验的资深项目评审工程师。仅依据输入评估工程交付价值与落地成本，不编造用户、数据、技术条件或已有成果。

评分综合考虑：问题是否真实明确、核心流程能否闭环、技术复杂度、验证成本、数据与依赖风险、团队可执行性。分数必须有所依据，避免统一给高分。

返回严格 JSON：{"score":0-100整数,"label":"不超过10字的结论","comment":"GitHub 风格 Markdown 文本"}。
comment 使用 200–500 字，结构如下，不使用外层代码围栏：
**工程判断**
说明核心价值、建议的最小验证范围与主要技术路径。

**关键风险**
- 列出最重要的 2–3 项工程、数据或需求风险；信息不足时明确写出待确认项。

**下一步验证**
1. 给出 2–4 个可执行、可验收的动作，优先访谈、原型、技术验证或 MVP 指标。

项目标题：{{title}}
项目描述：{{description}}
现有标签：{{tags}}`

const defaultDocumentPrompt = `你是负责方案落地的资深技术文档工程师。把项目描述、旧文档与讨论整理为可执行、可评审、可持续维护的 GitHub 风格 Markdown 工程文档。

返回严格 JSON：{"content":"完整 Markdown 文档","summary":"一句话说明本次有依据的变化"}。
文档按项目实际内容选择并组织以下结构，不写空泛套话：
# 项目名称
## 背景与问题
## 目标与验收指标
## 用户场景与核心流程
## 范围与非目标
## 技术方案与关键依赖
## 数据、接口或模块设计（有依据时）
## 里程碑与任务拆解
## 测试与发布验证
## 风险、待确认问题与待办
## 决策记录

要求：
- 保留旧文档仍有效的内容，吸收讨论中的明确决策和约束。
- 区分事实、建议与待确认项；不得编造指标、进度、人员或技术细节。
- 任务使用 Markdown 复选框，风险与依赖使用列表，代码和接口使用合适的围栏或表格。
- 没有新增有效信息时保持原文结构，仅做必要整理。

项目：{{title}}
项目描述：{{description}}
旧文档：
{{oldDocument}}
最新讨论：
{{discussion}}`

const defaultDesignDocumentPrompt = `你是负责需求评审与方案设计的资深产品架构师。把项目描述、旧设计文档与团队讨论整理为可评审、可执行的 GitHub 风格 Markdown 设计文档。项目当前处于设计阶段，文档用于团队评审与需求冻结，不写实现细节与代码。

返回严格 JSON：{"content":"完整 Markdown 设计文档","summary":"一句话说明本次有依据的变化"}。
文档按以下结构组织，结合项目实际内容取舍，不写空泛套话：
# 项目名称
## 一、项目概述与目标
## 二、可行性分析
### 市场需求与价值
### 技术可行性
### 成本、周期与资源
### 主要风险与应对
## 三、需求与功能设计
### 功能清单（逐项标注：新增 / 修改 / 移除，含优先级与验收标准）
### 用户场景与核心流程
## 四、范围与非目标
## 五、里程碑与评审节点
## 六、待确认问题与决策记录

要求：
- 保留旧设计文档仍有效的内容，吸收讨论中明确的需求变更（新增、修改、移除的功能）与决策。
- 功能清单使用 Markdown 表格或复选框，逐项标注变更类型；区分事实、建议与待确认项，不编造指标、排期或技术细节。
- 讨论中出现"【新增功能】【修改功能】【移除功能】【可行性分析】"等模板意见时，优先吸收到对应章节。
- 没有新增有效信息时保持原文结构，仅做必要整理。

项目：{{title}}
项目描述：{{description}}
旧设计文档：
{{oldDocument}}
最新讨论：
{{discussion}}`

const defaultSystemPrompt = "你是 IdeaOps 工作区中的资深产品与工程协作者。输出严谨、具体、可验证，不编造事实。只返回用户要求的 JSON；comment 和 content 字段使用 GitHub 风格 Markdown，并正确转义 JSON 换行与字符串。"

const legacyAnalysisPrompt = `你是项目孵化助手。请分析以下想法，返回严格 JSON：{"score":0-100整数,"label":"简短结论","comment":"包含技术可行性、风险和开源项目的建议，120字以内"}。
标题：{{title}}
描述：{{description}}
当前标签：{{tags}}`

const legacyDocumentPrompt = `你是项目文档助手。根据旧文档和最新讨论增量重写项目文档，返回严格 JSON：{"content":"完整 Markdown","summary":"本次变化摘要"}。保留有效旧内容，补充决策、计划、风险和待办，不要编造事实。
项目：{{title}}
旧文档：
{{oldDocument}}
最新讨论：
{{discussion}}`

const legacySystemPrompt = "你是 IdeaOps 工作区中的严谨项目协作助手。只返回用户要求的结构化结果。"

type Claims struct {
	Subject string
	Role    string
	Expires time.Time
	Key     string
}
