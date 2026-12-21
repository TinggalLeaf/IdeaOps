package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

func openStore(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *Server) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, email TEXT UNIQUE NOT NULL,
  role TEXT NOT NULL DEFAULT 'member', initials TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1,
  last_seen TEXT NOT NULL, password_hash TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS teams (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
  owner_id TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS team_members (
  team_id TEXT NOT NULL, user_id TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'member',
  joined_at TEXT NOT NULL, PRIMARY KEY(team_id, user_id)
);
CREATE TABLE IF NOT EXISTS projects (
  id TEXT PRIMARY KEY, title TEXT NOT NULL, summary TEXT NOT NULL, description TEXT NOT NULL,
  status TEXT NOT NULL, tags TEXT NOT NULL DEFAULT '', owner TEXT NOT NULL, owner_initials TEXT NOT NULL,
  updated_at TEXT NOT NULL, ai_score INTEGER NOT NULL DEFAULT 0, ai_label TEXT NOT NULL DEFAULT '待分析'
);
CREATE TABLE IF NOT EXISTS project_members (project_id TEXT NOT NULL, user_name TEXT NOT NULL, PRIMARY KEY(project_id, user_name));
CREATE TABLE IF NOT EXISTS comments (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, author TEXT NOT NULL, initials TEXT NOT NULL, body TEXT NOT NULL, created_at TEXT NOT NULL, is_ai INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS comment_history (
  id TEXT PRIMARY KEY, comment_id TEXT NOT NULL, project_id TEXT NOT NULL,
  body TEXT NOT NULL, edited_at TEXT NOT NULL, edited_by TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS document_versions (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, label TEXT NOT NULL, created_at TEXT NOT NULL, author TEXT NOT NULL, content TEXT NOT NULL, change_summary TEXT NOT NULL, source_comment_count INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS design_versions (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, label TEXT NOT NULL, created_at TEXT NOT NULL,
  author TEXT NOT NULL, content TEXT NOT NULL, change_summary TEXT NOT NULL, source_comment_count INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS requirements (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, title TEXT NOT NULL,
  body TEXT NOT NULL DEFAULT '', acceptance_criteria TEXT NOT NULL DEFAULT '',
  priority TEXT NOT NULL DEFAULT 'P1', status TEXT NOT NULL DEFAULT 'draft', source TEXT NOT NULL DEFAULT 'manual',
  version INTEGER NOT NULL DEFAULT 1, sort INTEGER NOT NULL DEFAULT 0,
  created_by TEXT NOT NULL DEFAULT '', confirmed_by TEXT NOT NULL DEFAULT '', confirmed_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL, deleted INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS requirement_versions (
  id TEXT PRIMARY KEY, requirement_id TEXT NOT NULL, project_id TEXT NOT NULL,
  version INTEGER NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL, acceptance_criteria TEXT NOT NULL DEFAULT '',
  change_summary TEXT NOT NULL DEFAULT '', changed_by TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, requirement_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'todo', assignee TEXT NOT NULL DEFAULT '',
  sort INTEGER NOT NULL DEFAULT 0, created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS milestones (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '', due_date TEXT NOT NULL DEFAULT '',
  done INTEGER NOT NULL DEFAULT 0, sort INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS deliveries (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, milestone_id TEXT NOT NULL DEFAULT '',
  version TEXT NOT NULL, title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
  snapshot TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'draft',
  delivered_by TEXT NOT NULL DEFAULT '', delivered_at TEXT NOT NULL DEFAULT '',
  feedback TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS acceptance_logs (
  id TEXT PRIMARY KEY, delivery_id TEXT NOT NULL, project_id TEXT NOT NULL,
  action TEXT NOT NULL, actor TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS change_orders (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, requirement_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '', workload TEXT NOT NULL DEFAULT '',
  cost_impact TEXT NOT NULL DEFAULT '', schedule_impact TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'pending', proposed_by TEXT NOT NULL DEFAULT '',
  decided_by TEXT NOT NULL DEFAULT '', decided_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS test_cases (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, requirement_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL, steps TEXT NOT NULL DEFAULT '', expected TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT 'manual', status TEXT NOT NULL DEFAULT 'untested',
  sort INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS test_results (
  id TEXT PRIMARY KEY, case_id TEXT NOT NULL, project_id TEXT NOT NULL,
  run_no INTEGER NOT NULL DEFAULT 1, outcome TEXT NOT NULL, note TEXT NOT NULL DEFAULT '',
  log TEXT NOT NULL DEFAULT '', screenshot_url TEXT NOT NULL DEFAULT '',
  fixed_by TEXT NOT NULL DEFAULT '', fixed_at TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS approvals (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, kind TEXT NOT NULL,
  payload TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'pending', note TEXT NOT NULL DEFAULT '',
  requested_by TEXT NOT NULL DEFAULT 'AI 助手', decided_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, decided_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS project_clients (
  project_id TEXT NOT NULL, user_id TEXT NOT NULL, PRIMARY KEY(project_id, user_id)
);
CREATE TABLE IF NOT EXISTS project_files (
  project_id TEXT NOT NULL, path TEXT NOT NULL, type TEXT NOT NULL,
  content TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL, updated_by TEXT NOT NULL,
  PRIMARY KEY(project_id, path)
);
CREATE TABLE IF NOT EXISTS notifications (id TEXT PRIMARY KEY, title TEXT NOT NULL, detail TEXT NOT NULL, time TEXT NOT NULL, read INTEGER NOT NULL DEFAULT 0, type TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_logs (id TEXT PRIMARY KEY, actor TEXT NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL, detail TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS ai_jobs (
  id TEXT PRIMARY KEY, project_id TEXT NOT NULL, kind TEXT NOT NULL, status TEXT NOT NULL,
  error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, completed_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_ai_jobs_project ON ai_jobs(project_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_comments_project ON comments(project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_documents_project ON document_versions(project_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_project_files_project ON project_files(project_id, path);
`)
	if err != nil {
		return err
	}
	if err := ensureColumn(s.db, "users", "password_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "projects", "owner_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "projects", "team_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	for column, definition := range map[string]string{
		"author_id": "TEXT NOT NULL DEFAULT ''", "updated_at": "TEXT NOT NULL DEFAULT ''",
		"deleted_at": "TEXT NOT NULL DEFAULT ''", "deleted_by": "TEXT NOT NULL DEFAULT ''",
	} {
		if err := ensureColumn(s.db, "comments", column, definition); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_comment_history_comment ON comment_history(comment_id, edited_at)"); err != nil {
		return err
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_projects_team ON projects(team_id)"); err != nil {
		return err
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_team_members_user ON team_members(user_id, team_id)"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "document_versions", "source_comment_count", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	// 既有数据默认视为已进入正式开发；新项目由 createProject 显式写入 design。
	if err := ensureColumn(s.db, "projects", "phase", "TEXT NOT NULL DEFAULT 'development'"); err != nil {
		return err
	}
	if _, err := s.db.Exec("UPDATE projects SET phase='development' WHERE phase NOT IN ('design','development')"); err != nil {
		return err
	}
	if _, err := s.db.Exec("CREATE INDEX IF NOT EXISTS idx_design_versions_project ON design_versions(project_id, created_at DESC)"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "projects", "delivery_stage", "TEXT NOT NULL DEFAULT 'intake'"); err != nil {
		return err
	}
	for _, index := range []string{
		"CREATE INDEX IF NOT EXISTS idx_requirements_project ON requirements(project_id, deleted)",
		"CREATE INDEX IF NOT EXISTS idx_requirement_versions_req ON requirement_versions(requirement_id, version)",
		"CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id)",
		"CREATE INDEX IF NOT EXISTS idx_milestones_project ON milestones(project_id)",
		"CREATE INDEX IF NOT EXISTS idx_deliveries_project ON deliveries(project_id, created_at DESC)",
		"CREATE INDEX IF NOT EXISTS idx_acceptance_logs_delivery ON acceptance_logs(delivery_id)",
		"CREATE INDEX IF NOT EXISTS idx_change_orders_project ON change_orders(project_id)",
		"CREATE INDEX IF NOT EXISTS idx_test_cases_project ON test_cases(project_id)",
		"CREATE INDEX IF NOT EXISTS idx_test_results_case ON test_results(case_id, created_at DESC)",
		"CREATE INDEX IF NOT EXISTS idx_approvals_project ON approvals(project_id, status)",
	} {
		if _, err := s.db.Exec(index); err != nil {
			return err
		}
	}
	if err := ensureColumn(s.db, "notifications", "user_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "notifications", "project_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if _, err := s.db.Exec("UPDATE notifications SET user_id=COALESCE((SELECT id FROM users WHERE role='admin' ORDER BY rowid LIMIT 1),'') WHERE user_id=''"); err != nil {
		return err
	}
	if err := s.removeLegacySeedData(); err != nil {
		return err
	}
	if err := s.ensureDefaultSettings(); err != nil {
		return err
	}
	if err := s.upgradeDefaultPrompts(); err != nil {
		return err
	}
	if err := s.ensureInitialAdmin(); err != nil {
		return err
	}
	return s.migrateProjectsToTeams()
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, kind string
		var notNull, primary int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &kind, &notNull, &defaultValue, &primary); err != nil {
			return err
		}
		if name == column {
			return rows.Err()
		}
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

func (s *Server) removeLegacySeedData() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"comments", "document_versions", "project_members"} {
		if _, err := tx.Exec("DELETE FROM " + table + " WHERE project_id IN ('p-1','p-2','p-3')"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM projects WHERE id IN ('p-1','p-2','p-3')"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM notifications WHERE id IN ('n-1','n-2')"); err != nil {
		return err
	}
	_, err = tx.Exec("DELETE FROM users WHERE email IN ('linmo@ideaops.local','zhouning@ideaops.local','chensiyuan@ideaops.local')")
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Server) ensureInitialAdmin() error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	email := strings.ToLower(strings.TrimSpace(os.Getenv("IDEAOPS_ADMIN_EMAIL")))
	password := os.Getenv("IDEAOPS_ADMIN_PASSWORD")
	if email == "" || password == "" {
		return fmt.Errorf("首次启动需要设置 IDEAOPS_ADMIN_EMAIL 和 IDEAOPS_ADMIN_PASSWORD")
	}
	if !strings.Contains(email, "@") || len([]byte(password)) < 8 || len([]byte(password)) > 72 {
		return fmt.Errorf("初始管理员邮箱无效，密码需为 8–72 字节")
	}
	name := strings.TrimSpace(envOr("IDEAOPS_ADMIN_NAME", "管理员"))
	if name == "" {
		name = "管理员"
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	initials := string([]rune(name)[0])
	_, err = s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", fmt.Sprintf("u-%d", time.Now().UnixNano()), name, email, "admin", initials, true, "尚未登录", hash)
	return err
}

func (s *Server) ensureDefaultSettings() error {
	interval := 24 * 60
	if configured, err := time.ParseDuration(envOr("DOC_JOB_INTERVAL", "24h")); err == nil && configured > 0 {
		interval = max(1, int(configured.Minutes()))
	}
	aiEnabled := os.Getenv("AI_API_URL") != "" && os.Getenv("AI_API_KEY") != ""
	values := map[string]string{
		"workspace_name":              envOr("IDEAOPS_WORKSPACE_NAME", "IdeaOps"),
		"workspace_description":       envOr("IDEAOPS_WORKSPACE_DESCRIPTION", "项目孵化与协作工作区"),
		"allow_member_project_create": envOr("ALLOW_MEMBER_PROJECT_CREATE", "1"),
		"captcha_enabled":             "1",
		"captcha_length":              "4",
		"captcha_width":               "240",
		"captcha_height":              "80",
		"captcha_noise":               "30",
		"captcha_lines":               "14",
		"document_interval_minutes":   strconv.Itoa(interval),
		"upload_max_mb":               envOr("UPLOAD_MAX_MB", "10"),
		"session_hours":               envOr("IDEAOPS_SESSION_HOURS", "24"),
		"webhook_url":                 "",
		"webhook_app_url":             envOr("IDEAOPS_PUBLIC_URL", ""),
		"webhook_enabled":             "1",
		"webhook_events":              "new_idea,document_update,status_change,design_update,project_graduate,project_delete,delivery_update,acceptance_update,change_order,approval_pending",
		"ai_enabled":                  boolString(aiEnabled),
		"ai_base_url":                 os.Getenv("AI_API_URL"),
		"ai_api_key":                  os.Getenv("AI_API_KEY"),
		"ai_model":                    envOr("AI_MODEL", "gpt-4o-mini"),
		"ai_temperature":              envOr("AI_TEMPERATURE", "0.3"),
		"ai_max_tokens":               envOr("AI_MAX_TOKENS", "4096"),
		"ai_timeout_seconds":          envOr("AI_TIMEOUT_SECONDS", "60"),
		"ai_system_prompt":            defaultSystemPrompt,
		"ai_analysis_prompt":          defaultAnalysisPrompt,
		"ai_document_prompt":          defaultDocumentPrompt,
		"ai_design_document_prompt":   defaultDesignDocumentPrompt,
		"ai_breakdown_prompt":         breakdownPrompt,
		"ai_testgen_prompt":           testGenPrompt,
		"ai_approval_required":        "0",
		"ai_auto_analyze":             envOr("AI_AUTO_ANALYZE", "0"),
		"ai_auto_document":            envOr("AI_AUTO_DOCUMENT", "0"),
		"ai_comment_reply":            envOr("AI_COMMENT_REPLY", "1"),
		"ai_search_enabled":           envOr("ANYSEARCH_ENABLED", "1"),
		"anysearch_api_key":           os.Getenv("ANYSEARCH_API_KEY"),
	}
	for key, value := range values {
		if _, err := s.db.Exec("INSERT OR IGNORE INTO settings(key,value) VALUES(?,?)", key, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) upgradeDefaultPrompts() error {
	upgrades := []struct {
		key     string
		legacy  string
		current string
	}{
		{"ai_analysis_prompt", legacyAnalysisPrompt, defaultAnalysisPrompt},
		{"ai_document_prompt", legacyDocumentPrompt, defaultDocumentPrompt},
		{"ai_system_prompt", legacySystemPrompt, defaultSystemPrompt},
	}
	for _, upgrade := range upgrades {
		if _, err := s.db.Exec("UPDATE settings SET value=? WHERE key=? AND value=?", upgrade.current, upgrade.key, upgrade.legacy); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) userByID(id string) (User, error) {
	var user User
	err := s.db.QueryRow("SELECT id,name,email,role,initials,active,last_seen,password_hash FROM users WHERE id=?", id).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Initials, &user.Active, &user.LastSeen, &user.PasswordHash)
	return user, err
}

func (s *Server) userByEmail(email string) (User, error) {
	var user User
	err := s.db.QueryRow("SELECT id,name,email,role,initials,active,last_seen,password_hash FROM users WHERE email=?", email).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Initials, &user.Active, &user.LastSeen, &user.PasswordHash)
	return user, err
}

const projectSelect = `SELECT p.id,p.team_id,COALESCE(t.name,''),p.title,p.summary,p.description,p.status,p.phase,p.delivery_stage,p.tags,p.owner,p.owner_id,p.owner_initials,p.updated_at,p.ai_score,p.ai_label FROM projects p LEFT JOIN teams t ON t.id=p.team_id`

func (s *Server) projects() ([]Project, error) {
	return s.projectsQuery(projectSelect + " ORDER BY p.rowid DESC")
}

func (s *Server) projectsForUser(user User) ([]Project, error) {
	if user.Role == "admin" {
		items, err := s.projects()
		if err != nil {
			return nil, err
		}
		for index := range items {
			items[index].Comments, _ = s.projectCommentsIncludingDeleted(items[index].ID)
		}
		return items, nil
	}
	return s.projectsQuery(projectSelect+" WHERE EXISTS(SELECT 1 FROM team_members tm JOIN teams t2 ON t2.id=tm.team_id WHERE tm.team_id=p.team_id AND tm.user_id=? AND t2.active=1) ORDER BY p.rowid DESC", user.ID)
}

func (s *Server) projectsQuery(query string, args ...any) ([]Project, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	result := []Project{}
	for rows.Next() {
		var p Project
		var tags string
		if err := rows.Scan(&p.ID, &p.TeamID, &p.TeamName, &p.Title, &p.Summary, &p.Description, &p.Status, &p.Phase, &p.DeliveryStage, &tags, &p.Owner, &p.OwnerID, &p.OwnerInitials, &p.UpdatedAt, &p.AIScore, &p.AILabel); err != nil {
			rows.Close()
			return nil, err
		}
		p.Tags = splitCSV(tags)
		result = append(result, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for index := range result {
		result[index].Members, _ = s.projectMembers(result[index].ID)
		result[index].Comments, _ = s.projectComments(result[index].ID)
		result[index].DocumentVersions, _ = s.projectDocuments(result[index].ID)
		result[index].DesignVersions, _ = s.projectDesignDocuments(result[index].ID)
		result[index].DocumentIntervalMinutes = s.configuredDocumentInterval("project:" + result[index].ID + ":document_interval_minutes")
	}
	return result, nil
}

func (s *Server) projectByID(id string) (Project, error) {
	var p Project
	var tags string
	err := s.db.QueryRow(projectSelect+" WHERE p.id=?", id).Scan(&p.ID, &p.TeamID, &p.TeamName, &p.Title, &p.Summary, &p.Description, &p.Status, &p.Phase, &p.DeliveryStage, &tags, &p.Owner, &p.OwnerID, &p.OwnerInitials, &p.UpdatedAt, &p.AIScore, &p.AILabel)
	if err != nil {
		return p, err
	}
	p.Tags = splitCSV(tags)
	p.Members, _ = s.projectMembers(id)
	p.Comments, _ = s.projectComments(id)
	p.DocumentVersions, _ = s.projectDocuments(id)
	p.DesignVersions, _ = s.projectDesignDocuments(id)
	p.DocumentIntervalMinutes = s.configuredDocumentInterval("project:" + id + ":document_interval_minutes")
	return p, nil
}

func (s *Server) projectMembers(id string) ([]string, error) {
	rows, err := s.db.Query("SELECT user_name FROM project_members WHERE project_id=?", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, rows.Err()
}

func (s *Server) projectComments(id string) ([]Comment, error) {
	return s.projectCommentsQuery(id, false)
}

func (s *Server) projectCommentsIncludingDeleted(id string) ([]Comment, error) {
	return s.projectCommentsQuery(id, true)
}

func (s *Server) projectCommentsQuery(id string, includeDeleted bool) ([]Comment, error) {
	query := "SELECT id,author,author_id,initials,body,created_at,updated_at,deleted_at,deleted_by,is_ai FROM comments WHERE project_id=?"
	if !includeDeleted {
		query += " AND deleted_at=''"
	}
	query += " ORDER BY rowid"
	rows, err := s.db.Query(query, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Comment{}
	for rows.Next() {
		var item Comment
		var ai bool
		if err := rows.Scan(&item.ID, &item.Author, &item.AuthorID, &item.Initials, &item.Body, &item.CreatedAt, &item.UpdatedAt, &item.DeletedAt, &item.DeletedBy, &ai); err != nil {
			return nil, err
		}
		item.IsAI = ai
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectDocuments(id string) ([]DocumentVersion, error) {
	rows, err := s.db.Query("SELECT id,label,created_at,author,content,change_summary FROM document_versions WHERE project_id=? ORDER BY rowid DESC", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []DocumentVersion{}
	for rows.Next() {
		var item DocumentVersion
		if err := rows.Scan(&item.ID, &item.Label, &item.CreatedAt, &item.Author, &item.Content, &item.ChangeSummary); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) projectDesignDocuments(id string) ([]DocumentVersion, error) {
	rows, err := s.db.Query("SELECT id,label,created_at,author,content,change_summary FROM design_versions WHERE project_id=? ORDER BY rowid DESC", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []DocumentVersion{}
	for rows.Next() {
		var item DocumentVersion
		if err := rows.Scan(&item.ID, &item.Label, &item.CreatedAt, &item.Author, &item.Content, &item.ChangeSummary); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) users() ([]User, error) {
	rows, err := s.db.Query("SELECT id,name,email,role,initials,active,last_seen,password_hash FROM users ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Initials, &user.Active, &user.LastSeen, &user.PasswordHash); err != nil {
			return nil, err
		}
		items = append(items, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for index := range items {
		teamRows, err := s.db.Query("SELECT t.id,t.name FROM teams t JOIN team_members tm ON tm.team_id=t.id WHERE tm.user_id=? AND t.active=1 ORDER BY t.rowid", items[index].ID)
		if err != nil {
			return nil, err
		}
		items[index].TeamNames = []string{}
		items[index].TeamIDs = []string{}
		for teamRows.Next() {
			var id, name string
			if err := teamRows.Scan(&id, &name); err != nil {
				teamRows.Close()
				return nil, err
			}
			items[index].TeamNames = append(items[index].TeamNames, name)
			items[index].TeamIDs = append(items[index].TeamIDs, id)
		}
		teamRows.Close()
	}
	return items, nil
}

func (s *Server) notifications(userID string) ([]Notification, error) {
	rows, err := s.db.Query("SELECT id,project_id,title,detail,time,read,type FROM notifications WHERE user_id=? ORDER BY rowid DESC LIMIT 100", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Title, &item.Detail, &item.Time, &item.Read, &item.Type); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) logs(limit int) ([]AuditLog, error) {
	rows, err := s.db.Query("SELECT id,actor,action,target,detail,created_at FROM audit_logs ORDER BY rowid DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AuditLog{}
	for rows.Next() {
		var item AuditLog
		if err := rows.Scan(&item.ID, &item.Actor, &item.Action, &item.Target, &item.Detail, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) aiJobs(limit int) ([]AIJob, error) {
	return s.aiJobsQuery("SELECT j.id,j.project_id,p.title,j.kind,j.status,j.error,j.created_at,j.completed_at FROM ai_jobs j LEFT JOIN projects p ON p.id=j.project_id ORDER BY j.rowid DESC LIMIT ?", limit)
}

func (s *Server) aiJobsForUser(user User, limit int) ([]AIJob, error) {
	if user.Role == "admin" {
		return s.aiJobs(limit)
	}
	return s.aiJobsQuery("SELECT j.id,j.project_id,p.title,j.kind,j.status,j.error,j.created_at,j.completed_at FROM ai_jobs j JOIN projects p ON p.id=j.project_id WHERE EXISTS(SELECT 1 FROM team_members tm WHERE tm.team_id=p.team_id AND tm.user_id=?) ORDER BY j.rowid DESC LIMIT ?", user.ID, limit)
}

func (s *Server) aiJobsQuery(query string, args ...any) ([]AIJob, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AIJob{}
	for rows.Next() {
		var item AIJob
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.ProjectTitle, &item.Kind, &item.Status, &item.Error, &item.CreatedAt, &item.CompletedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) setting(key string) string {
	var value string
	if err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&value); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	return value
}

func (s *Server) putSetting(key, value string) error {
	_, err := s.db.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}

func ensureUploadDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
