package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// 主流程阶段：需求录入 → AI 拆解 → 人工确认 → 开发执行 → 测试验证 →
// 生成交付包 → 客户验收 → 需求变更 → 再次交付 → 项目归档
var pipelineStages = []string{"intake", "breakdown", "confirmation", "development", "testing", "delivery", "acceptance", "change", "redelivery", "archived"}

func pipelineStageLabel(stage string) string {
	return map[string]string{
		"intake": "需求录入", "breakdown": "AI 拆解", "confirmation": "人工确认",
		"development": "开发执行", "testing": "测试验证", "delivery": "生成交付包",
		"acceptance": "客户验收", "change": "需求变更", "redelivery": "再次交付", "archived": "项目归档",
	}[stage]
}

func validPipelineStage(stage string) bool {
	for _, item := range pipelineStages {
		if item == stage {
			return true
		}
	}
	return false
}

// validScreenshotURL 只允许站内上传路径或 http(s) 地址，防止 javascript: 等协议进入证据链接。
func validScreenshotURL(value string) bool {
	if strings.HasPrefix(value, "/uploads/") && !strings.Contains(value, "..") {
		return true
	}
	return validAbsoluteHTTPURL(value)
}

func (s *Server) setPipelineStage(projectID, stage string) {
	_, _ = s.db.Exec("UPDATE projects SET delivery_stage=?,updated_at='刚刚' WHERE id=?", stage, projectID)
}

// hasRedeliveryHistory 用于区分“生成交付包”和“再次交付”。
func (s *Server) hasRedeliveryHistory(projectID string) bool {
	var count int
	_ = s.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM deliveries WHERE project_id=? AND status='rejected') +
		(SELECT COUNT(*) FROM change_orders WHERE project_id=? AND status='approved')`, projectID, projectID).Scan(&count)
	return count > 0
}

func (s *Server) canUseDeliveryTools(user User, project Project) bool {
	return user.Role == "admin" || s.canAccessTeam(user, project.TeamID) || s.isProjectClient(user.ID, project.ID)
}

func (s *Server) deliverProject(w http.ResponseWriter, r *http.Request, project Project, parts []string) {
	if len(parts) == 4 {
		s.deliveryBoard(w, project)
		return
	}
	rest := parts[5:]
	switch parts[4] {
	case "requirements":
		s.requirementsRoute(w, r, project, rest)
	case "tasks":
		s.tasksRoute(w, r, project, rest)
	case "milestones":
		s.milestonesRoute(w, r, project, rest)
	case "deliveries":
		s.deliveriesRoute(w, r, project, rest)
	case "change-orders":
		s.changeOrdersRoute(w, r, project, rest)
	case "test-cases":
		s.testCasesRoute(w, r, project, rest)
	case "approvals":
		s.approvalsRoute(w, r, project, rest)
	case "clients":
		s.clientsRoute(w, r, project, rest)
	case "pipeline":
		if len(parts) == 5 && r.Method == http.MethodPost {
			s.setPipeline(w, r, project)
			return
		}
		writeError(w, http.StatusNotFound, "接口不存在")
	case "ai":
		s.deliveryAIRoute(w, r, project, rest)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

type deliveryBoardView struct {
	Requirements []Requirement `json:"requirements"`
	Tasks        []ProjectTask `json:"tasks"`
	Milestones   []Milestone   `json:"milestones"`
	Deliveries   []Delivery    `json:"deliveries"`
	ChangeOrders []ChangeOrder `json:"changeOrders"`
	TestCases    []TestCase    `json:"testCases"`
	Approvals    []Approval    `json:"approvals"`
	Clients      []string      `json:"clients"`
	Stage        string        `json:"stage"`
	BlockingFail []string      `json:"blockingFailures"`
}

func (s *Server) deliveryBoard(w http.ResponseWriter, project Project) {
	board := deliveryBoardView{Stage: project.DeliveryStage, Clients: []string{}, BlockingFail: []string{}}
	board.Requirements, _ = s.projectRequirements(project.ID)
	board.Tasks, _ = s.projectTasks(project.ID)
	board.Milestones, _ = s.projectMilestones(project.ID)
	board.Deliveries, _ = s.projectDeliveries(project.ID)
	board.ChangeOrders, _ = s.projectChangeOrders(project.ID)
	board.TestCases, _ = s.projectTestCases(project.ID)
	board.Approvals, _ = s.projectApprovals(project.ID)
	_, board.BlockingFail = s.hasBlockingFailures(project.ID)
	for _, id := range s.projectClientIDs(project.ID) {
		if user, err := s.userByID(id); err == nil {
			board.Clients = append(board.Clients, user.Name)
		}
	}
	writeJSON(w, http.StatusOK, board)
}

// ---------- 需求与验收标准 ----------

func (s *Server) requirementsRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	canEdit := s.canAccessTeam(current, project.TeamID) || current.Role == "admin"
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectRequirements(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护需求")
			return
		}
		s.createRequirement(w, r, project, current)
	case len(rest) == 1 && r.Method == http.MethodPatch:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护需求")
			return
		}
		s.updateRequirement(w, r, project, rest[0], current)
	case len(rest) == 1 && r.Method == http.MethodDelete:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护需求")
			return
		}
		s.deleteRequirement(w, project, rest[0], current)
	case len(rest) == 2 && rest[1] == "versions" && r.Method == http.MethodGet:
		items, _ := s.requirementVersions(rest[0], project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 2 && rest[1] == "confirm" && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以确认需求")
			return
		}
		s.confirmRequirement(w, project, rest[0], current)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

type requirementInput struct {
	Title              string `json:"title"`
	Body               string `json:"body"`
	AcceptanceCriteria string `json:"acceptanceCriteria"`
	Priority           string `json:"priority"`
	ChangeSummary      string `json:"changeSummary"`
}

func (input requirementInput) normalize() requirementInput {
	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	input.AcceptanceCriteria = strings.TrimSpace(input.AcceptanceCriteria)
	if len([]rune(input.Title)) > 200 {
		input.Title = string([]rune(input.Title)[:200])
	}
	if len([]rune(input.Body)) > 20000 {
		input.Body = string([]rune(input.Body)[:20000])
	}
	if len([]rune(input.AcceptanceCriteria)) > 20000 {
		input.AcceptanceCriteria = string([]rune(input.AcceptanceCriteria)[:20000])
	}
	input.Priority = strings.ToUpper(strings.TrimSpace(input.Priority))
	switch input.Priority {
	case "P0", "P1", "P2", "P3", "P4":
	default:
		input.Priority = "P2"
	}
	return input
}

func (s *Server) createRequirement(w http.ResponseWriter, r *http.Request, project Project, current User) {
	var input requirementInput
	if !decodeJSON(w, r, &input) {
		return
	}
	input = input.normalize()
	if input.Title == "" {
		writeError(w, http.StatusBadRequest, "需求标题不能为空")
		return
	}
	id := fmt.Sprintf("req-%d", time.Now().UnixNano())
	now := nowStamp()
	_, err := s.db.Exec(`INSERT INTO requirements(id,project_id,title,body,acceptance_criteria,priority,status,source,version,created_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,'draft','manual',1,?,?,?)`, id, project.ID, input.Title, input.Body, input.AcceptanceCriteria, input.Priority, current.Name, now, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	item, _ := s.requirementByID(project.ID, id)
	_ = s.recordRequirementVersion(item, "初始版本", current.Name)
	s.touchProject(project.ID)
	s.audit(current.Name, "requirement.create", project.ID, input.Title)
	s.addNotification("新需求已录入", project.Title+" · "+input.Title, "status", false, project.ID)
	_ = s.sendProjectEvent("delivery_update", project, wecomCardInput{
		Title: "需求已录入", Summary: input.Title,
		Emphasis: &wecomEmphasis{Title: input.Priority, Desc: "需求优先级"},
	}, fmt.Sprintf("## 需求\n**%s**\n\n%s", webhookEscape(input.Title), webhookEscape(input.Body)))
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) updateRequirement(w http.ResponseWriter, r *http.Request, project Project, id string, current User) {
	item, err := s.requirementByID(project.ID, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "需求不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var input requirementInput
	if !decodeJSON(w, r, &input) {
		return
	}
	input = input.normalize()
	if input.Title == "" {
		writeError(w, http.StatusBadRequest, "需求标题不能为空")
		return
	}
	changed := input.Title != item.Title || input.Body != item.Body || input.AcceptanceCriteria != item.AcceptanceCriteria || input.Priority != item.Priority
	if !changed {
		writeJSON(w, http.StatusOK, item)
		return
	}
	item.Title, item.Body, item.AcceptanceCriteria, item.Priority = input.Title, input.Body, input.AcceptanceCriteria, input.Priority
	item.Version++
	item.Status = "draft"
	item.ConfirmedBy, item.ConfirmedAt = "", ""
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE requirements SET title=?,body=?,acceptance_criteria=?,priority=?,version=?,status='draft',confirmed_by='',confirmed_at='',updated_at=? WHERE id=? AND project_id=?`,
		item.Title, item.Body, item.AcceptanceCriteria, item.Priority, item.Version, nowStamp(), id, project.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.recordRequirementVersionTx(tx, item, coalesce(input.ChangeSummary, "需求修改，等待重新确认"), current.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.touchProject(project.ID)
	s.audit(current.Name, "requirement.update", project.ID, fmt.Sprintf("%s · v%d", item.Title, item.Version))
	updated, _ := s.requirementByID(project.ID, id)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) recordRequirementVersionTx(tx *sql.Tx, item Requirement, summary, actor string) error {
	_, err := tx.Exec(`INSERT INTO requirement_versions(id,requirement_id,project_id,version,title,body,acceptance_criteria,change_summary,changed_by,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		fmt.Sprintf("id-%s-v%d", item.ID, item.Version), item.ID, item.ProjectID, item.Version, item.Title, item.Body, item.AcceptanceCriteria, summary, actor, nowStamp())
	return err
}

func (s *Server) deleteRequirement(w http.ResponseWriter, project Project, id string, current User) {
	if _, err := s.requirementByID(project.ID, id); err != nil {
		writeError(w, http.StatusNotFound, "需求不存在")
		return
	}
	_, _ = s.db.Exec("UPDATE requirements SET deleted=1,updated_at=? WHERE id=? AND project_id=?", nowStamp(), id, project.ID)
	s.touchProject(project.ID)
	s.audit(current.Name, "requirement.delete", project.ID, id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) confirmRequirement(w http.ResponseWriter, project Project, id string, current User) {
	item, err := s.requirementByID(project.ID, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "需求不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if item.Status == "confirmed" {
		writeJSON(w, http.StatusOK, item)
		return
	}
	_, _ = s.db.Exec("UPDATE requirements SET status='confirmed',confirmed_by=?,confirmed_at=?,updated_at=? WHERE id=? AND project_id=?", current.Name, nowStamp(), nowStamp(), id, project.ID)
	s.setPipelineStage(project.ID, "confirmation")
	s.touchProject(project.ID)
	s.audit(current.Name, "requirement.confirm", project.ID, item.Title)
	updated, _ := s.requirementByID(project.ID, id)
	writeJSON(w, http.StatusOK, updated)
}

// ---------- 关联任务 ----------

func (s *Server) tasksRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	canEdit := s.canAccessTeam(current, project.TeamID) || current.Role == "admin"
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectTasks(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护任务")
			return
		}
		var input struct {
			Title         string `json:"title"`
			RequirementID string `json:"requirementId"`
			Assignee      string `json:"assignee"`
		}
		if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Title) == "" {
			return
		}
		if input.RequirementID != "" {
			if _, err := s.requirementByID(project.ID, input.RequirementID); err != nil {
				writeError(w, http.StatusBadRequest, "关联需求不存在")
				return
			}
		}
		id := fmt.Sprintf("task-%d", time.Now().UnixNano())
		_, err := s.db.Exec("INSERT INTO tasks(id,project_id,requirement_id,title,status,assignee,created_by,created_at) VALUES(?,?,?,?,'todo',?,?,?)",
			id, project.ID, input.RequirementID, strings.TrimSpace(input.Title), strings.TrimSpace(input.Assignee), current.Name, nowStamp())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.audit(current.Name, "task.create", project.ID, input.Title)
		items, _ := s.projectTasks(project.ID)
		writeJSON(w, http.StatusCreated, items)
	case len(rest) == 1 && (r.Method == http.MethodPatch || r.Method == http.MethodDelete):
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护任务")
			return
		}
		if r.Method == http.MethodDelete {
			_, _ = s.db.Exec("DELETE FROM tasks WHERE id=? AND project_id=?", rest[0], project.ID)
			s.audit(current.Name, "task.delete", project.ID, rest[0])
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var input struct {
			Title    string `json:"title"`
			Status   string `json:"status"`
			Assignee string `json:"assignee"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		status := input.Status
		if status != "todo" && status != "doing" && status != "done" {
			status = "todo"
		}
		_, _ = s.db.Exec("UPDATE tasks SET title=?,status=?,assignee=? WHERE id=? AND project_id=?",
			coalesce(strings.TrimSpace(input.Title), "任务"), status, strings.TrimSpace(input.Assignee), rest[0], project.ID)
		if status != "todo" {
			s.setPipelineStage(project.ID, "development")
		}
		s.audit(current.Name, "task.update", project.ID, rest[0])
		items, _ := s.projectTasks(project.ID)
		writeJSON(w, http.StatusOK, items)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

// ---------- 里程碑 ----------

func (s *Server) milestonesRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	canEdit := s.canAccessTeam(current, project.TeamID) || current.Role == "admin"
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectMilestones(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护里程碑")
			return
		}
		var input struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			DueDate     string `json:"dueDate"`
		}
		if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Title) == "" {
			return
		}
		id := fmt.Sprintf("ms-%d", time.Now().UnixNano())
		if _, err := s.db.Exec("INSERT INTO milestones(id,project_id,title,description,due_date,created_at) VALUES(?,?,?,?,?,?)",
			id, project.ID, strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), strings.TrimSpace(input.DueDate), nowStamp()); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.audit(current.Name, "milestone.create", project.ID, input.Title)
		items, _ := s.projectMilestones(project.ID)
		writeJSON(w, http.StatusCreated, items)
	case len(rest) == 1 && (r.Method == http.MethodPatch || r.Method == http.MethodDelete):
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护里程碑")
			return
		}
		if r.Method == http.MethodDelete {
			_, _ = s.db.Exec("DELETE FROM milestones WHERE id=? AND project_id=?", rest[0], project.ID)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var input struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			DueDate     string `json:"dueDate"`
			Done        bool   `json:"done"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		_, _ = s.db.Exec("UPDATE milestones SET title=?,description=?,due_date=?,done=? WHERE id=? AND project_id=?",
			coalesce(strings.TrimSpace(input.Title), "里程碑"), strings.TrimSpace(input.Description), strings.TrimSpace(input.DueDate), input.Done, rest[0], project.ID)
		items, _ := s.projectMilestones(project.ID)
		writeJSON(w, http.StatusOK, items)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

// ---------- 交付包与验收 ----------

func (s *Server) deliveriesRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectDeliveries(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !s.canAccessTeam(current, project.TeamID) && current.Role != "admin" {
			writeError(w, http.StatusForbidden, "只有团队成员可以生成交付包")
			return
		}
		s.createDelivery(w, r, project, current)
	case len(rest) == 1 && r.Method == http.MethodGet:
		item, err := s.deliveryByID(project.ID, rest[0])
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "交付包不存在")
			return
		}
		logs, _ := s.acceptanceLogs(rest[0], project.ID)
		writeJSON(w, http.StatusOK, map[string]any{"delivery": item, "logs": logs})
	case len(rest) == 2 && rest[1] == "accept" && r.Method == http.MethodPost:
		if !s.canUseDeliveryTools(current, project) {
			writeError(w, http.StatusForbidden, "你无权验收该项目")
			return
		}
		s.reviewDelivery(w, r, project, rest[0], current, "accepted")
	case len(rest) == 2 && rest[1] == "reject" && r.Method == http.MethodPost:
		if !s.canUseDeliveryTools(current, project) {
			writeError(w, http.StatusForbidden, "你无权验收该项目")
			return
		}
		s.reviewDelivery(w, r, project, rest[0], current, "rejected")
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) createDelivery(w http.ResponseWriter, r *http.Request, project Project, current User) {
	blocked, titles := s.hasBlockingFailures(project.ID)
	if blocked {
		writeError(w, http.StatusConflict, "存在未修复的失败测试，禁止标记为已交付："+strings.Join(titles, "、"))
		return
	}
	var input struct {
		MilestoneID string `json:"milestoneId"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Title) == "" {
		writeError(w, http.StatusBadRequest, "交付说明标题不能为空")
		return
	}
	if len([]rune(input.Title)) > 200 || len([]rune(input.Description)) > 20000 {
		writeError(w, http.StatusBadRequest, "交付说明超出长度限制")
		return
	}
	_ = s.ensureProjectRepository(project)
	files, err := s.repositoryFiles(project.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	snapshot := []DeliveryFile{}
	for _, file := range files {
		if file.Type == "file" {
			snapshot = append(snapshot, DeliveryFile{Path: file.Path, Content: file.Content})
		}
	}
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM deliveries WHERE project_id=?", project.ID).Scan(&count)
	version := fmt.Sprintf("v1.%d", count)
	if count == 0 {
		version = "v1.0"
	}
	encoded, _ := json.Marshal(snapshot)
	id := fmt.Sprintf("dl-%d", time.Now().UnixNano())
	_, err = s.db.Exec(`INSERT INTO deliveries(id,project_id,milestone_id,version,title,description,snapshot,status,delivered_by,delivered_at,created_at)
		VALUES(?,?,?,?,?,?,?,'delivered',?,?,?)`, id, project.ID, input.MilestoneID, version, strings.TrimSpace(input.Title), strings.TrimSpace(input.Description), string(encoded), current.Name, nowStamp(), nowStamp())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if input.MilestoneID != "" {
		_, _ = s.db.Exec("UPDATE milestones SET done=1 WHERE id=? AND project_id=?", input.MilestoneID, project.ID)
	}
	if s.hasRedeliveryHistory(project.ID) {
		s.setPipelineStage(project.ID, "redelivery")
	} else {
		s.setPipelineStage(project.ID, "delivery")
	}
	s.touchProject(project.ID)
	s.audit(current.Name, "delivery.create", project.ID, version)
	s.addNotification("交付包已生成", project.Title+" · "+version+" · "+input.Title, "status", false, project.ID)
	_ = s.sendProjectEvent("delivery_update", project, wecomCardInput{
		Title: "交付包已生成", Summary: strings.TrimSpace(input.Title),
		Emphasis: &wecomEmphasis{Title: version, Desc: "交付版本"},
		Fields:   []wecomField{{KeyName: "交付人", Value: current.Name}},
	}, fmt.Sprintf("## 交付说明\n%s", webhookEscape(strings.TrimSpace(input.Description))))
	item, _ := s.deliveryByID(project.ID, id)
	writeJSON(w, http.StatusCreated, item)
}

func (s *Server) reviewDelivery(w http.ResponseWriter, r *http.Request, project Project, id string, current User, action string) {
	item, err := s.deliveryByID(project.ID, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "交付包不存在")
		return
	}
	if item.Status != "delivered" && item.Status != "rejected" {
		writeError(w, http.StatusBadRequest, "该交付包不在待验收状态")
		return
	}
	var input struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	note := strings.TrimSpace(input.Note)
	if action == "rejected" && note == "" {
		writeError(w, http.StatusBadRequest, "驳回时必须填写验收意见")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE deliveries SET status=?,feedback=? WHERE id=? AND project_id=?", action, note, id, project.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec("INSERT INTO acceptance_logs(id,delivery_id,project_id,action,actor,note,created_at) VALUES(?,?,?,?,?,?,?)",
		fmt.Sprintf("al-%d", time.Now().UnixNano()), id, project.ID, action, current.Name, note, nowStamp()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if action == "accepted" {
		s.setPipelineStage(project.ID, "acceptance")
	} else {
		s.setPipelineStage(project.ID, "change")
	}
	s.touchProject(project.ID)
	label := map[string]string{"accepted": "验收通过", "rejected": "验收驳回"}[action]
	s.audit(current.Name, "delivery."+action, project.ID, item.Version)
	s.addNotification("交付"+label, project.Title+" · "+item.Version+" · "+current.Name, "status", false, project.ID)
	_ = s.sendProjectEvent("acceptance_update", project, wecomCardInput{
		Title: "客户" + label, Summary: item.Version,
		Emphasis: &wecomEmphasis{Title: label, Desc: item.Version},
		Fields:   []wecomField{{KeyName: "验收人", Value: current.Name}},
	}, fmt.Sprintf("## 验收意见\n%s", webhookEscape(coalesce(note, "无附加意见"))))
	updated, _ := s.deliveryByID(project.ID, id)
	writeJSON(w, http.StatusOK, updated)
}

// ---------- 需求变更单 ----------

func (s *Server) changeOrdersRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectChangeOrders(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !s.canUseDeliveryTools(current, project) {
			writeError(w, http.StatusForbidden, "你无权发起需求变更")
			return
		}
		var input struct {
			RequirementID  string `json:"requirementId"`
			Title          string `json:"title"`
			Reason         string `json:"reason"`
			Workload       string `json:"workload"`
			CostImpact     string `json:"costImpact"`
			ScheduleImpact string `json:"scheduleImpact"`
		}
		if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Title) == "" {
			return
		}
		if len([]rune(input.Title)) > 200 || len([]rune(input.Reason)) > 20000 || len([]rune(input.Workload)) > 100 || len([]rune(input.CostImpact)) > 100 || len([]rune(input.ScheduleImpact)) > 100 {
			writeError(w, http.StatusBadRequest, "变更单内容超出长度限制")
			return
		}
		id := fmt.Sprintf("co-%d", time.Now().UnixNano())
		_, err := s.db.Exec(`INSERT INTO change_orders(id,project_id,requirement_id,title,reason,workload,cost_impact,schedule_impact,status,proposed_by,created_at)
			VALUES(?,?,?,?,?,?,?,?,'pending',?,?)`, id, project.ID, input.RequirementID, strings.TrimSpace(input.Title), strings.TrimSpace(input.Reason),
			strings.TrimSpace(input.Workload), strings.TrimSpace(input.CostImpact), strings.TrimSpace(input.ScheduleImpact), current.Name, nowStamp())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.setPipelineStage(project.ID, "change")
		s.audit(current.Name, "change_order.create", project.ID, input.Title)
		s.addNotification("新的需求变更单", project.Title+" · "+input.Title, "status", false, project.ID)
		_ = s.sendProjectEvent("change_order", project, wecomCardInput{
			Title: "需求变更单", Summary: strings.TrimSpace(input.Title),
			Emphasis: &wecomEmphasis{Title: "待确认", Desc: "变更单"},
			Fields: []wecomField{
				{KeyName: "发起人", Value: current.Name},
				{KeyName: "工期影响", Value: coalesce(strings.TrimSpace(input.ScheduleImpact), "未评估")},
			},
		}, fmt.Sprintf("## 变更原因\n%s", webhookEscape(strings.TrimSpace(input.Reason))))
		items, _ := s.projectChangeOrders(project.ID)
		writeJSON(w, http.StatusCreated, items)
	case len(rest) == 1 && r.Method == http.MethodPost:
		if !s.canUseDeliveryTools(current, project) {
			writeError(w, http.StatusForbidden, "你无权确认需求变更")
			return
		}
		var input struct {
			Approve bool `json:"approve"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		var order ChangeOrder
		err := s.db.QueryRow(`SELECT id,project_id,requirement_id,title,reason,workload,cost_impact,schedule_impact,status,proposed_by,decided_by,decided_at,created_at
			FROM change_orders WHERE id=? AND project_id=?`, rest[0], project.ID).
			Scan(&order.ID, &order.ProjectID, &order.RequirementID, &order.Title, &order.Reason, &order.Workload, &order.CostImpact, &order.ScheduleImpact, &order.Status, &order.ProposedBy, &order.DecidedBy, &order.DecidedAt, &order.CreatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "变更单不存在")
			return
		}
		if order.Status != "pending" {
			writeError(w, http.StatusBadRequest, "变更单已处理")
			return
		}
		if order.ProposedBy == current.Name && !s.canManageProject(current, project) {
			writeError(w, http.StatusBadRequest, "变更单需要另一方确认后才能生效")
			return
		}
		status := "rejected"
		if input.Approve {
			status = "approved"
		}
		_, _ = s.db.Exec("UPDATE change_orders SET status=?,decided_by=?,decided_at=? WHERE id=? AND project_id=?", status, current.Name, nowStamp(), rest[0], project.ID)
		s.audit(current.Name, "change_order."+status, project.ID, order.Title)
		s.addNotification("需求变更单已"+map[string]string{"approved": "批准", "rejected": "驳回"}[status], project.Title+" · "+order.Title, "status", false, project.ID)
		items, _ := s.projectChangeOrders(project.ID)
		writeJSON(w, http.StatusOK, items)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

// ---------- 测试与验收证据 ----------

func (s *Server) testCasesRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	canEdit := s.canAccessTeam(current, project.TeamID) || current.Role == "admin"
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectTestCases(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 0 && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护测试用例")
			return
		}
		var input struct {
			RequirementID string `json:"requirementId"`
			Title         string `json:"title"`
			Steps         string `json:"steps"`
			Expected      string `json:"expected"`
		}
		if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Title) == "" {
			return
		}
		if len([]rune(input.Title)) > 200 || len([]rune(input.Steps)) > 20000 || len([]rune(input.Expected)) > 20000 {
			writeError(w, http.StatusBadRequest, "测试用例内容超出长度限制")
			return
		}
		id := fmt.Sprintf("tc-%d", time.Now().UnixNano())
		_, err := s.db.Exec("INSERT INTO test_cases(id,project_id,requirement_id,title,steps,expected,source,created_at) VALUES(?,?,?,?,?,?,'manual',?)",
			id, project.ID, input.RequirementID, strings.TrimSpace(input.Title), strings.TrimSpace(input.Steps), strings.TrimSpace(input.Expected), nowStamp())
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.audit(current.Name, "testcase.create", project.ID, input.Title)
		items, _ := s.projectTestCases(project.ID)
		writeJSON(w, http.StatusCreated, items)
	case len(rest) == 1 && r.Method == http.MethodDelete:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以维护测试用例")
			return
		}
		_, _ = s.db.Exec("DELETE FROM test_cases WHERE id=? AND project_id=?", rest[0], project.ID)
		_, _ = s.db.Exec("DELETE FROM test_results WHERE case_id=? AND project_id=?", rest[0], project.ID)
		w.WriteHeader(http.StatusNoContent)
	case len(rest) == 2 && rest[1] == "results" && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以记录测试结果")
			return
		}
		s.recordTestResult(w, r, project, rest[0], current)
	case len(rest) == 2 && rest[1] == "results" && r.Method == http.MethodGet:
		items, _ := s.testResults(rest[0], project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 2 && rest[1] == "fix" && r.Method == http.MethodPost:
		if !canEdit {
			writeError(w, http.StatusForbidden, "只有团队成员可以登记修复")
			return
		}
		s.fixTestFailure(w, project, rest[0], current)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) recordTestResult(w http.ResponseWriter, r *http.Request, project Project, caseID string, current User) {
	var status string
	_ = s.db.QueryRow("SELECT status FROM test_cases WHERE id=? AND project_id=?", caseID, project.ID).Scan(&status)
	if status == "" {
		writeError(w, http.StatusNotFound, "测试用例不存在")
		return
	}
	var input struct {
		Outcome       string `json:"outcome"`
		Note          string `json:"note"`
		Log           string `json:"log"`
		ScreenshotURL string `json:"screenshotUrl"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Outcome != "pass" && input.Outcome != "fail" {
		writeError(w, http.StatusBadRequest, "测试结果只能是 pass 或 fail")
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	input.Log = strings.TrimSpace(input.Log)
	input.ScreenshotURL = strings.TrimSpace(input.ScreenshotURL)
	if len([]rune(input.Note)) > 20000 || len([]rune(input.Log)) > 50000 {
		writeError(w, http.StatusBadRequest, "测试证据内容超出长度限制")
		return
	}
	if input.ScreenshotURL != "" && !validScreenshotURL(input.ScreenshotURL) {
		writeError(w, http.StatusBadRequest, "截图地址必须是 /uploads/ 路径或有效的 HTTP(S) 地址")
		return
	}
	var runNo int
	_ = s.db.QueryRow("SELECT COALESCE(MAX(run_no),0)+1 FROM test_results WHERE case_id=? AND project_id=?", caseID, project.ID).Scan(&runNo)
	id := fmt.Sprintf("tr-%d", time.Now().UnixNano())
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO test_results(id,case_id,project_id,run_no,outcome,note,log,screenshot_url,created_by,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, id, caseID, project.ID, runNo, input.Outcome, strings.TrimSpace(input.Note), strings.TrimSpace(input.Log), strings.TrimSpace(input.ScreenshotURL), current.Name, nowStamp()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	caseStatus := "pass"
	if input.Outcome == "fail" {
		caseStatus = "fail"
	}
	if _, err := tx.Exec("UPDATE test_cases SET status=? WHERE id=? AND project_id=?", caseStatus, caseID, project.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.setPipelineStage(project.ID, "testing")
	s.touchProject(project.ID)
	s.audit(current.Name, "test.result."+input.Outcome, project.ID, caseID)
	items, _ := s.testResults(caseID, project.ID)
	writeJSON(w, http.StatusCreated, items)
}

func (s *Server) fixTestFailure(w http.ResponseWriter, project Project, caseID string, current User) {
	var outcome string
	err := s.db.QueryRow(`SELECT r.outcome FROM test_results r WHERE r.case_id=? AND r.project_id=? ORDER BY r.rowid DESC LIMIT 1`, caseID, project.ID).Scan(&outcome)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "该用例还没有测试结果")
		return
	}
	if outcome != "fail" {
		writeError(w, http.StatusBadRequest, "只有失败的测试需要登记修复")
		return
	}
	now := nowStamp()
	_, _ = s.db.Exec("UPDATE test_results SET fixed_by=?,fixed_at=? WHERE case_id=? AND project_id=? AND fixed_at=''", current.Name, now, caseID, project.ID)
	_, _ = s.db.Exec("UPDATE test_cases SET status='fixed' WHERE id=? AND project_id=?", caseID, project.ID)
	s.audit(current.Name, "test.fix", project.ID, caseID)
	items, _ := s.testResults(caseID, project.ID)
	writeJSON(w, http.StatusOK, items)
}

// ---------- AI 审批 ----------

func (s *Server) approvalsRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		items, _ := s.projectApprovals(project.ID)
		writeJSON(w, http.StatusOK, items)
	case len(rest) == 1 && r.Method == http.MethodPost:
		if !s.canAccessTeam(current, project.TeamID) && current.Role != "admin" {
			writeError(w, http.StatusForbidden, "只有团队成员可以审批 AI 结果")
			return
		}
		s.decideApproval(w, r, project, rest[0], current)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) decideApproval(w http.ResponseWriter, r *http.Request, project Project, id string, current User) {
	approval, err := s.approvalByID(project.ID, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "审批单不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if approval.Status != "pending" {
		writeError(w, http.StatusBadRequest, "审批单已处理")
		return
	}
	var input struct {
		Approve bool   `json:"approve"`
		Note    string `json:"note"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	status := "rejected"
	if input.Approve {
		status = "approved"
		if err := s.applyApprovalPayload(project, approval, current); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	_, _ = s.db.Exec("UPDATE approvals SET status=?,note=?,decided_by=?,decided_at=? WHERE id=? AND project_id=?",
		status, strings.TrimSpace(input.Note), current.Name, nowStamp(), id, project.ID)
	s.audit(current.Name, "approval."+status, project.ID, approval.Kind)
	s.addNotification("AI 结果已"+map[string]string{"approved": "批准", "rejected": "驳回"}[status], project.Title+" · "+approval.Kind, "status", false, project.ID)
	items, _ := s.projectApprovals(project.ID)
	writeJSON(w, http.StatusOK, items)
}

// applyApprovalPayload 将审批通过的 AI 草稿落库：需求拆解 → 需求与任务；测试生成 → 测试用例。
func (s *Server) applyApprovalPayload(project Project, approval Approval, current User) error {
	var payload struct {
		Requirements []struct {
			Title              string `json:"title"`
			Body               string `json:"body"`
			AcceptanceCriteria string `json:"acceptanceCriteria"`
			Priority           string `json:"priority"`
		} `json:"requirements"`
		Tasks []struct {
			RequirementTitle string `json:"requirementTitle"`
			Title            string `json:"title"`
		} `json:"tasks"`
		Cases []struct {
			RequirementTitle string `json:"requirementTitle"`
			Title            string `json:"title"`
			Steps            string `json:"steps"`
			Expected         string `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(approval.Payload, &payload); err != nil {
		return fmt.Errorf("AI 草稿数据无效：%w", err)
	}
	now := nowStamp()
	return withTx(s.db, func(tx *sql.Tx) error {
		requirementIDs := map[string]string{}
		for _, item := range payload.Requirements {
			input := requirementInput{Title: item.Title, Body: item.Body, AcceptanceCriteria: item.AcceptanceCriteria, Priority: item.Priority}.normalize()
			if input.Title == "" {
				continue
			}
			id := fmt.Sprintf("req-%d", time.Now().UnixNano())
			if _, err := tx.Exec(`INSERT INTO requirements(id,project_id,title,body,acceptance_criteria,priority,status,source,version,created_by,created_at,updated_at)
				VALUES(?,?,?,?,?,?,'draft','ai',1,?,?,?)`, id, project.ID, input.Title, input.Body, input.AcceptanceCriteria, input.Priority, "AI 助手", now, now); err != nil {
				return err
			}
			requirementIDs[input.Title] = id
			if _, err := tx.Exec(`INSERT INTO requirement_versions(id,requirement_id,project_id,version,title,body,acceptance_criteria,change_summary,changed_by,created_at)
				VALUES(?,?,?,?,?,?,?,?,'AI 助手',?)`, fmt.Sprintf("id-%s-v1", id), id, project.ID, 1, input.Title, input.Body, input.AcceptanceCriteria, "AI 拆解草稿", now); err != nil {
				return err
			}
		}
		for _, task := range payload.Tasks {
			requirementID := requirementIDs[task.RequirementTitle]
			if strings.TrimSpace(task.Title) == "" {
				continue
			}
			if _, err := tx.Exec("INSERT INTO tasks(id,project_id,requirement_id,title,status,created_by,created_at) VALUES(?,?,?,?,'todo','AI 助手',?)",
				fmt.Sprintf("task-%d", time.Now().UnixNano()), project.ID, requirementID, strings.TrimSpace(task.Title), now); err != nil {
				return err
			}
		}
		for _, c := range payload.Cases {
			if strings.TrimSpace(c.Title) == "" {
				continue
			}
			if _, err := tx.Exec("INSERT INTO test_cases(id,project_id,requirement_id,title,steps,expected,source,created_at) VALUES(?,?,?,?,?,?,'ai',?)",
				fmt.Sprintf("tc-%d", time.Now().UnixNano()), project.ID, requirementIDs[c.RequirementTitle], strings.TrimSpace(c.Title), strings.TrimSpace(c.Steps), strings.TrimSpace(c.Expected), now); err != nil {
				return err
			}
		}
		return nil
	})
}

func withTx(db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- 客户 ----------

func (s *Server) clientsRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	if !s.canManageProject(current, project) {
		writeError(w, http.StatusForbidden, "仅管理员、项目创建者或团队负责人可以管理客户")
		return
	}
	switch {
	case len(rest) == 0 && r.Method == http.MethodPost:
		var input struct {
			Email string `json:"email"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		user, err := s.userByEmail(strings.ToLower(strings.TrimSpace(input.Email)))
		if err != nil {
			writeError(w, http.StatusBadRequest, "客户用户不存在")
			return
		}
		_, _ = s.db.Exec("INSERT OR IGNORE INTO project_clients(project_id,user_id) VALUES(?,?)", project.ID, user.ID)
		s.audit(current.Name, "client.add", project.ID, user.Name)
		ids := s.projectClientIDs(project.ID)
		writeJSON(w, http.StatusOK, ids)
	case len(rest) == 1 && r.Method == http.MethodDelete:
		_, _ = s.db.Exec("DELETE FROM project_clients WHERE project_id=? AND user_id=?", project.ID, rest[0])
		s.audit(current.Name, "client.remove", project.ID, rest[0])
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

// ---------- 阶段流转 ----------

func (s *Server) setPipeline(w http.ResponseWriter, r *http.Request, project Project) {
	current, _ := s.currentUser(r)
	if !s.canAccessTeam(current, project.TeamID) && current.Role != "admin" {
		writeError(w, http.StatusForbidden, "只有团队成员可以调整主流程阶段")
		return
	}
	var input struct {
		Stage string `json:"stage"`
	}
	if !decodeJSON(w, r, &input) || !validPipelineStage(input.Stage) {
		writeError(w, http.StatusBadRequest, "无效的主流程阶段")
		return
	}
	s.setPipelineStage(project.ID, input.Stage)
	s.audit(current.Name, "pipeline.set", project.ID, pipelineStageLabel(input.Stage))
	if input.Stage == "archived" {
		s.addNotification("项目已归档", project.Title, "status", false, project.ID)
		_ = s.sendProjectStatusWebhook(project, "已归档")
	}
	updated, _ := s.projectByID(project.ID)
	writeJSON(w, http.StatusOK, updated)
}

// ---------- AI 拆解 / 测试生成（草稿 + 审批） ----------

func (s *Server) deliveryAIRoute(w http.ResponseWriter, r *http.Request, project Project, rest []string) {
	current, _ := s.currentUser(r)
	if !s.canAccessTeam(current, project.TeamID) && current.Role != "admin" {
		writeError(w, http.StatusForbidden, "只有团队成员可以执行 AI 拆解")
		return
	}
	if !s.aiReady() {
		writeError(w, http.StatusBadRequest, "AI 尚未启用或配置不完整，请联系管理员")
		return
	}
	switch {
	case len(rest) == 1 && rest[0] == "breakdown" && r.Method == http.MethodPost:
		s.queueBreakdown(w, project, current)
	case len(rest) == 1 && rest[0] == "testcases" && r.Method == http.MethodPost:
		s.queueTestGeneration(w, project, current)
	default:
		writeError(w, http.StatusNotFound, "接口不存在")
	}
}

func (s *Server) aiApprovalRequired() bool {
	return s.setting("ai_approval_required") == "1"
}

func (s *Server) queueBreakdown(w http.ResponseWriter, project Project, current User) {
	jobID, err := s.queueAIJob(project.ID, "breakdown")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.runBreakdownJob(jobID, project.ID, current)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued", "jobId": jobID})
}

func (s *Server) queueTestGeneration(w http.ResponseWriter, project Project, current User) {
	jobID, err := s.queueAIJob(project.ID, "testgen")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	go s.runTestGenJob(jobID, project.ID, current)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued", "jobId": jobID})
}
