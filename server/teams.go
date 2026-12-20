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

func (s *Server) teamSetting(teamID, name string) string {
	if teamID != "" {
		var value string
		err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", "team:"+teamID+":"+name).Scan(&value)
		if err == nil {
			return value
		}
	}
	return s.setting("webhook_" + name)
}

func (s *Server) hydrateTeamConfig(team *Team) {
	team.WebhookURL = s.teamSetting(team.ID, "url")
	team.WebhookAppURL = s.teamSetting(team.ID, "app_url")
	team.WebhookEnabled = s.teamSetting(team.ID, "enabled") == "1"
	team.WebhookEvents = splitCSV(s.teamSetting(team.ID, "events"))
	team.DocumentIntervalMinutes = s.configuredDocumentInterval("team:" + team.ID + ":document_interval_minutes")
}

func (s *Server) teamByID(id string) (Team, error) {
	var team Team
	err := s.db.QueryRow(`SELECT t.id,t.name,t.description,t.owner_id,COALESCE(u.name,''),
		(SELECT COUNT(*) FROM team_members tm WHERE tm.team_id=t.id),
		(SELECT COUNT(*) FROM projects p WHERE p.team_id=t.id),t.created_at
		FROM teams t LEFT JOIN users u ON u.id=t.owner_id WHERE t.id=? AND t.active=1`, id).Scan(
		&team.ID, &team.Name, &team.Description, &team.OwnerID, &team.OwnerName,
		&team.MemberCount, &team.ProjectCount, &team.CreatedAt)
	if err == nil {
		s.hydrateTeamConfig(&team)
	}
	return team, err
}

func (s *Server) teamsForUser(user User) ([]Team, error) {
	query := `SELECT t.id,t.name,t.description,t.owner_id,COALESCE(u.name,''),
		(SELECT COUNT(*) FROM team_members tm WHERE tm.team_id=t.id),
		(SELECT COUNT(*) FROM projects p WHERE p.team_id=t.id),t.created_at
		FROM teams t LEFT JOIN users u ON u.id=t.owner_id WHERE t.active=1`
	args := []any{}
	if user.Role != "admin" {
		query += " AND EXISTS(SELECT 1 FROM team_members mine WHERE mine.team_id=t.id AND mine.user_id=?)"
		args = append(args, user.ID)
	}
	query += " ORDER BY t.rowid DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	teams := []Team{}
	for rows.Next() {
		var team Team
		if err := rows.Scan(&team.ID, &team.Name, &team.Description, &team.OwnerID, &team.OwnerName, &team.MemberCount, &team.ProjectCount, &team.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for index := range teams {
		teams[index].Role, _ = s.teamRole(teams[index].ID, user.ID)
		if user.Role == "admin" && teams[index].Role == "" {
			teams[index].Role = "admin"
		}
		s.hydrateTeamConfig(&teams[index])
	}
	return teams, nil
}

func (s *Server) teamRole(teamID, userID string) (string, error) {
	var role string
	err := s.db.QueryRow("SELECT tm.role FROM team_members tm JOIN teams t ON t.id=tm.team_id WHERE tm.team_id=? AND tm.user_id=? AND t.active=1", teamID, userID).Scan(&role)
	return role, err
}

func (s *Server) canAccessTeam(user User, teamID string) bool {
	if user.Role == "admin" {
		return true
	}
	_, err := s.teamRole(teamID, user.ID)
	return err == nil
}

func (s *Server) canManageTeam(user User, teamID string) bool {
	if user.Role == "admin" {
		return true
	}
	role, err := s.teamRole(teamID, user.ID)
	return err == nil && role == "owner"
}

func (s *Server) canAccessProject(user User, project Project) bool {
	return project.TeamID != "" && s.canAccessTeam(user, project.TeamID)
}

func (s *Server) canManageProject(user User, project Project) bool {
	return user.Role == "admin" || project.OwnerID == user.ID || s.canManageTeam(user, project.TeamID)
}

func (s *Server) usersVisibleTo(user User) ([]User, error) {
	if user.Role == "admin" {
		return s.users()
	}
	rows, err := s.db.Query(`SELECT DISTINCT u.id,u.name,u.email,u.role,u.initials,u.active,u.last_seen,u.password_hash
		FROM users u WHERE u.id=? OR EXISTS(
			SELECT 1 FROM team_members mine JOIN team_members other ON other.team_id=mine.team_id
			WHERE mine.user_id=? AND other.user_id=u.id) ORDER BY u.rowid`, user.ID, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []User{}
	for rows.Next() {
		var item User
		if err := rows.Scan(&item.ID, &item.Name, &item.Email, &item.Role, &item.Initials, &item.Active, &item.LastSeen, &item.PasswordHash); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Server) teamDetailForUser(user User, id string) (TeamDetail, error) {
	team, err := s.teamByID(id)
	if err != nil {
		return TeamDetail{}, err
	}
	if !s.canAccessTeam(user, id) {
		return TeamDetail{}, sql.ErrNoRows
	}
	team.Role, _ = s.teamRole(id, user.ID)
	if user.Role == "admin" && team.Role == "" {
		team.Role = "admin"
	}
	detail := TeamDetail{Team: team, Members: []TeamMember{}, Projects: []Project{}}
	rows, err := s.db.Query(`SELECT u.id,u.name,u.email,u.role,u.initials,u.active,u.last_seen,u.password_hash,tm.role,tm.joined_at
		FROM team_members tm JOIN users u ON u.id=tm.user_id WHERE tm.team_id=? ORDER BY CASE tm.role WHEN 'owner' THEN 0 ELSE 1 END,u.rowid`, id)
	if err != nil {
		return detail, err
	}
	for rows.Next() {
		var member TeamMember
		if err := rows.Scan(&member.ID, &member.Name, &member.Email, &member.Role, &member.Initials, &member.Active, &member.LastSeen, &member.PasswordHash, &member.TeamRole, &member.JoinedAt); err != nil {
			rows.Close()
			return detail, err
		}
		detail.Members = append(detail.Members, member)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return detail, err
	}
	detail.Projects, err = s.projectsQuery(projectSelect+" WHERE p.team_id=? ORDER BY p.rowid DESC", id)
	return detail, err
}

func (s *Server) teamRoute(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			s.listTeams(w, r)
		case http.MethodPost:
			s.createTeam(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "接口不存在")
		return
	}
	id := parts[2]
	if len(parts) == 3 {
		switch r.Method {
		case http.MethodGet:
			s.getTeam(w, r, id)
		case http.MethodPatch:
			s.updateTeam(w, r, id)
		case http.MethodDelete:
			s.deleteTeam(w, r, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) == 4 && parts[3] == "members" {
		if r.Method == http.MethodPost {
			s.addTeamMember(w, r, id)
		} else if r.Method == http.MethodDelete {
			s.removeTeamMember(w, r, id)
		} else {
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	if len(parts) == 5 && parts[3] == "webhook" && parts[4] == "test" && r.Method == http.MethodPost {
		s.testTeamWebhook(w, r, id)
		return
	}
	writeError(w, http.StatusNotFound, "接口不存在")
}

func (s *Server) listTeams(w http.ResponseWriter, r *http.Request) {
	current, _ := s.currentUser(r)
	teams, err := s.teamsForUser(current)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, teams)
}

func (s *Server) createTeam(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" || len([]rune(input.Name)) > 60 || len([]rune(input.Description)) > 300 {
		writeError(w, http.StatusBadRequest, "团队名称需为 1–60 字，描述不能超过 300 字")
		return
	}
	current, _ := s.currentUser(r)
	id := fmt.Sprintf("team-%d", time.Now().UnixNano())
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO teams(id,name,description,owner_id,active,created_at) VALUES(?,?,?,?,1,?)", id, input.Name, input.Description, current.ID, now); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec("INSERT INTO team_members(team_id,user_id,role,joined_at) VALUES(?,?,?,?)", id, current.ID, "owner", now); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if current.Role == "guest" {
		if _, err := tx.Exec("UPDATE users SET role='member' WHERE id=? AND role='guest'", current.ID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "team.create", id, input.Name)
	team, _ := s.teamByID(id)
	team.Role = "owner"
	writeJSON(w, http.StatusCreated, team)
}

func (s *Server) getTeam(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	detail, err := s.teamDetailForUser(current, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "团队不存在或你无权访问")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) updateTeam(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	team, err := s.teamByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "团队不存在")
		return
	}
	if !s.canManageTeam(current, id) {
		writeError(w, http.StatusForbidden, "仅团队负责人或管理员可以管理团队")
		return
	}
	var input struct {
		Name                    *string         `json:"name"`
		Description             *string         `json:"description"`
		WebhookURL              *string         `json:"webhookUrl"`
		WebhookAppURL           *string         `json:"webhookAppUrl"`
		WebhookEnabled          *bool           `json:"webhookEnabled"`
		WebhookEvents           *[]string       `json:"webhookEvents"`
		DocumentIntervalMinutes json.RawMessage `json:"documentIntervalMinutes"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Name != nil {
		team.Name = strings.TrimSpace(*input.Name)
	}
	if input.Description != nil {
		team.Description = strings.TrimSpace(*input.Description)
	}
	if team.Name == "" || len([]rune(team.Name)) > 60 || len([]rune(team.Description)) > 300 {
		writeError(w, http.StatusBadRequest, "团队名称或描述超出限制")
		return
	}
	if _, err := s.db.Exec("UPDATE teams SET name=?,description=? WHERE id=?", team.Name, team.Description, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	values := map[string]string{}
	if input.WebhookURL != nil {
		value := strings.TrimSpace(*input.WebhookURL)
		if value != "" && !validAbsoluteHTTPURL(value) {
			writeError(w, http.StatusBadRequest, "Webhook 地址无效")
			return
		}
		values["team:"+id+":url"] = value
	}
	if input.WebhookAppURL != nil {
		value := strings.TrimRight(strings.TrimSpace(*input.WebhookAppURL), "/")
		if value != "" && !validAbsoluteHTTPURL(value) {
			writeError(w, http.StatusBadRequest, "工作区访问地址无效")
			return
		}
		values["team:"+id+":app_url"] = value
	}
	if input.WebhookEnabled != nil {
		values["team:"+id+":enabled"] = boolString(*input.WebhookEnabled)
	}
	if input.WebhookEvents != nil {
		values["team:"+id+":events"] = strings.Join(*input.WebhookEvents, ",")
	}
	if input.DocumentIntervalMinutes != nil {
		interval, err := parseDocumentIntervalOverride(input.DocumentIntervalMinutes)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		value := ""
		if interval != nil {
			value = fmt.Sprintf("%d", *interval)
		}
		values["team:"+id+":document_interval_minutes"] = value
		team.DocumentIntervalMinutes = interval
	}
	if len(values) > 0 {
		if err := s.putSettings(values); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	s.audit(current.Name, "team.update", id, team.Name)
	updated, _ := s.teamByID(id)
	updated.Role = "owner"
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteTeam(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	team, err := s.teamByID(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "团队不存在")
		return
	}
	if !s.canManageTeam(current, id) {
		writeError(w, http.StatusForbidden, "仅团队负责人或管理员可以删除团队")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	queries := []string{
		"DELETE FROM comment_history WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM comments WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM document_versions WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM project_files WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM project_members WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM ai_jobs WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM notifications WHERE project_id IN (SELECT id FROM projects WHERE team_id=?)",
		"DELETE FROM projects WHERE team_id=?", "DELETE FROM team_members WHERE team_id=?", "DELETE FROM teams WHERE id=?",
		"DELETE FROM settings WHERE key LIKE 'team:' || ? || ':%'",
	}
	for _, query := range queries {
		if _, err := tx.Exec(query, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "team.delete", id, team.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) addTeamMember(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	if !s.canManageTeam(current, id) {
		writeError(w, http.StatusForbidden, "仅团队负责人或管理员可以添加成员")
		return
	}
	var input struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Role = coalesce(input.Role, "member")
	if input.Role != "member" && input.Role != "owner" {
		writeError(w, http.StatusBadRequest, "团队角色仅支持负责人或成员")
		return
	}
	user, err := s.userByEmail(strings.ToLower(strings.TrimSpace(input.Email)))
	if err != nil || !user.Active {
		writeError(w, http.StatusNotFound, "注册账号不存在或已禁用")
		return
	}
	if _, err := s.teamRole(id, user.ID); err == nil {
		writeError(w, http.StatusConflict, "该用户已在团队中")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if _, err := s.db.Exec("INSERT INTO team_members(team_id,user_id,role,joined_at) VALUES(?,?,?,?)", id, user.ID, input.Role, now); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if user.Role == "guest" {
		_, _ = s.db.Exec("UPDATE users SET role='member' WHERE id=? AND role='guest'", user.ID)
	}
	s.audit(current.Name, "team.member.add", id, user.Email+" · "+input.Role)
	writeJSON(w, http.StatusCreated, map[string]string{"id": user.ID, "role": input.Role})
}

func (s *Server) removeTeamMember(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	if !s.canManageTeam(current, id) {
		writeError(w, http.StatusForbidden, "仅团队负责人或管理员可以移除成员")
		return
	}
	var input struct {
		UserID string `json:"userId"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	target, err := s.userByID(input.UserID)
	if err != nil {
		writeError(w, http.StatusNotFound, "用户不存在")
		return
	}
	role, err := s.teamRole(id, target.ID)
	if err != nil {
		writeError(w, http.StatusNotFound, "用户不在该团队中")
		return
	}
	if role == "owner" {
		var owners int
		_ = s.db.QueryRow("SELECT COUNT(*) FROM team_members WHERE team_id=? AND role='owner'", id).Scan(&owners)
		if owners <= 1 {
			writeError(w, http.StatusBadRequest, "团队必须至少保留一名负责人")
			return
		}
	}
	if _, err := s.db.Exec("DELETE FROM team_members WHERE team_id=? AND user_id=?", id, target.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = s.db.Exec("DELETE FROM project_members WHERE user_name=? AND project_id IN (SELECT id FROM projects WHERE team_id=?)", target.Name, id)
	var memberships int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM team_members WHERE user_id=?", target.ID).Scan(&memberships)
	if memberships == 0 && target.Role != "admin" {
		_, _ = s.db.Exec("UPDATE users SET role='guest' WHERE id=?", target.ID)
	}
	s.audit(current.Name, "team.member.remove", id, target.Email)
	writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
}

func (s *Server) testTeamWebhook(w http.ResponseWriter, r *http.Request, id string) {
	current, _ := s.currentUser(r)
	if !s.canManageTeam(current, id) {
		writeError(w, http.StatusForbidden, "仅团队负责人或管理员可以测试团队 Webhook")
		return
	}
	if err := s.sendTestWebhook(id); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.audit(current.Name, "team.webhook.test", id, "团队 Markdown 连接测试")
	writeJSON(w, http.StatusOK, map[string]bool{"sent": true})
}

func (s *Server) migrateProjectsToTeams() error {
	type legacyProject struct {
		id, owner, ownerID string
	}
	rows, err := s.db.Query("SELECT id,owner,owner_id FROM projects WHERE team_id='' ORDER BY rowid")
	if err != nil {
		return err
	}
	projects := []legacyProject{}
	for rows.Next() {
		var project legacyProject
		if err := rows.Scan(&project.id, &project.owner, &project.ownerID); err != nil {
			rows.Close()
			return err
		}
		projects = append(projects, project)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, project := range projects {
		ownerID := project.ownerID
		owner, err := s.userByID(ownerID)
		if err != nil {
			if err := s.db.QueryRow("SELECT id FROM users WHERE name=? LIMIT 1", project.owner).Scan(&ownerID); err != nil {
				if err := s.db.QueryRow("SELECT id FROM users WHERE role='admin' ORDER BY rowid LIMIT 1").Scan(&ownerID); err != nil {
					return err
				}
			}
			owner, err = s.userByID(ownerID)
			if err != nil {
				return err
			}
		}
		teamID := "team-migrated-" + ownerID
		now := time.Now().Format("2006-01-02 15:04:05")
		if _, err := s.db.Exec("INSERT OR IGNORE INTO teams(id,name,description,owner_id,active,created_at) VALUES(?,?,?,?,1,?)", teamID, owner.Name+" 的团队", "历史项目所属团队", owner.ID, now); err != nil {
			return err
		}
		if _, err := s.db.Exec("INSERT OR IGNORE INTO team_members(team_id,user_id,role,joined_at) VALUES(?,?,?,?)", teamID, owner.ID, "owner", now); err != nil {
			return err
		}
		if _, err := s.db.Exec(`INSERT OR IGNORE INTO team_members(team_id,user_id,role,joined_at)
			SELECT ?,u.id,'member',? FROM project_members pm JOIN users u ON u.name=pm.user_name WHERE pm.project_id=?`, teamID, now, project.id); err != nil {
			return err
		}
		if _, err := s.db.Exec("UPDATE projects SET team_id=?,owner_id=COALESCE(NULLIF(owner_id,''),?) WHERE id=?", teamID, owner.ID, project.id); err != nil {
			return err
		}
	}
	return nil
}
