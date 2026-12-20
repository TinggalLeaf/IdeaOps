package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	pathpkg "path"
	"sort"
	"strings"
	"time"
)

func normalizeRepositoryPath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, "\\") || strings.HasPrefix(value, "/") || strings.ContainsRune(value, '\x00') {
		return "", fmt.Errorf("文件路径必须是项目目录内的相对路径")
	}
	cleaned := pathpkg.Clean(strings.TrimSuffix(value, "/"))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != strings.TrimSuffix(value, "/") {
		return "", fmt.Errorf("文件路径包含无效目录")
	}
	if len([]rune(cleaned)) > 240 {
		return "", fmt.Errorf("文件路径不能超过 240 个字符")
	}
	return cleaned, nil
}

func repositoryFileFromRow(row *sql.Row) (RepositoryFile, error) {
	var item RepositoryFile
	err := row.Scan(&item.Path, &item.Type, &item.Content, &item.UpdatedAt, &item.UpdatedBy)
	item.Name = pathpkg.Base(item.Path)
	item.Size = len([]byte(item.Content))
	if item.Type == "directory" {
		item.Content = ""
		item.Size = 0
	}
	return item, err
}

func (s *Server) repositoryFileByPath(projectID, rawPath string) (RepositoryFile, error) {
	normalized, err := normalizeRepositoryPath(rawPath)
	if err != nil {
		return RepositoryFile{}, err
	}
	return repositoryFileFromRow(s.db.QueryRow("SELECT path,type,content,updated_at,updated_by FROM project_files WHERE project_id=? AND path=?", projectID, normalized))
}

func repositoryPathLess(a, b RepositoryFile) bool {
	aParts := strings.Split(a.Path, "/")
	bParts := strings.Split(b.Path, "/")
	for index := 0; index < len(aParts) && index < len(bParts); index++ {
		if aParts[index] == bParts[index] {
			continue
		}
		aType, bType := "directory", "directory"
		if index == len(aParts)-1 {
			aType = a.Type
		}
		if index == len(bParts)-1 {
			bType = b.Type
		}
		if aType != bType {
			return aType == "directory"
		}
		return aParts[index] < bParts[index]
	}
	return len(aParts) < len(bParts)
}

func (s *Server) repositoryFiles(projectID string) ([]RepositoryFile, error) {
	rows, err := s.db.Query("SELECT path,type,content,updated_at,updated_by FROM project_files WHERE project_id=? ORDER BY path", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RepositoryFile{}
	for rows.Next() {
		var item RepositoryFile
		if err := rows.Scan(&item.Path, &item.Type, &item.Content, &item.UpdatedAt, &item.UpdatedBy); err != nil {
			return nil, err
		}
		item.Name = pathpkg.Base(item.Path)
		item.Size = len([]byte(item.Content))
		item.Content = ""
		if item.Type == "directory" {
			item.Size = 0
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool { return repositoryPathLess(items[i], items[j]) })
	return items, nil
}

func (s *Server) ensureProjectRepository(project Project) error {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM project_files WHERE project_id=?", project.ID).Scan(&count); err != nil || count > 0 {
		return err
	}
	content := ""
	if len(project.DocumentVersions) > 0 {
		content = project.DocumentVersions[0].Content
	}
	if strings.TrimSpace(content) == "" {
		content = fmt.Sprintf("# %s\n\n> %s\n\n%s\n", project.Title, project.Summary, project.Description)
	}
	_, err := s.db.Exec("INSERT OR IGNORE INTO project_files(project_id,path,type,content,updated_at,updated_by) VALUES(?,?,?,?,?,?)", project.ID, "README.md", "file", content, time.Now().Format("2006-01-02 15:04"), project.Owner)
	return err
}

func ensureRepositoryParents(tx *sql.Tx, projectID, normalized, actor string) error {
	directory := pathpkg.Dir(normalized)
	if directory == "." {
		return nil
	}
	parts := strings.Split(directory, "/")
	current := ""
	for _, part := range parts {
		if current == "" {
			current = part
		} else {
			current += "/" + part
		}
		var existingType string
		err := tx.QueryRow("SELECT type FROM project_files WHERE project_id=? AND path=?", projectID, current).Scan(&existingType)
		if err == nil {
			if existingType != "directory" {
				return fmt.Errorf("上级路径 %s 是文件", current)
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec("INSERT INTO project_files(project_id,path,type,content,updated_at,updated_by) VALUES(?,?,?,?,?,?)", projectID, current, "directory", "", time.Now().Format("2006-01-02 15:04"), actor); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) writeRepositoryPath(project Project, actor, rawPath, content, kind string) (RepositoryFile, error) {
	normalized, err := normalizeRepositoryPath(rawPath)
	if err != nil {
		return RepositoryFile{}, err
	}
	if kind != "file" && kind != "directory" {
		return RepositoryFile{}, fmt.Errorf("无效的项目路径类型")
	}
	if kind == "directory" {
		content = ""
	}
	if len([]byte(content)) > 1<<20 {
		return RepositoryFile{}, fmt.Errorf("单个文件不能超过 1 MiB")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return RepositoryFile{}, err
	}
	defer tx.Rollback()
	if err := ensureRepositoryParents(tx, project.ID, normalized, actor); err != nil {
		return RepositoryFile{}, err
	}
	var existingType string
	err = tx.QueryRow("SELECT type FROM project_files WHERE project_id=? AND path=?", project.ID, normalized).Scan(&existingType)
	exists := err == nil
	if exists && existingType != kind {
		return RepositoryFile{}, fmt.Errorf("同一路径已存在其他类型")
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return RepositoryFile{}, err
	}
	now := time.Now().Format("2006-01-02 15:04")
	if _, err := tx.Exec("INSERT INTO project_files(project_id,path,type,content,updated_at,updated_by) VALUES(?,?,?,?,?,?) ON CONFLICT(project_id,path) DO UPDATE SET content=excluded.content,updated_at=excluded.updated_at,updated_by=excluded.updated_by", project.ID, normalized, kind, content, now, actor); err != nil {
		return RepositoryFile{}, err
	}
	if _, err := tx.Exec("UPDATE projects SET updated_at='刚刚' WHERE id=?", project.ID); err != nil {
		return RepositoryFile{}, err
	}
	if err := tx.Commit(); err != nil {
		return RepositoryFile{}, err
	}
	action := "repo.file.update"
	label := "修改文件"
	if kind == "directory" {
		action = "repo.folder.create"
		label = "新建文件夹"
	} else if !exists {
		action = "repo.file.create"
		label = "新建文件"
	}
	s.audit(actor, action, project.ID, normalized)
	_ = s.sendRepositoryWebhook(project, actor, label, normalized)
	return s.repositoryFileByPath(project.ID, normalized)
}

func (s *Server) deleteRepositoryPath(project Project, actor, rawPath string) error {
	normalized, err := normalizeRepositoryPath(rawPath)
	if err != nil {
		return err
	}
	result, err := s.db.Exec("DELETE FROM project_files WHERE project_id=? AND (path=? OR path LIKE ?)", project.ID, normalized, normalized+"/%")
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count == 0 {
		return sql.ErrNoRows
	}
	_, _ = s.db.Exec("UPDATE projects SET updated_at='刚刚' WHERE id=?", project.ID)
	s.audit(actor, "repo.path.delete", project.ID, fmt.Sprintf("%s · %d 个路径", normalized, count))
	_ = s.sendRepositoryWebhook(project, actor, "删除路径", normalized)
	return nil
}

func (s *Server) repositoryRoute(w http.ResponseWriter, r *http.Request, project Project, contentRoute bool) {
	current, _ := s.currentUser(r)
	if r.Method != http.MethodGet && !s.canEditProject(r, project) {
		writeError(w, http.StatusForbidden, "仅项目团队成员可以修改仓库文件")
		return
	}
	if err := s.ensureProjectRepository(project); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !contentRoute {
		switch r.Method {
		case http.MethodGet:
			items, err := s.repositoryFiles(project.ID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, items)
		case http.MethodPost:
			var input struct {
				Path    string `json:"path"`
				Type    string `json:"type"`
				Content string `json:"content"`
			}
			if !decodeJSON(w, r, &input) {
				return
			}
			item, err := s.writeRepositoryPath(project, current.Name, input.Path, input.Content, input.Type)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, item)
		default:
			writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
		return
	}
	rawPath := r.URL.Query().Get("path")
	switch r.Method {
	case http.MethodGet:
		item, err := s.repositoryFileByPath(project.ID, rawPath)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "文件不存在")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodPut:
		var input struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := s.writeRepositoryPath(project, current.Name, input.Path, input.Content, "file")
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, item)
	case http.MethodDelete:
		if err := s.deleteRepositoryPath(project, current.Name, rawPath); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusNotFound, "路径不存在")
			} else {
				writeError(w, http.StatusBadRequest, err.Error())
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	}
}
