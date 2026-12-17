package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func (s *Server) addNotification(title, detail, kind string, read bool, projectIDs ...string) {
	users, err := s.users()
	if err != nil {
		return
	}
	projectID := ""
	if len(projectIDs) > 0 {
		projectID = projectIDs[0]
	}
	for _, user := range users {
		if !user.Active {
			continue
		}
		_, _ = s.db.Exec("INSERT INTO notifications(id,user_id,project_id,title,detail,time,read,type) VALUES(?,?,?,?,?,?,?,?)", fmt.Sprintf("n-%d-%s", time.Now().UnixNano(), user.ID), user.ID, projectID, title, detail, "刚刚", read, kind)
	}
}

func (s *Server) audit(actor, action, target, detail string) {
	_, _ = s.db.Exec("INSERT INTO audit_logs(id,actor,action,target,detail,created_at) VALUES(?,?,?,?,?,?)", fmt.Sprintf("log-%d", time.Now().UnixNano()), actor, action, target, detail, time.Now().Format("2006-01-02 15:04:05"))
}

func (s *Server) webhookEnabledFor(event string) bool {
	if s.setting("webhook_enabled") != "1" || s.setting("webhook_url") == "" {
		return false
	}
	for _, enabled := range splitCSV(s.setting("webhook_events")) {
		if enabled == event {
			return true
		}
	}
	return false
}

func (s *Server) sendWebhook(event, title, detail string) error {
	if !s.webhookEnabledFor(event) {
		return nil
	}
	key := event + "|" + title
	s.webhookMu.Lock()
	now := time.Now()
	for itemKey, seen := range s.webhookSeen {
		if now.Sub(seen) > 5*time.Minute {
			delete(s.webhookSeen, itemKey)
		}
	}
	if seen, ok := s.webhookSeen[key]; ok && now.Sub(seen) < 5*time.Minute {
		s.webhookMu.Unlock()
		return nil
	}
	s.webhookSeen[key] = now
	s.webhookMu.Unlock()
	payload, _ := json.Marshal(map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": fmt.Sprintf("### %s\n\n%s", title, detail)}})
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequest(http.MethodPost, s.setting("webhook_url"), bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 8 * time.Second}
		resp, err := client.Do(req)
		if err == nil {
			var result struct {
				ErrCode int    `json:"errcode"`
				ErrMsg  string `json:"errmsg"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 && result.ErrCode == 0 {
				return nil
			}
			lastErr = fmt.Errorf("webhook returned %d %s", resp.StatusCode, result.ErrMsg)
		} else {
			lastErr = err
		}
		if attempt < 2 {
			time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
		}
	}
	return lastErr
}

func (s *Server) sendTestWebhook() error {
	url := s.setting("webhook_url")
	if strings.TrimSpace(url) == "" {
		return fmt.Errorf("请先配置 Webhook 地址")
	}
	payload, _ := json.Marshal(map[string]any{"msgtype": "markdown", "markdown": map[string]string{"content": "### IdeaOps 连接测试\n\n企业微信机器人配置成功。"}})
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Webhook 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}
