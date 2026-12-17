package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"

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
CREATE TABLE IF NOT EXISTS projects (
  id TEXT PRIMARY KEY, title TEXT NOT NULL, summary TEXT NOT NULL, description TEXT NOT NULL,
  status TEXT NOT NULL, tags TEXT NOT NULL DEFAULT '', owner TEXT NOT NULL, owner_initials TEXT NOT NULL,
  updated_at TEXT NOT NULL, ai_score INTEGER NOT NULL DEFAULT 0, ai_label TEXT NOT NULL DEFAULT '待分析'
);
CREATE TABLE IF NOT EXISTS project_members (project_id TEXT NOT NULL, user_name TEXT NOT NULL, PRIMARY KEY(project_id, user_name));
CREATE TABLE IF NOT EXISTS comments (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, author TEXT NOT NULL, initials TEXT NOT NULL, body TEXT NOT NULL, created_at TEXT NOT NULL, is_ai INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS document_versions (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, label TEXT NOT NULL, created_at TEXT NOT NULL, author TEXT NOT NULL, content TEXT NOT NULL, change_summary TEXT NOT NULL, source_comment_count INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS notifications (id TEXT PRIMARY KEY, title TEXT NOT NULL, detail TEXT NOT NULL, time TEXT NOT NULL, read INTEGER NOT NULL DEFAULT 0, type TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_logs (id TEXT PRIMARY KEY, actor TEXT NOT NULL, action TEXT NOT NULL, target TEXT NOT NULL, detail TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`)
	if err != nil {
		return err
	}
	if err := ensureColumn(s.db, "users", "password_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := ensureColumn(s.db, "document_versions", "source_comment_count", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	return s.seed()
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
			return nil
		}
	}
	_, err = db.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

func (s *Server) seed() error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil {
		return err
	}
	if err := s.seedUsers(count); err != nil {
		return err
	}
	if err := s.seedPasswordHashes(); err != nil {
		return err
	}
	if err := s.ensureDefaultSettings(); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	projects := []struct {
		id, title, summary, status, tags, owner, initials string
		score                                             int
		label                                             string
	}{
		{"p-1", "校园二手交易智能助手", "基于多模态模型的校园闲置物品估价与匹配服务。", "analysis", "AI,小程序,高优先级", "周宁", "周", 86, "值得推进"},
		{"p-2", "实验室设备预约系统", "统一管理设备、预约时段与使用记录，减少空置和冲突。", "doing", "后端,效率,SQL", "陈思远", "陈", 92, "优先推进"},
		{"p-3", "组内知识库问答机器人", "将课程资料、项目文档和踩坑记录变成可检索的知识库。", "idea", "AI,知识库,RAG", "林默", "林", 78, "需要验证"},
	}
	for _, project := range projects {
		if _, err := s.db.Exec("INSERT INTO projects(id,title,summary,description,status,tags,owner,owner_initials,updated_at,ai_score,ai_label) VALUES(?,?,?,?,?,?,?,?,?,?,?)", project.id, project.title, project.summary, project.summary, project.status, project.tags, project.owner, project.initials, "刚刚", project.score, project.label); err != nil {
			return err
		}
		if _, err := s.db.Exec("INSERT INTO project_members(project_id,user_name) VALUES(?,?)", project.id, project.owner); err != nil {
			return err
		}
	}
	comments := []struct {
		id, project, author, initials, body string
		ai                                  bool
	}{
		{"c-1", "p-1", "周宁", "周", "先用二手书和数码配件做一个小范围验证，数据比较容易收集。", false},
		{"c-2", "p-1", "AI 助手", "AI", "建议先验证估价准确率与供需匹配率。风险点是冷启动数据量，推荐从校内社群导入首批样本。", true},
	}
	for _, comment := range comments {
		if _, err := s.db.Exec("INSERT INTO comments(id,project_id,author,initials,body,created_at,is_ai) VALUES(?,?,?,?,?,?,?)", comment.id, comment.project, comment.author, comment.initials, comment.body, "今天 09:43", comment.ai); err != nil {
			return err
		}
	}
	notifications := []Notification{{"n-1", "AI 已完成可行性分析", "校园二手交易智能助手 · 评分 86", "12 分钟前", false, "comment"}, {"n-2", "文档已更新至 v0.3", "校园二手交易智能助手", "12 分钟前", false, "document"}}
	for _, item := range notifications {
		if _, err := s.db.Exec("INSERT INTO notifications(id,title,detail,time,read,type) VALUES(?,?,?,?,?,?)", item.ID, item.Title, item.Detail, item.Time, item.Read, item.Type); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) ensureDefaultSettings() error {
	values := map[string]string{
		"webhook_url":        "",
		"webhook_enabled":    "1",
		"webhook_events":     "new_idea,document_update,status_change",
		"ai_analysis_prompt": defaultAnalysisPrompt,
		"ai_document_prompt": defaultDocumentPrompt,
	}
	for key, value := range values {
		if _, err := s.db.Exec("INSERT OR IGNORE INTO settings(key,value) VALUES(?,?)", key, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) seedUsers(count int) error {
	if count > 0 {
		return nil
	}
	hash, err := hashPassword("demo")
	if err != nil {
		return err
	}
	users := []User{{"u-1", "林默", "linmo@ideaops.local", "admin", "林", true, "刚刚", hash}, {"u-2", "周宁", "zhouning@ideaops.local", "member", "周", true, "8 分钟前", hash}, {"u-3", "陈思远", "chensiyuan@ideaops.local", "member", "陈", true, "32 分钟前", hash}}
	for _, user := range users {
		if _, err := s.db.Exec("INSERT INTO users(id,name,email,role,initials,active,last_seen,password_hash) VALUES(?,?,?,?,?,?,?,?)", user.ID, user.Name, user.Email, user.Role, user.Initials, user.Active, user.LastSeen, user.PasswordHash); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) seedPasswordHashes() error {
	rows, err := s.db.Query("SELECT id FROM users WHERE password_hash=''")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		hash, err := hashPassword("demo")
		if err != nil {
			return err
		}
		if _, err := s.db.Exec("UPDATE users SET password_hash=? WHERE id=?", hash, id); err != nil {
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

func (s *Server) projects() ([]Project, error) {
	rows, err := s.db.Query("SELECT id,title,summary,description,status,tags,owner,owner_initials,updated_at,ai_score,ai_label FROM projects ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	result := []Project{}
	for rows.Next() {
		var p Project
		var tags string
		if err := rows.Scan(&p.ID, &p.Title, &p.Summary, &p.Description, &p.Status, &tags, &p.Owner, &p.OwnerInitials, &p.UpdatedAt, &p.AIScore, &p.AILabel); err != nil {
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
	}
	return result, nil
}

func (s *Server) projectByID(id string) (Project, error) {
	var p Project
	var tags string
	err := s.db.QueryRow("SELECT id,title,summary,description,status,tags,owner,owner_initials,updated_at,ai_score,ai_label FROM projects WHERE id=?", id).Scan(&p.ID, &p.Title, &p.Summary, &p.Description, &p.Status, &tags, &p.Owner, &p.OwnerInitials, &p.UpdatedAt, &p.AIScore, &p.AILabel)
	if err != nil {
		return p, err
	}
	p.Tags = splitCSV(tags)
	p.Members, _ = s.projectMembers(id)
	p.Comments, _ = s.projectComments(id)
	p.DocumentVersions, _ = s.projectDocuments(id)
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
		_ = rows.Scan(&value)
		items = append(items, value)
	}
	return items, rows.Err()
}

func (s *Server) projectComments(id string) ([]Comment, error) {
	rows, err := s.db.Query("SELECT id,author,initials,body,created_at,is_ai FROM comments WHERE project_id=? ORDER BY rowid", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Comment{}
	for rows.Next() {
		var item Comment
		var ai bool
		_ = rows.Scan(&item.ID, &item.Author, &item.Initials, &item.Body, &item.CreatedAt, &ai)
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
		_ = rows.Scan(&item.ID, &item.Label, &item.CreatedAt, &item.Author, &item.Content, &item.ChangeSummary)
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
	return items, rows.Err()
}

func (s *Server) notifications() ([]Notification, error) {
	rows, err := s.db.Query("SELECT id,title,detail,time,read,type FROM notifications ORDER BY rowid DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.Title, &item.Detail, &item.Time, &item.Read, &item.Type); err != nil {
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
