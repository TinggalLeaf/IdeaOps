package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var anySearchEndpoint = "https://api.anysearch.com/mcp"

type anySearchClient struct {
	endpoint    string
	apiKey      string
	client      *http.Client
	sessionID   string
	nextID      int
	initialized bool
}

type mcpResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func newAnySearchClient(config AIConfig) *anySearchClient {
	timeout := config.TimeoutSeconds
	if timeout < 5 || timeout > 180 {
		timeout = 60
	}
	return &anySearchClient{
		endpoint: anySearchEndpoint,
		apiKey:   config.SearchAPIKey,
		client:   &http.Client{Timeout: time.Duration(timeout) * time.Second},
	}
}

func (c *anySearchClient) initialize(ctx context.Context) error {
	_, headers, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "ideaops", "version": "1.0.0"},
	}, true)
	if err != nil {
		return err
	}
	c.sessionID = headers.Get("Mcp-Session-Id")
	_, _, err = c.request(ctx, "notifications/initialized", map[string]any{}, false)
	if err == nil {
		c.initialized = true
	}
	return err
}

func (c *anySearchClient) callTool(ctx context.Context, name string, arguments map[string]any) (string, error) {
	if !c.initialized {
		if err := c.initialize(ctx); err != nil {
			return "", fmt.Errorf("AnySearch MCP 初始化失败：%w", err)
		}
	}
	raw, _, err := c.request(ctx, "tools/call", map[string]any{
		"name": name, "arguments": arguments,
	}, true)
	if err != nil {
		return "", fmt.Errorf("AnySearch %s 调用失败：%w", name, err)
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent any  `json:"structuredContent"`
		IsError           bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", fmt.Errorf("AnySearch 返回了无法识别的工具响应")
	}
	var text strings.Builder
	for _, part := range result.Content {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	if text.Len() == 0 && result.StructuredContent != nil {
		encoded, _ := json.Marshal(result.StructuredContent)
		text.Write(encoded)
	}
	output := strings.TrimSpace(text.String())
	if result.IsError {
		return "", fmt.Errorf("AnySearch 工具错误：%s", output)
	}
	if output == "" {
		return "", fmt.Errorf("AnySearch 返回了空内容")
	}
	const maxRunes = 12000
	runes := []rune(output)
	if len(runes) > maxRunes {
		output = string(runes[:maxRunes]) + "\n…（检索内容已截断）"
	}
	return output, nil
}

func (c *anySearchClient) request(ctx context.Context, method string, params any, withID bool) (json.RawMessage, http.Header, error) {
	payload := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if withID {
		c.nextID++
		payload["id"] = c.nextID
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Anysearch-Client", "mcp/1.0.0")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := strings.TrimSpace(string(raw))
		if len(message) > 500 {
			message = message[:500]
		}
		return nil, resp.Header, fmt.Errorf("HTTP %d：%s", resp.StatusCode, message)
	}
	if !withID || len(bytes.TrimSpace(raw)) == 0 {
		return nil, resp.Header, nil
	}
	result, err := decodeMCPResponse(raw)
	if err != nil {
		return nil, resp.Header, err
	}
	if result.Error != nil {
		return nil, resp.Header, fmt.Errorf("MCP：%s", result.Error.Message)
	}
	return result.Result, resp.Header, nil
}

func decodeMCPResponse(raw []byte) (mcpResponse, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var result mcpResponse
		if err := json.Unmarshal(trimmed, &result); err != nil {
			return result, fmt.Errorf("MCP 响应格式无效")
		}
		return result, nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var result mcpResponse
		if err := json.Unmarshal([]byte(data), &result); err == nil && (result.Result != nil || result.Error != nil) {
			return result, nil
		}
	}
	return mcpResponse{}, fmt.Errorf("MCP 响应中没有有效结果")
}
