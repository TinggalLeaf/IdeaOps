package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"
)

func parseDocumentIntervalOverride(raw json.RawMessage) (*int, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil || value < 1 || value > 43200 {
		return nil, fmt.Errorf("文档任务间隔需为 1–43200 分钟，或留空继承上级设置")
	}
	return &value, nil
}

func (s *Server) configuredDocumentInterval(key string) *int {
	value, err := strconv.Atoi(s.setting(key))
	if err != nil || value < 1 || value > 43200 {
		return nil
	}
	return &value
}

func (s *Server) documentIntervalForProject(project Project) int {
	if project.DocumentIntervalMinutes != nil {
		return *project.DocumentIntervalMinutes
	}
	if interval := s.configuredDocumentInterval("team:" + project.TeamID + ":document_interval_minutes"); interval != nil {
		return *interval
	}
	return s.workspaceSettings().DocumentIntervalMinutes
}

func (s *Server) startDocumentScheduler() {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		lastRuns := map[string]time.Time{}
		for now := range ticker.C {
			config := s.aiConfig()
			if !config.Enabled || !config.AutoDocument || validateAIConnection(config) != nil {
				continue
			}
			projects, err := s.projects()
			if err != nil {
				log.Printf("document scheduler: %v", err)
				continue
			}
			for _, project := range projects {
				if project.DeliveryStage == "archived" {
					continue
				}
				interval := time.Duration(s.documentIntervalForProject(project)) * time.Minute
				if lastRun := lastRuns[project.ID]; !lastRun.IsZero() && now.Sub(lastRun) < interval {
					continue
				}
				lastRuns[project.ID] = now
				version, created, err := s.generateDocumentForProject(project.ID, false)
				if err != nil {
					log.Printf("document scheduler %s: %v", project.ID, err)
					continue
				}
				if created {
					log.Printf("document scheduler generated %s for %s", version.Label, project.Title)
				}
			}
		}
	}()
}

func (s *Server) runScheduledDocuments() {
	projects, err := s.projects()
	if err != nil {
		log.Printf("document scheduler: %v", err)
		return
	}
	for _, project := range projects {
		if project.DeliveryStage == "archived" {
			continue
		}
		version, created, err := s.generateDocumentForProject(project.ID, false)
		if err != nil {
			log.Printf("document scheduler %s: %v", project.ID, err)
			continue
		}
		if created {
			log.Printf("document scheduler generated %s for %s", version.Label, project.Title)
		}
	}
}
