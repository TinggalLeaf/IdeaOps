package main

import (
	"log"
	"time"
)

func (s *Server) startDocumentScheduler() {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		lastRun := time.Time{}
		for now := range ticker.C {
			config := s.aiConfig()
			if !config.Enabled || !config.AutoDocument || validateAIConnection(config) != nil {
				continue
			}
			interval := time.Duration(s.workspaceSettings().DocumentIntervalMinutes) * time.Minute
			if !lastRun.IsZero() && now.Sub(lastRun) < interval {
				continue
			}
			lastRun = now
			s.runScheduledDocuments()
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
