package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (s *Server) commentByID(projectID, commentID string) (Comment, error) {
	var item Comment
	var isAI bool
	err := s.db.QueryRow("SELECT id,author,author_id,initials,body,created_at,updated_at,deleted_at,deleted_by,is_ai FROM comments WHERE id=? AND project_id=?", commentID, projectID).Scan(&item.ID, &item.Author, &item.AuthorID, &item.Initials, &item.Body, &item.CreatedAt, &item.UpdatedAt, &item.DeletedAt, &item.DeletedBy, &isAI)
	item.IsAI = isAI
	return item, err
}

func canAuthorEditComment(user User, comment Comment) bool {
	if user.Role == "admin" {
		return true
	}
	if comment.IsAI || comment.DeletedAt != "" {
		return false
	}
	return (comment.AuthorID != "" && comment.AuthorID == user.ID) || (comment.AuthorID == "" && comment.Author == user.Name)
}

func (s *Server) updateComment(w http.ResponseWriter, r *http.Request, project Project, commentID string) {
	current, _ := s.currentUser(r)
	comment, err := s.commentByID(project.ID, commentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "评论不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !canAuthorEditComment(current, comment) {
		writeError(w, http.StatusForbidden, "只能修改自己的评论")
		return
	}
	var input struct {
		Body string `json:"body"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	if input.Body == "" || len([]rune(input.Body)) > 20000 {
		writeError(w, http.StatusBadRequest, "评论内容不能为空且不能超过 20000 字")
		return
	}
	if input.Body == comment.Body {
		writeJSON(w, http.StatusOK, comment)
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	tx, err := s.db.Begin()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO comment_history(id,comment_id,project_id,body,edited_at,edited_by) VALUES(?,?,?,?,?,?)", fmt.Sprintf("ch-%d", time.Now().UnixNano()), commentID, project.ID, comment.Body, now, current.Name); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec("UPDATE comments SET body=?,updated_at=? WHERE id=? AND project_id=?", input.Body, now, commentID, project.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "comment.update", project.ID, commentID)
	updated, _ := s.commentByID(project.ID, commentID)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request, project Project, commentID string) {
	current, _ := s.currentUser(r)
	comment, err := s.commentByID(project.ID, commentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "评论不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	canTeamOwnerDeleteAI := comment.IsAI && s.canManageTeam(current, project.TeamID)
	if comment.DeletedAt != "" || (!canAuthorEditComment(current, comment) && !canTeamOwnerDeleteAI) {
		writeError(w, http.StatusForbidden, "只能删除自己的评论")
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	if _, err := s.db.Exec("UPDATE comments SET deleted_at=?,deleted_by=? WHERE id=? AND project_id=?", now, current.Name, commentID, project.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(current.Name, "comment.delete", project.ID, commentID)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) commentHistoryView(w http.ResponseWriter, r *http.Request, project Project, commentID string) {
	current, _ := s.currentUser(r)
	comment, err := s.commentByID(project.ID, commentID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "评论不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if comment.DeletedAt != "" && current.Role != "admin" {
		writeError(w, http.StatusNotFound, "评论不存在")
		return
	}
	rows, err := s.db.Query("SELECT id,comment_id,body,edited_at,edited_by FROM comment_history WHERE comment_id=? AND project_id=? ORDER BY rowid", commentID, project.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := []CommentHistory{}
	for rows.Next() {
		var item CommentHistory
		if err := rows.Scan(&item.ID, &item.CommentID, &item.Body, &item.EditedAt, &item.EditedBy); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"comment": comment, "history": items})
}
