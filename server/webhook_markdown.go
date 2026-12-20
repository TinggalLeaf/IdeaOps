package main

import (
	"strings"
)

func sanitizeWebhookMarkdown(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	lines := strings.Split(value, "\n")
	result := make([]string, 0, len(lines))
	inFence := false
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			result = append(result, "    "+line)
			continue
		}
		if isWebhookTableRow(trimmed) && index+1 < len(lines) && isWebhookTableSeparator(lines[index+1]) {
			headers := splitWebhookTableRow(trimmed)
			index += 2
			for index < len(lines) && isWebhookTableRow(strings.TrimSpace(lines[index])) {
				cells := splitWebhookTableRow(strings.TrimSpace(lines[index]))
				if len(cells) > 0 && cells[0] != "" {
					result = append(result, "**"+cells[0]+"**")
				}
				for column := 1; column < len(headers) && column < len(cells); column++ {
					if headers[column] == "" || cells[column] == "" {
						continue
					}
					result = append(result, "• **"+headers[column]+"**："+cells[column])
				}
				result = append(result, "")
				index++
			}
			index--
			continue
		}
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			continue
		}
		if heading := strings.TrimLeft(trimmed, "#"); heading != trimmed && strings.HasPrefix(heading, " ") {
			result = append(result, "**"+strings.TrimSpace(heading)+"**")
			continue
		}
		for _, prefix := range []string{"- ", "* ", "+ "} {
			if strings.HasPrefix(trimmed, prefix) {
				indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
				line = indent + "• " + strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
				break
			}
		}
		result = append(result, line)
	}
	output := strings.Join(result, "\n")
	output = strings.ReplaceAll(output, "![", "[")
	output = strings.ReplaceAll(output, "~~", "")
	output = strings.ReplaceAll(output, "<br>", "\n")
	output = strings.ReplaceAll(output, "<br/>", "\n")
	return strings.TrimSpace(output)
}

func isWebhookTableRow(value string) bool {
	return len(value) >= 2 && strings.HasPrefix(value, "|") && strings.HasSuffix(value, "|") && strings.Count(value, "|") >= 2
}

func isWebhookTableSeparator(value string) bool {
	value = strings.TrimSpace(value)
	if !isWebhookTableRow(value) {
		return false
	}
	for _, cell := range splitWebhookTableRow(value) {
		cell = strings.NewReplacer("-", "", ":", "", " ", "").Replace(cell)
		if cell != "" {
			return false
		}
	}
	return true
}

func splitWebhookTableRow(value string) []string {
	value = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(value), "|"), "|")
	parts := strings.Split(value, "|")
	for index := range parts {
		parts[index] = strings.TrimSpace(parts[index])
	}
	return parts
}

func limitWebhookContent(value string) string {
	const limit = 3500
	if len([]byte(value)) <= limit {
		return value
	}
	cut := 0
	for index := range value {
		if index > limit {
			cut = index
			break
		}
	}
	truncated := value[:cut]
	if newline := strings.LastIndex(truncated, "\n"); newline > limit*2/3 {
		truncated = truncated[:newline]
	}
	if open := strings.LastIndex(truncated, "["); open >= 0 {
		link := truncated[open:]
		if strings.Contains(link, "](") && !strings.Contains(link, ")") {
			truncated = truncated[:open]
		}
	}
	truncated = strings.TrimSpace(truncated)
	if strings.Count(truncated, "**")%2 == 1 {
		truncated += "**"
	}
	if strings.Count(truncated, "`")%2 == 1 {
		truncated += "`"
	}
	if strings.Count(truncated, "<font") > strings.Count(truncated, "</font>") {
		truncated += "</font>"
	}
	return truncated + "\n\n…"
}

func sanitizeWebhookMarkdownV2(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	for {
		start := strings.Index(value, "<font")
		if start < 0 {
			break
		}
		end := strings.Index(value[start:], ">")
		if end < 0 {
			value = value[:start]
			break
		}
		value = value[:start] + value[start+end+1:]
	}
	value = strings.ReplaceAll(value, "</font>", "")
	value = strings.ReplaceAll(value, "![", "[")
	value = strings.ReplaceAll(value, "~~", "")
	value = strings.ReplaceAll(value, "<br>", "\n")
	value = strings.ReplaceAll(value, "<br/>", "\n")
	return strings.TrimSpace(value)
}

func limitWebhookContentV2(value string) string {
	const limit = 3800
	if len([]byte(value)) <= limit {
		return value
	}
	cut := 0
	for index := range value {
		if index > limit {
			cut = index
			break
		}
	}
	truncated := value[:cut]
	if newline := strings.LastIndex(truncated, "\n"); newline > limit*2/3 {
		truncated = truncated[:newline]
	}
	if open := strings.LastIndex(truncated, "["); open >= 0 {
		link := truncated[open:]
		if strings.Contains(link, "](") && !strings.Contains(link, ")") {
			truncated = truncated[:open]
		}
	}
	truncated = strings.TrimSpace(truncated)
	if strings.Count(truncated, "**")%2 == 1 {
		truncated += "**"
	}
	if strings.Count(truncated, "```")%2 == 1 {
		truncated += "\n```"
	}
	lines := strings.Split(truncated, "\n")
	inFence := false
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.Count(line, "`")%2 == 1 {
			lines[index] = line + "`"
		}
	}
	return strings.Join(lines, "\n") + "\n\n…"
}
