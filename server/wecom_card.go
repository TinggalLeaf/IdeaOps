package main

import (
	"fmt"
	"strings"
)

type wecomField struct {
	KeyName string
	Value   string
}

type wecomEmphasis struct {
	Title string
	Desc  string
}

type wecomCardInput struct {
	Title    string
	Summary  string
	Emphasis *wecomEmphasis
	Fields   []wecomField
}

func limitWecomText(value string, maxBytes int) string {
	value = strings.TrimSpace(value)
	if len([]byte(value)) <= maxBytes {
		return value
	}
	cut := 0
	for index := range value {
		if index > maxBytes {
			cut = index
			break
		}
	}
	return strings.TrimSpace(value[:cut]) + "…"
}

func buildWecomTemplateCard(project Project, input wecomCardInput, link string) map[string]any {
	summary := input.Summary
	if summary == "" {
		summary = project.Summary
	}
	fields := make([]map[string]any, 0, 6)
	if project.TeamName != "" {
		fields = append(fields, map[string]any{"keyname": "所属团队", "value": project.TeamName})
	}
	fields = append(fields, map[string]any{"keyname": "项目编号", "value": projectCodeForWebhook(project.ID)})
	for _, field := range input.Fields {
		if len(fields) >= 6 {
			break
		}
		if strings.TrimSpace(field.KeyName) != "" && strings.TrimSpace(field.Value) != "" {
			fields = append(fields, map[string]any{"keyname": field.KeyName, "value": field.Value})
		}
	}
	card := map[string]any{
		"card_type": "text_notice",
		"source":    map[string]any{"desc": "IdeaOps", "desc_color": 1},
		"main_title": map[string]any{
			"title": limitWecomText(input.Title, 78),
			"desc":  limitWecomText(project.Title, 90),
		},
		"sub_title_text":          limitWecomText(summary, 112),
		"horizontal_content_list": fields,
		"card_action":             map[string]any{"type": 1, "url": link},
	}
	if input.Emphasis != nil {
		card["emphasis_content"] = map[string]any{
			"title": limitWecomText(input.Emphasis.Title, 30),
			"desc":  limitWecomText(input.Emphasis.Desc, 45),
		}
	}
	if link != "" {
		card["jump_list"] = []map[string]any{{"type": 1, "url": link, "title": "查看项目详情"}}
	}
	return map[string]any{"msgtype": "template_card", "template_card": card}
}

func buildWecomMarkdownV2(title, projectTitle, summary, body string) map[string]any {
	content := fmt.Sprintf("# %s\n## %s\n> %s\n\n%s", title, webhookEscape(projectTitle), webhookEscape(summary), strings.TrimSpace(body))
	content = limitWebhookContentV2(sanitizeWebhookMarkdownV2(content))
	return map[string]any{"msgtype": "markdown_v2", "markdown_v2": map[string]string{"content": content}}
}

func (s *Server) sendProjectEvent(event string, project Project, input wecomCardInput, body string) error {
	messages := []map[string]any{}
	link := s.webhookProjectLink(project.ID, project.TeamID)
	if link != "" {
		messages = append(messages, buildWecomTemplateCard(project, input, link))
	}
	if strings.TrimSpace(body) != "" {
		messages = append(messages, buildWecomMarkdownV2(input.Title, project.Title, project.Summary, body))
	}
	if len(messages) == 0 {
		messages = append(messages, buildWecomMarkdownV2(input.Title, project.Title, project.Summary, input.Summary))
	}
	return s.sendWebhookMessages(event, messages, project.TeamID)
}
