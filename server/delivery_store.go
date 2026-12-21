package main

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"time"
)

func nowStamp() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func (s *Server) touchProject(projectID string) {
	_, _ = s.db.Exec("UPDATE projects SET updated_at=? WHERE id=?", "刚刚", projectID)
}

func (s *Server) requirementByID(projectID, id string) (Requirement, error) {
	var item Requirement
	var deleted int
	err := s.db.QueryRow(`SELECT id,project_id,title,body,acceptance_criteria,priority,status,source,version,created_by,confirmed_by,confirmed_at,created_at,updated_at,deleted
		FROM requirements WHERE id=? AND project_id=?`, id, projectID).
		Scan(&item.ID, &item.ProjectID, &item.Title, &item.Body, &item.AcceptanceCriteria, &item.Priority, &item.Status, &item.Source, &item.Version,
			&item.CreatedBy, &item.ConfirmedBy, &item.ConfirmedAt, &item.CreatedAt, &item.UpdatedAt, &deleted)
	if deleted == 1 && err == nil {
		return item, sql.ErrNoRows
	}
	return item, err
}

func (s *Server) projectRequirements(projectID string) ([]Requirement, error) {
	rows, err := s.db.Query(`SELECT id,project_id,title,body,acceptance_criteria,priority,status,source,version,created_by,confirmed_by,confirmed_at,created_at,updated_at
		FROM requirements WHERE project_id=? AND deleted=0 ORDER BY sort, rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Requirement{}
	for rows.Next() {
		var item Requirement
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Title, &item.Body, &item.AcceptanceCriteria, &item.Priority, &item.Status, &item.Source, &item.Version,
			&item.CreatedBy, &item.ConfirmedBy, &item.ConfirmedAt, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) requirementVersions(requirementID, projectID string) ([]RequirementVersion, error) {
	rows, err := s.db.Query(`SELECT id,requirement_id,project_id,version,title,body,acceptance_criteria,change_summary,changed_by,created_at
		FROM requirement_versions WHERE requirement_id=? AND project_id=? ORDER BY version DESC`, requirementID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RequirementVersion{}
	for rows.Next() {
		var item RequirementVersion
		if err := rows.Scan(&item.ID, &item.RequirementID, &item.ProjectID, &item.Version, &item.Title, &item.Body, &item.AcceptanceCriteria, &item.ChangeSummary, &item.ChangedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) recordRequirementVersion(item Requirement, summary, actor string) error {
	_, err := s.db.Exec(`INSERT INTO requirement_versions(id,requirement_id,project_id,version,title,body,acceptance_criteria,change_summary,changed_by,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		"id-"+item.ID+"-v"+strconv.Itoa(item.Version), item.ID, item.ProjectID, item.Version, item.Title, item.Body, item.AcceptanceCriteria, summary, actor, nowStamp())
	return err
}

func (s *Server) projectTasks(projectID string) ([]ProjectTask, error) {
	rows, err := s.db.Query(`SELECT id,project_id,requirement_id,title,status,assignee,created_by,created_at FROM tasks WHERE project_id=? ORDER BY sort, rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ProjectTask{}
	for rows.Next() {
		var item ProjectTask
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.RequirementID, &item.Title, &item.Status, &item.Assignee, &item.CreatedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectMilestones(projectID string) ([]Milestone, error) {
	rows, err := s.db.Query(`SELECT id,project_id,title,description,due_date,done,sort,created_at FROM milestones WHERE project_id=? ORDER BY sort, rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Milestone{}
	today := time.Now().Format("2006-01-02")
	for rows.Next() {
		var item Milestone
		var done int
		var sort int
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Title, &item.Description, &item.DueDate, &done, &sort, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Done = done == 1
		item.Overdue = !item.Done && item.DueDate != "" && item.DueDate < today
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectDeliveries(projectID string) ([]Delivery, error) {
	rows, err := s.db.Query(`SELECT id,project_id,milestone_id,version,title,description,snapshot,status,delivered_by,delivered_at,feedback,created_at
		FROM deliveries WHERE project_id=? ORDER BY rowid DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDeliveries(rows)
}

// pendingDeliveriesForUser 供客户验收工作台读取：交付中或已驳回的交付包。
func (s *Server) pendingDeliveriesForUser(userID string) ([]Delivery, error) {
	rows, err := s.db.Query(`SELECT d.id,d.project_id,d.milestone_id,d.version,d.title,d.description,d.snapshot,d.status,d.delivered_by,d.delivered_at,d.feedback,d.created_at
		FROM deliveries d JOIN project_clients pc ON pc.project_id=d.project_id
		WHERE pc.user_id=? AND d.status IN ('delivered','rejected') ORDER BY d.rowid DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDeliveries(rows)
}

func scanDeliveries(rows *sql.Rows) ([]Delivery, error) {
	items := []Delivery{}
	for rows.Next() {
		var item Delivery
		var snapshot string
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.MilestoneID, &item.Version, &item.Title, &item.Description, &snapshot, &item.Status, &item.DeliveredBy, &item.DeliveredAt, &item.Feedback, &item.CreatedAt); err != nil {
			return nil, err
		}
		item.Snapshot = []DeliveryFile{}
		if snapshot != "" {
			_ = json.Unmarshal([]byte(snapshot), &item.Snapshot)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) deliveryByID(projectID, id string) (Delivery, error) {
	var item Delivery
	var snapshot string
	err := s.db.QueryRow(`SELECT id,project_id,milestone_id,version,title,description,snapshot,status,delivered_by,delivered_at,feedback,created_at
		FROM deliveries WHERE id=? AND project_id=?`, id, projectID).
		Scan(&item.ID, &item.ProjectID, &item.MilestoneID, &item.Version, &item.Title, &item.Description, &snapshot, &item.Status, &item.DeliveredBy, &item.DeliveredAt, &item.Feedback, &item.CreatedAt)
	item.Snapshot = []DeliveryFile{}
	if snapshot != "" {
		_ = json.Unmarshal([]byte(snapshot), &item.Snapshot)
	}
	return item, err
}

func (s *Server) acceptanceLogs(deliveryID, projectID string) ([]AcceptanceLog, error) {
	rows, err := s.db.Query(`SELECT id,delivery_id,project_id,action,actor,note,created_at FROM acceptance_logs WHERE delivery_id=? AND project_id=? ORDER BY rowid`, deliveryID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AcceptanceLog{}
	for rows.Next() {
		var item AcceptanceLog
		if err := rows.Scan(&item.ID, &item.DeliveryID, &item.ProjectID, &item.Action, &item.Actor, &item.Note, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectChangeOrders(projectID string) ([]ChangeOrder, error) {
	rows, err := s.db.Query(`SELECT id,project_id,requirement_id,title,reason,workload,cost_impact,schedule_impact,status,proposed_by,decided_by,decided_at,created_at
		FROM change_orders WHERE project_id=? ORDER BY rowid DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ChangeOrder{}
	for rows.Next() {
		var item ChangeOrder
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.RequirementID, &item.Title, &item.Reason, &item.Workload, &item.CostImpact, &item.ScheduleImpact, &item.Status, &item.ProposedBy, &item.DecidedBy, &item.DecidedAt, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectTestCases(projectID string) ([]TestCase, error) {
	rows, err := s.db.Query(`SELECT id,project_id,requirement_id,title,steps,expected,source,status,created_at FROM test_cases WHERE project_id=? ORDER BY sort, rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []TestCase{}
	for rows.Next() {
		var item TestCase
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.RequirementID, &item.Title, &item.Steps, &item.Expected, &item.Source, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) testResults(caseID, projectID string) ([]TestResult, error) {
	rows, err := s.db.Query(`SELECT id,case_id,project_id,run_no,outcome,note,log,screenshot_url,fixed_by,fixed_at,created_by,created_at
		FROM test_results WHERE case_id=? AND project_id=? ORDER BY rowid DESC`, caseID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []TestResult{}
	for rows.Next() {
		var item TestResult
		if err := rows.Scan(&item.ID, &item.CaseID, &item.ProjectID, &item.RunNo, &item.Outcome, &item.Note, &item.Log, &item.ScreenshotURL, &item.FixedBy, &item.FixedAt, &item.CreatedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// hasBlockingFailures 报告项目中是否存在未修复的失败测试，用于交付门禁。
func (s *Server) hasBlockingFailures(projectID string) (bool, []string) {
	rows, err := s.db.Query(`SELECT DISTINCT c.title FROM test_cases c
		JOIN test_results r ON r.case_id=c.id AND r.project_id=c.project_id
		WHERE c.project_id=? AND r.outcome='fail' AND r.fixed_at=''`, projectID)
	if err != nil {
		return false, nil
	}
	defer rows.Close()
	titles := []string{}
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return false, nil
		}
		titles = append(titles, title)
	}
	return len(titles) > 0, titles
}

func (s *Server) projectApprovals(projectID string) ([]Approval, error) {
	rows, err := s.db.Query(`SELECT id,project_id,kind,payload,status,note,requested_by,decided_by,created_at,decided_at
		FROM approvals WHERE project_id=? ORDER BY rowid DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Approval{}
	for rows.Next() {
		var item Approval
		var payload string
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Kind, &payload, &item.Status, &item.Note, &item.RequestedBy, &item.DecidedBy, &item.CreatedAt, &item.DecidedAt); err != nil {
			return nil, err
		}
		item.Payload = json.RawMessage(payload)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) approvalByID(projectID, id string) (Approval, error) {
	var item Approval
	var payload string
	err := s.db.QueryRow(`SELECT id,project_id,kind,payload,status,note,requested_by,decided_by,created_at,decided_at
		FROM approvals WHERE id=? AND project_id=?`, id, projectID).
		Scan(&item.ID, &item.ProjectID, &item.Kind, &payload, &item.Status, &item.Note, &item.RequestedBy, &item.DecidedBy, &item.CreatedAt, &item.DecidedAt)
	item.Payload = json.RawMessage(payload)
	return item, err
}

func (s *Server) isProjectClient(userID, projectID string) bool {
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM project_clients WHERE project_id=? AND user_id=?", projectID, userID).Scan(&count)
	return count > 0
}

func (s *Server) projectClientIDs(projectID string) []string {
	rows, err := s.db.Query("SELECT user_id FROM project_clients WHERE project_id=?", projectID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}
