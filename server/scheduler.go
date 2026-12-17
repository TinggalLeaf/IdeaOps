package main

import (
	"log"
	"time"
)

func (s *Server) startDocumentScheduler(interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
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
