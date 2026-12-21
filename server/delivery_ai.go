package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const breakdownPrompt = `你是资深外包项目经理。把下面的项目资料拆解为可执行的需求条目与关联任务，供团队人工确认。

返回严格 JSON：
{"requirements":[{"title":"不超过30字的需求标题","body":"需求描述与范围","acceptanceCriteria":"可验证的验收条件，逐条列出","priority":"P0|P1|P2|P3|P4"}],"tasks":[{"requirementTitle":"对应需求的 title","title":"任务描述"}]}

要求：
- 优先级含义：P0 致命、立即处理；P1 严重、尽快处理；P2 中等、按计划优先处理；P3/P4 较低、可排期。按此标准定级，不滥用高优先级。
- 需求条目覆盖项目核心目标，验收条件必须可验证、可测试。
- 任务粒度适合单人 0.5–3 天完成，关联到对应需求标题。
- 不编造项目资料中没有依据的功能；信息不足时在 body 中标注"待确认"。
- 只返回 JSON，不输出其他内容。

项目标题：{{title}}
项目描述：{{description}}
现有需求：
{{requirements}}`

const testGenPrompt = `你是资深测试工程师。根据已确认需求与验收条件设计测试用例，供团队执行并留作验收证据。

返回严格 JSON：
{"cases":[{"requirementTitle":"对应需求的 title","title":"用例标题","steps":"前置条件与操作步骤","expected":"预期结果"}]}

要求：
- 每个需求至少覆盖一条正常路径用例，P0 需求补充一条异常路径用例。
- expected 必须引用验收条件中可核验的描述。
- 只返回 JSON，不输出其他内容。

项目标题：{{title}}
需求与验收条件：
{{requirements}}`

func (s *Server) runBreakdownJob(jobID, projectID string, actor User) {
	_, _ = s.db.Exec("UPDATE ai_jobs SET status='running' WHERE id=?", jobID)
	project, err := s.projectByID(projectID)
	var payload string
	if err == nil {
		payload, err = s.requestBreakdown(project)
	}
	if err == nil {
		err = s.applyBreakdownResult(project, payload, actor)
	}
	if err != nil {
		if project, projectErr := s.projectByID(projectID); projectErr == nil {
			s.addNotification("AI 需求拆解失败", project.Title+" · "+err.Error(), "status", false, projectID)
		}
	}
	s.finishAIJob(jobID, err)
}

func (s *Server) requestBreakdown(project Project) (string, error) {
	config := s.aiConfig()
	var existing strings.Builder
	for _, item := range mustRequirements(s, project.ID) {
		fmt.Fprintf(&existing, "- %s（%s）：%s\n", item.Title, item.Priority, item.AcceptanceCriteria)
	}
	prompt := renderPrompt(coalesce(strings.TrimSpace(config.BreakdownPrompt), breakdownPrompt), map[string]string{
		"title": project.Title, "description": project.Description, "requirements": existing.String(),
	}) + "\n只返回符合上述结构的 JSON。"
	content, err := s.chatCompletion(config, prompt)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Requirements []struct {
			Title              string `json:"title"`
			Body               string `json:"body"`
			AcceptanceCriteria string `json:"acceptanceCriteria"`
			Priority           string `json:"priority"`
		} `json:"requirements"`
		Tasks []struct {
			RequirementTitle string `json:"requirementTitle"`
			Title            string `json:"title"`
		} `json:"tasks"`
	}
	raw := extractJSON(content)
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || len(parsed.Requirements) == 0 {
		return "", fmt.Errorf("模型未返回有效的拆解 JSON，请检查 Prompt")
	}
	return raw, nil
}

func mustRequirements(s *Server, projectID string) []Requirement {
	items, _ := s.projectRequirements(projectID)
	return items
}

func (s *Server) applyBreakdownResult(project Project, payload string, actor User) error {
	if s.aiApprovalRequired() {
		id := fmt.Sprintf("ap-%d", time.Now().UnixNano())
		if _, err := s.db.Exec(`INSERT INTO approvals(id,project_id,kind,payload,status,requested_by,created_at)
			VALUES(?,?,?,?,'pending','AI 助手',?)`, id, project.ID, "requirement_breakdown", payload, nowStamp()); err != nil {
			return err
		}
		s.addNotification("AI 拆解草稿待审批", project.Title+" · 拆解结果默认草稿，需人工批准后生效", "status", false, project.ID)
		s.audit("AI 助手", "approval.pending", project.ID, "requirement_breakdown")
		_ = s.sendProjectEvent("approval_pending", project, wecomCardInput{
			Title: "AI 拆解草稿待审批", Summary: project.Title,
			Emphasis: &wecomEmphasis{Title: "待审批", Desc: "AI 结果默认为草稿"},
		}, "## 审批机制\n拆解结果需人工确认后才会创建需求与任务。")
		return nil
	}
	approval := Approval{ProjectID: project.ID, Kind: "requirement_breakdown", Payload: json.RawMessage(payload)}
	if err := s.applyApprovalPayload(project, approval, actor); err != nil {
		return err
	}
	s.setPipelineStage(project.ID, "breakdown")
	s.touchProject(project.ID)
	s.audit("AI 助手", "breakdown.applied", project.ID, "自动生效（未启用审批）")
	s.addNotification("AI 需求拆解完成", project.Title, "status", false, project.ID)
	return nil
}

func (s *Server) runTestGenJob(jobID, projectID string, actor User) {
	_, _ = s.db.Exec("UPDATE ai_jobs SET status='running' WHERE id=?", jobID)
	project, err := s.projectByID(projectID)
	var payload string
	if err == nil {
		payload, err = s.requestTestCases(project)
	}
	if err == nil {
		err = s.applyTestGenResult(project, payload, actor)
	}
	if err != nil {
		if project, projectErr := s.projectByID(projectID); projectErr == nil {
			s.addNotification("AI 测试用例生成失败", project.Title+" · "+err.Error(), "status", false, projectID)
		}
	}
	s.finishAIJob(jobID, err)
}

func (s *Server) requestTestCases(project Project) (string, error) {
	config := s.aiConfig()
	var existing strings.Builder
	for _, item := range mustRequirements(s, project.ID) {
		fmt.Fprintf(&existing, "- %s（%s）\n  验收条件：%s\n", item.Title, item.Priority, item.AcceptanceCriteria)
	}
	prompt := renderPrompt(coalesce(strings.TrimSpace(config.TestGenPrompt), testGenPrompt), map[string]string{
		"title": project.Title, "requirements": existing.String(),
	}) + "\n只返回符合上述结构的 JSON。"
	content, err := s.chatCompletion(config, prompt)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Cases []struct {
			RequirementTitle string `json:"requirementTitle"`
			Title            string `json:"title"`
			Steps            string `json:"steps"`
			Expected         string `json:"expected"`
		} `json:"cases"`
	}
	raw := extractJSON(content)
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || len(parsed.Cases) == 0 {
		return "", fmt.Errorf("模型未返回有效的测试用例 JSON，请检查 Prompt")
	}
	return raw, nil
}

func (s *Server) applyTestGenResult(project Project, payload string, actor User) error {
	if s.aiApprovalRequired() {
		id := fmt.Sprintf("ap-%d", time.Now().UnixNano())
		if _, err := s.db.Exec(`INSERT INTO approvals(id,project_id,kind,payload,status,requested_by,created_at)
			VALUES(?,?,?,?,'pending','AI 助手',?)`, id, project.ID, "test_generation", payload, nowStamp()); err != nil {
			return err
		}
		s.addNotification("AI 测试用例草稿待审批", project.Title+" · 需人工批准后生效", "status", false, project.ID)
		s.audit("AI 助手", "approval.pending", project.ID, "test_generation")
		return nil
	}
	approval := Approval{ProjectID: project.ID, Kind: "test_generation", Payload: json.RawMessage(payload)}
	if err := s.applyApprovalPayload(project, approval, actor); err != nil {
		return err
	}
	s.setPipelineStage(project.ID, "testing")
	s.touchProject(project.ID)
	s.audit("AI 助手", "testgen.applied", project.ID, "自动生效（未启用审批）")
	s.addNotification("AI 测试用例已生成", project.Title, "status", false, project.ID)
	return nil
}
