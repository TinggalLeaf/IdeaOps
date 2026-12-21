"use client";

import type {
  AIJob,
  AISettings,
  AISettingsInput,
  AppState,
  AuditLog,
  UserRole,
  WorkspaceSettings,
} from "./ideaops-types";

import * as React from "react";

import { DataTable, RankedBars } from "./ideaops-charts";
import { Avatar, EmptyState, Icon, PageHeader, Panel } from "./ideaops-ui";

import { actionRanking } from "@/lib/analytics";

const ACTION_LABELS: Record<string, string> = {
  "auth.login": "登录",
  "project.create": "创建项目",
  "project.update": "更新项目",
  "project.delete": "删除项目",
  "project.status": "更新状态",
  "project.analyze": "AI 分析",
  "project.analyze.failed": "AI 分析失败",
  "comment.create": "发布评论",
  "comment.update": "修改评论",
  "comment.delete": "删除评论",
  "comment.ai.reply": "AI 评论回复",
  "comment.ai.reply.failed": "AI 回复失败",
  "comment.ai.delete": "删除 AI 回复",
  "repo.file.create": "新建项目文件",
  "repo.file.update": "修改项目文件",
  "repo.folder.create": "新建项目文件夹",
  "repo.path.delete": "删除项目路径",
  "document.save": "保存文档",
  "document.generate": "生成文档",
  "document.generate.queued": "触发文档生成",
  "user.create": "创建成员",
  "user.update": "更新成员",
  "user.teams.update": "调整用户团队",
  "workspace.update": "更新工作区",
  "ai.update": "更新 AI 设置",
  "ai.test": "测试 AI 连接",
  "webhook.update": "更新集成",
  "upload.create": "上传图片",
  __other__: "其他",
};

function SettingToggle({
  checked,
  label,
  description,
  onChange,
}: {
  checked: boolean;
  label: string;
  description?: string;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="setting-toggle">
      <span>
        <strong>{label}</strong>
        {description ? <small>{description}</small> : null}
      </span>
      <input
        checked={checked}
        type="checkbox"
        onChange={(event) => onChange(event.target.checked)}
      />
      <i aria-hidden="true">
        <b />
      </i>
    </label>
  );
}

const JOB_STATUS: Record<AIJob["status"], string> = {
  queued: "等待执行",
  running: "正在执行",
  succeeded: "已完成",
  failed: "失败",
};

export function Integrations({
  state,
  onSave,
  onTest,
  onSaveAI,
  onTestAI,
  onListModels,
  onSaveWorkspace,
  onToast,
}: {
  state: AppState;
  onSave: (
    url: string,
    enabled: boolean,
    events: string[],
    appUrl: string,
  ) => Promise<void>;
  onTest: () => Promise<void>;
  onSaveAI: (input: AISettingsInput) => Promise<AISettings>;
  onTestAI: (
    input: AISettingsInput,
  ) => Promise<{ latencyMs: number; model: string }>;
  onListModels: (input: AISettingsInput) => Promise<string[]>;
  onSaveWorkspace: (input: WorkspaceSettings) => Promise<void>;
  onToast: (message: string, tone?: "success" | "error" | "info") => void;
}) {
  const [section, setSection] = React.useState<
    "ai" | "workspace" | "webhook" | "jobs"
  >("ai");
  const [ai, setAI] = React.useState<AISettings>(state.ai);
  const [apiKey, setAPIKey] = React.useState("");
  const [clearApiKey, setClearAPIKey] = React.useState(false);
  const [searchApiKey, setSearchApiKey] = React.useState("");
  const [clearSearchApiKey, setClearSearchApiKey] = React.useState(false);
  const [models, setModels] = React.useState<string[]>([]);
  const [workspace, setWorkspace] = React.useState(state.workspace);
  const [url, setUrl] = React.useState(state.webhookUrl);
  const [appUrl, setAppUrl] = React.useState(state.webhookAppUrl);
  const [enabled, setEnabled] = React.useState(state.webhookEnabled);
  const [events, setEvents] = React.useState(state.webhookEvents);
  const [busy, setBusy] = React.useState<string | null>(null);
  const [testResult, setTestResult] = React.useState<{
    ok: boolean;
    text: string;
  } | null>(null);

  const updateAI = <K extends keyof AISettings>(
    key: K,
    value: AISettings[K],
  ) => {
    setAI((current) => ({ ...current, [key]: value }));
    setTestResult(null);
  };
  const aiInput = (): AISettingsInput => ({
    ...ai,
    apiKey,
    clearApiKey,
    searchApiKey,
    clearSearchApiKey,
  });
  const run = async (key: string, task: () => Promise<void>) => {
    setBusy(key);
    try {
      await task();
    } catch (error) {
      onToast(error instanceof Error ? error.message : "操作失败", "error");
      throw error;
    } finally {
      setBusy(null);
    }
  };
  const runSafe = (key: string, task: () => Promise<void>) => {
    void run(key, task).catch(() => undefined);
  };
  const eventOptions = [
    {
      id: "new_idea",
      label: "新建项目",
      description: "项目创建后立即推送负责人、团队与摘要",
    },
    {
      id: "status_change",
      label: "全部状态变更",
      description: "想法、分析、开发、完成和暂停之间发生变化时推送",
    },
    {
      id: "comment_create",
      label: "新评论",
      description: "成员发布项目讨论时推送",
    },
    {
      id: "ai_analysis",
      label: "智能分析完成",
      description: "AI 完成可行性分析并生成建议时推送",
    },
    {
      id: "ai_score",
      label: "AI 评分变更",
      description: "分析导致项目评分发生变化时推送",
    },
    {
      id: "ai_reply",
      label: "AI 评论回复",
      description: "@AI 完成讨论回复时推送",
    },
    {
      id: "document_update",
      label: "文档版本更新",
      description: "AI 生成新文档版本时推送",
    },
    {
      id: "design_update",
      label: "设计文档更新",
      description: "设计阶段的文档被手动保存或 AI 更新时推送",
    },
    {
      id: "project_graduate",
      label: "转入正式开发",
      description: "设计定稿、项目转入正式开发时推送",
    },
    {
      id: "project_delete",
      label: "项目删除",
      description: "项目被删除、数据清除时推送",
    },
    {
      id: "delivery_update",
      label: "交付与需求动态",
      description: "需求录入、交付包生成时推送",
    },
    {
      id: "acceptance_update",
      label: "客户验收结果",
      description: "交付被客户通过或驳回时推送",
    },
    {
      id: "change_order",
      label: "需求变更单",
      description: "发起或确认需求变更单时推送",
    },
    {
      id: "approval_pending",
      label: "AI 草稿待审批",
      description: "AI 结果等待人工审批时推送",
    },
    {
      id: "repo_update",
      label: "项目文件变更",
      description: "成员或 Agent 新建、修改、删除文件与文件夹时推送",
    },
  ];
  const sections = [
    {
      id: "ai" as const,
      label: "AI 服务",
      icon: "spark" as const,
      description: "模型、参数与自动化",
    },
    {
      id: "workspace" as const,
      label: "工作区",
      icon: "settings" as const,
      description: "通用能力与限制",
    },
    {
      id: "webhook" as const,
      label: "消息集成",
      icon: "message" as const,
      description: "企业微信机器人",
    },
    {
      id: "jobs" as const,
      label: "AI 任务",
      icon: "activity" as const,
      description: "运行状态与错误",
    },
  ];

  return (
    <div className="screen">
      <PageHeader
        description="集中管理工作区、模型服务和消息通知。所有修改保存后立即生效。"
        eyebrow="管理面板"
        title="系统设置"
      />
      <div className="settings-shell">
        <nav aria-label="设置分类" className="settings-nav">
          {sections.map((item) => (
            <button
              key={item.id}
              aria-current={section === item.id ? "page" : undefined}
              className={section === item.id ? "active" : ""}
              type="button"
              onClick={() => setSection(item.id)}
            >
              <Icon name={item.icon} size={17} />
              <span>
                <strong>{item.label}</strong>
                <small>{item.description}</small>
              </span>
              <Icon name="chevron" size={14} />
            </button>
          ))}
        </nav>
        <div className="settings-content">
          {section === "ai" ? (
            <>
              <Panel
                action={
                  <span
                    className={`status-pill ${ai.enabled ? "online" : "offline"}`}
                  >
                    <i />
                    {ai.enabled ? "服务已启用" : "服务已停用"}
                  </span>
                }
                icon="spark"
                subtitle="兼容 OpenAI Chat Completions，可连接 OpenAI、DeepSeek、通义、本地模型等"
                title="AI 服务连接"
              >
                <SettingToggle
                  checked={ai.enabled}
                  description="停用后不会发起任何模型请求，已有分析结果和文档保留"
                  label="启用 AI 服务"
                  onChange={(value) => updateAI("enabled", value)}
                />
                <div className="form-grid two">
                  <div className="field span-2">
                    <label htmlFor="ai-base-url">API 地址</label>
                    <input
                      id="ai-base-url"
                      inputMode="url"
                      placeholder="https://api.openai.com/v1"
                      value={ai.baseUrl}
                      onChange={(event) =>
                        updateAI("baseUrl", event.target.value)
                      }
                    />
                    <small>
                      支持填写到 /v1，也可以直接填写完整的 /chat/completions
                      地址。
                    </small>
                  </div>
                  <div className="field">
                    <label htmlFor="ai-api-key">API Key</label>
                    <input
                      autoComplete="new-password"
                      id="ai-api-key"
                      placeholder={
                        ai.apiKeyConfigured
                          ? "已保存，留空则保持不变"
                          : "sk-..."
                      }
                      type="password"
                      value={apiKey}
                      onChange={(event) => {
                        setAPIKey(event.target.value);
                        setClearAPIKey(false);
                        setTestResult(null);
                      }}
                    />
                    {ai.apiKeyConfigured ? (
                      <label className="inline-check">
                        <input
                          checked={clearApiKey}
                          type="checkbox"
                          onChange={(event) => {
                            setClearAPIKey(event.target.checked);
                            if (event.target.checked) setAPIKey("");
                          }}
                        />
                        保存时清除已存密钥
                      </label>
                    ) : null}
                  </div>
                  <div className="field">
                    <div className="field-label-row">
                      <label htmlFor="ai-model">模型名称</label>
                      <button
                        className="link-button"
                        disabled={busy !== null || !ai.baseUrl}
                        type="button"
                        onClick={() =>
                          runSafe("ai-models", async () => {
                            const items = await onListModels(aiInput());

                            setModels(items);
                            if (!ai.model && items.length > 0)
                              updateAI("model", items[0]);
                            onToast(`已获取 ${items.length} 个可用模型`);
                          })
                        }
                      >
                        <Icon name="refresh" size={12} />
                        {busy === "ai-models" ? "拉取中…" : "拉取模型列表"}
                      </button>
                    </div>
                    <input
                      id="ai-model"
                      list="ai-model-options"
                      placeholder="gpt-4o-mini"
                      value={ai.model}
                      onChange={(event) =>
                        updateAI("model", event.target.value)
                      }
                    />
                    <datalist id="ai-model-options">
                      {models.map((model) => (
                        <option key={model} value={model} />
                      ))}
                    </datalist>
                    {models.length > 0 ? (
                      <small>
                        已加载 {models.length} 个模型，可选择或继续手动输入。
                      </small>
                    ) : null}
                  </div>
                  <div className="field">
                    <label htmlFor="ai-temperature">Temperature</label>
                    <input
                      id="ai-temperature"
                      max="2"
                      min="0"
                      step="0.1"
                      type="number"
                      value={ai.temperature}
                      onChange={(event) =>
                        updateAI("temperature", Number(event.target.value))
                      }
                    />
                  </div>
                  <div className="field">
                    <label htmlFor="ai-max-tokens">最大输出 Token</label>
                    <input
                      id="ai-max-tokens"
                      max="32768"
                      min="128"
                      type="number"
                      value={ai.maxTokens}
                      onChange={(event) =>
                        updateAI("maxTokens", Number(event.target.value))
                      }
                    />
                  </div>
                  <div className="field">
                    <label htmlFor="ai-timeout">请求超时（秒）</label>
                    <input
                      id="ai-timeout"
                      max="180"
                      min="5"
                      type="number"
                      value={ai.timeoutSeconds}
                      onChange={(event) =>
                        updateAI("timeoutSeconds", Number(event.target.value))
                      }
                    />
                  </div>
                </div>
                <div className="field">
                  <label htmlFor="ai-system-prompt">系统 Prompt</label>
                  <textarea
                    id="ai-system-prompt"
                    rows={3}
                    value={ai.systemPrompt}
                    onChange={(event) =>
                      updateAI("systemPrompt", event.target.value)
                    }
                  />
                </div>
                {testResult ? (
                  <p
                    className={`connection-result ${testResult.ok ? "success" : "error"}`}
                    role="status"
                  >
                    <Icon
                      name={testResult.ok ? "checkCircle" : "alert"}
                      size={16}
                    />
                    {testResult.text}
                  </p>
                ) : null}
                <div className="form-actions">
                  <button
                    className="btn btn-outline"
                    disabled={busy !== null}
                    type="button"
                    onClick={() => {
                      setTestResult(null);
                      runSafe("ai-test", async () => {
                        try {
                          const result = await onTestAI(aiInput());

                          setTestResult({
                            ok: true,
                            text: `连接成功 · ${result.model} · ${result.latencyMs}ms`,
                          });
                        } catch (error) {
                          setTestResult({
                            ok: false,
                            text:
                              error instanceof Error
                                ? error.message
                                : "连接失败",
                          });
                          throw error;
                        }
                      });
                    }}
                  >
                    <Icon name="activity" size={15} />
                    {busy === "ai-test" ? "正在测试…" : "测试当前配置"}
                  </button>
                  <button
                    className="btn btn-primary"
                    disabled={busy !== null}
                    type="button"
                    onClick={() =>
                      runSafe("ai-save", async () => {
                        const saved = await onSaveAI(aiInput());

                        setAI(saved);
                        setAPIKey("");
                        setClearAPIKey(false);
                        setSearchApiKey("");
                        setClearSearchApiKey(false);
                      })
                    }
                  >
                    <Icon name="check" size={15} />
                    {busy === "ai-save" ? "保存中…" : "保存 AI 配置"}
                  </button>
                </div>
              </Panel>
              <Panel
                action={
                  <span
                    className={`status-pill ${ai.searchApiKeyConfigured ? "online" : "offline"}`}
                  >
                    <i />
                    {ai.searchApiKeyConfigured ? "密钥已配置" : "未配置密钥"}
                  </span>
                }
                icon="spark"
                subtitle="让 @AI 根据完整项目上下文自主搜索并读取外部资料"
                title="AnySearch 搜索 Agent"
              >
                <SettingToggle
                  checked={ai.searchEnabled}
                  description="启用后，配置密钥的 @AI 回复可按需调用 search 和 extract 工具"
                  label="启用 Agent 联网检索"
                  onChange={(value) => updateAI("searchEnabled", value)}
                />
                <div className="form-grid two">
                  <div className="field">
                    <label htmlFor="anysearch-endpoint">MCP 服务地址</label>
                    <input
                      readOnly
                      id="anysearch-endpoint"
                      value="https://api.anysearch.com/mcp"
                    />
                    <small>使用 AnySearch Streamable HTTP MCP。</small>
                  </div>
                  <div className="field">
                    <label htmlFor="anysearch-api-key">AnySearch API Key</label>
                    <input
                      autoComplete="new-password"
                      id="anysearch-api-key"
                      placeholder={
                        ai.searchApiKeyConfigured
                          ? "已保存，留空则保持不变"
                          : "as_sk_..."
                      }
                      type="password"
                      value={searchApiKey}
                      onChange={(event) => {
                        setSearchApiKey(event.target.value);
                        setClearSearchApiKey(false);
                      }}
                    />
                    {ai.searchApiKeyConfigured ? (
                      <label className="inline-check">
                        <input
                          checked={clearSearchApiKey}
                          type="checkbox"
                          onChange={(event) => {
                            setClearSearchApiKey(event.target.checked);
                            if (event.target.checked) setSearchApiKey("");
                          }}
                        />
                        保存时清除已存密钥
                      </label>
                    ) : null}
                  </div>
                </div>
                <div className="form-actions">
                  <button
                    className="btn btn-primary"
                    disabled={busy !== null}
                    type="button"
                    onClick={() =>
                      runSafe("ai-save", async () => {
                        const saved = await onSaveAI(aiInput());

                        setAI(saved);
                        setSearchApiKey("");
                        setClearSearchApiKey(false);
                      })
                    }
                  >
                    <Icon name="check" size={15} />
                    保存搜索 Agent 配置
                  </button>
                </div>
              </Panel>
              <Panel
                icon="bolt"
                subtitle="控制模型在项目工作流中的触发方式"
                title="自动化与 Prompt"
              >
                <div className="toggle-grid">
                  <SettingToggle
                    checked={ai.autoAnalyze}
                    description="新项目创建后自动进行可行性分析"
                    label="自动分析新项目"
                    onChange={(value) => updateAI("autoAnalyze", value)}
                  />
                  <SettingToggle
                    checked={ai.commentReply}
                    description="仅当评论包含 @AI 时结合完整项目资料生成回复"
                    label="@AI 评论回复"
                    onChange={(value) => updateAI("commentReply", value)}
                  />
                  <SettingToggle
                    checked={ai.autoDocument}
                    description="按工作区间隔，为有新讨论的项目生成文档"
                    label="定时增量文档"
                    onChange={(value) => updateAI("autoDocument", value)}
                  />
                </div>
                <div className="field">
                  <label htmlFor="analysis-prompt">可行性分析 Prompt</label>
                  <textarea
                    id="analysis-prompt"
                    rows={7}
                    value={ai.analysisPrompt}
                    onChange={(event) =>
                      updateAI("analysisPrompt", event.target.value)
                    }
                  />
                  <small>
                    支持 {"{{title}}"}、{"{{description}}"}、{"{{tags}}"}
                    。需要求模型返回 score、label、comment；comment 使用 GitHub
                    风格 Markdown。
                  </small>
                </div>
                <div className="field">
                  <label htmlFor="document-prompt">文档生成 Prompt</label>
                  <textarea
                    id="document-prompt"
                    rows={7}
                    value={ai.documentPrompt}
                    onChange={(event) =>
                      updateAI("documentPrompt", event.target.value)
                    }
                  />
                  <small>
                    支持 {"{{title}}"}、{"{{description}}"}、{"{{oldDocument}}"}
                    、{"{{discussion}}"}。content 使用工程化 Markdown
                    结构，summary 为简短摘要。
                  </small>
                </div>
                <div className="field">
                  <label htmlFor="design-document-prompt">
                    设计文档生成 Prompt
                  </label>
                  <textarea
                    id="design-document-prompt"
                    rows={7}
                    value={ai.designDocumentPrompt}
                    onChange={(event) =>
                      updateAI("designDocumentPrompt", event.target.value)
                    }
                  />
                  <small>
                    用于设计阶段：可行性分析、需求与功能设计（新增 / 修改 /
                    移除）。占位符与文档 Prompt 相同。
                  </small>
                </div>
                <div className="field">
                  <label htmlFor="breakdown-prompt">AI 需求拆解 Prompt</label>
                  <textarea
                    id="breakdown-prompt"
                    rows={7}
                    value={ai.breakdownPrompt}
                    onChange={(event) =>
                      updateAI("breakdownPrompt", event.target.value)
                    }
                  />
                  <small>
                    支持 {"{{title}}"}、{"{{description}}"}、
                    {"{{requirements}}"}，输出需求条目与关联任务 JSON。
                  </small>
                </div>
                <div className="field">
                  <label htmlFor="testgen-prompt">AI 测试用例 Prompt</label>
                  <textarea
                    id="testgen-prompt"
                    rows={7}
                    value={ai.testGenPrompt}
                    onChange={(event) =>
                      updateAI("testGenPrompt", event.target.value)
                    }
                  />
                  <small>
                    支持 {"{{title}}"}、{"{{requirements}}"}，输出测试用例
                    JSON。
                  </small>
                </div>
                <div className="field">
                  <label className="toggle-row" aria-label="AI 结果需要人工审批">
                    <input
                      checked={ai.approvalRequired}
                      id="approval-required"
                      type="checkbox"
                      onChange={(event) =>
                        updateAI("approvalRequired", event.target.checked)
                      }
                    />
                    <span>
                      <strong>AI 结果需要人工审批</strong>
                      <small>
                        开启后，AI 拆解需求与生成测试用例的结果默认是草稿，
                        需人工批准后才会生效。
                      </small>
                    </span>
                  </label>
                </div>
                <div className="form-actions">
                  <button
                    className="btn btn-primary"
                    disabled={busy !== null}
                    type="button"
                    onClick={() =>
                      runSafe("ai-save", async () => {
                        const saved = await onSaveAI(aiInput());

                        setAI(saved);
                        setAPIKey("");
                        setClearAPIKey(false);
                        setSearchApiKey("");
                        setClearSearchApiKey(false);
                      })
                    }
                  >
                    <Icon name="check" size={15} />
                    保存自动化设置
                  </button>
                </div>
              </Panel>
            </>
          ) : null}

          {section === "workspace" ? (
            <Panel
              icon="settings"
              subtitle="名称会同步到导航与登录后的工作区"
              title="工作区与功能限制"
            >
              <div className="form-grid two">
                <div className="field">
                  <label htmlFor="workspace-name">工作区名称</label>
                  <input
                    id="workspace-name"
                    maxLength={40}
                    value={workspace.name}
                    onChange={(event) =>
                      setWorkspace({ ...workspace, name: event.target.value })
                    }
                  />
                </div>
                <div className="field">
                  <label htmlFor="upload-max">图片上传上限（MB）</label>
                  <input
                    id="upload-max"
                    max="100"
                    min="1"
                    type="number"
                    value={workspace.uploadMaxMB}
                    onChange={(event) =>
                      setWorkspace({
                        ...workspace,
                        uploadMaxMB: Number(event.target.value),
                      })
                    }
                  />
                </div>
                <div className="field span-2">
                  <label htmlFor="session-hours">登录有效期（小时）</label>
                  <input
                    id="session-hours"
                    max="720"
                    min="1"
                    type="number"
                    value={workspace.sessionHours}
                    onChange={(event) =>
                      setWorkspace({
                        ...workspace,
                        sessionHours: Number(event.target.value),
                      })
                    }
                  />
                  <small>
                    范围为 1–720
                    小时，影响新签发的令牌；改密或重置密码会立即撤销旧令牌。
                  </small>
                </div>
                <div className="field span-2">
                  <label htmlFor="workspace-description">工作区描述</label>
                  <input
                    id="workspace-description"
                    maxLength={160}
                    value={workspace.description}
                    onChange={(event) =>
                      setWorkspace({
                        ...workspace,
                        description: event.target.value,
                      })
                    }
                  />
                </div>
                <div className="field span-2">
                  <label htmlFor="document-interval">
                    系统统一自动文档 Cron 间隔（分钟）
                  </label>
                  <input
                    id="document-interval"
                    max="43200"
                    min="1"
                    type="number"
                    value={workspace.documentIntervalMinutes}
                    onChange={(event) =>
                      setWorkspace({
                        ...workspace,
                        documentIntervalMinutes: Number(event.target.value),
                      })
                    }
                  />
                  <small>
                    团队默认继承此设置，项目默认继承团队；也可分别覆盖。仅在 AI
                    服务和“定时增量文档”同时启用时执行。
                  </small>
                </div>
              </div>
              <SettingToggle
                checked={workspace.allowMemberProjectCreate}
                description="关闭后，只有管理员可以创建项目；已有项目权限不受影响"
                label="允许普通成员创建项目"
                onChange={(value) =>
                  setWorkspace({
                    ...workspace,
                    allowMemberProjectCreate: value,
                  })
                }
              />

              <div className="field">
                <label className="toggle-row" aria-label="登录失败要求图形验证码">
                  <input
                    checked={workspace.captchaEnabled}
                    type="checkbox"
                    onChange={(event) =>
                      setWorkspace({
                        ...workspace,
                        captchaEnabled: event.target.checked,
                      })
                    }
                  />
                  <span>
                    <strong>登录失败要求图形验证码</strong>
                    <small>
                      首次登录失败后，再次尝试需要输入图形验证码；与登录限流叠加防护暴力破解。
                    </small>
                  </span>
                </label>
              </div>
              {workspace.captchaEnabled ? (
                <div className="form-grid two">
                  <div className="field">
                    <label htmlFor="captcha-length">字符长度</label>
                    <input
                      id="captcha-length"
                      max={8}
                      min={4}
                      type="number"
                      value={workspace.captchaLength}
                      onChange={(event) =>
                        setWorkspace({
                          ...workspace,
                          captchaLength: Number(event.target.value),
                        })
                      }
                    />
                  </div>
                  <div className="field">
                    <label htmlFor="captcha-lines">干扰线</label>
                    <select
                      id="captcha-lines"
                      value={workspace.captchaLines}
                      onChange={(event) =>
                        setWorkspace({
                          ...workspace,
                          captchaLines: Number(event.target.value),
                        })
                      }
                    >
                      <option value={0}>无干扰线</option>
                      <option value={2}>曲线</option>
                      <option value={4}>波浪线</option>
                      <option value={8}>空心线</option>
                      <option value={14}>全部组合</option>
                    </select>
                  </div>
                  <div className="field">
                    <label htmlFor="captcha-width">图片宽度（px）</label>
                    <input
                      id="captcha-width"
                      max={400}
                      min={200}
                      type="number"
                      value={workspace.captchaWidth}
                      onChange={(event) =>
                        setWorkspace({
                          ...workspace,
                          captchaWidth: Number(event.target.value),
                        })
                      }
                    />
                  </div>
                  <div className="field">
                    <label htmlFor="captcha-height">图片高度（px）</label>
                    <input
                      id="captcha-height"
                      max={120}
                      min={60}
                      type="number"
                      value={workspace.captchaHeight}
                      onChange={(event) =>
                        setWorkspace({
                          ...workspace,
                          captchaHeight: Number(event.target.value),
                        })
                      }
                    />
                  </div>
                  <div className="field span-2">
                    <label htmlFor="captcha-noise">噪点数量（0–200）</label>
                    <input
                      id="captcha-noise"
                      max={200}
                      min={0}
                      type="number"
                      value={workspace.captchaNoise}
                      onChange={(event) =>
                        setWorkspace({
                          ...workspace,
                          captchaNoise: Number(event.target.value),
                        })
                      }
                    />
                    <small>
                      字符集已剔除易混淆的 0/o/1/l/i；噪点和干扰线越多越难识别，请按实际体验调整。
                    </small>
                  </div>
                </div>
              ) : null}
              <div className="form-actions">
                <button
                  className="btn btn-primary"
                  disabled={busy !== null || !workspace.name.trim()}
                  type="button"
                  onClick={() =>
                    runSafe("workspace", () => onSaveWorkspace(workspace))
                  }
                >
                  <Icon name="check" size={15} />
                  {busy === "workspace" ? "保存中…" : "保存工作区设置"}
                </button>
              </div>
            </Panel>
          ) : null}

          {section === "webhook" ? (
            <Panel
              icon="message"
              subtitle="将关键项目进展推送到企业微信群机器人"
              title="企业微信 Webhook"
            >
              <SettingToggle
                checked={enabled}
                label="启用消息推送"
                onChange={setEnabled}
              />
              <div className="field">
                <label htmlFor="webhook-url">Webhook 地址</label>
                <input
                  id="webhook-url"
                  placeholder="https://qyapi.weixin.qq.com/..."
                  value={url}
                  onChange={(event) => setUrl(event.target.value)}
                />
              </div>
              <div className="field">
                <label htmlFor="webhook-app-url">工作区访问地址（可选）</label>
                <input
                  id="webhook-app-url"
                  inputMode="url"
                  placeholder="https://ideaops.example.com"
                  value={appUrl}
                  onChange={(event) => setAppUrl(event.target.value)}
                />
                <small>
                  填写后，AI 分析、文档和状态卡片会带“查看项目详情”链接。
                </small>
              </div>
              <div className="webhook-format-note">
                <Icon name="file" size={17} />
                <div>
                  <strong>企业微信 Markdown 卡片</strong>
                  <p>
                    使用标题、加粗、引用、字体颜色、行内代码和项目链接。AI
                    评分会根据分数显示不同颜色。
                  </p>
                </div>
              </div>
              <fieldset className="event-options">
                <legend>推送事件</legend>
                {eventOptions.map((event) => (
                  <label key={event.id} className="check-option">
                    <input
                      checked={events.includes(event.id)}
                      type="checkbox"
                      onChange={() =>
                        setEvents((current) =>
                          current.includes(event.id)
                            ? current.filter((item) => item !== event.id)
                            : [...current, event.id],
                        )
                      }
                    />
                    <span className="check-mark">
                      <Icon name="check" size={12} />
                    </span>
                    <span>
                      <strong>{event.label}</strong>
                      <small>{event.description}</small>
                    </span>
                  </label>
                ))}
              </fieldset>
              <div className="form-actions">
                <button
                  className="btn btn-outline"
                  disabled={busy !== null}
                  type="button"
                  onClick={() => runSafe("webhook-test", onTest)}
                >
                  <Icon name="send" size={15} />
                  {busy === "webhook-test" ? "发送中…" : "发送测试消息"}
                </button>
                <button
                  className="btn btn-primary"
                  disabled={busy !== null}
                  type="button"
                  onClick={() =>
                    runSafe("webhook", () =>
                      onSave(url, enabled, events, appUrl),
                    )
                  }
                >
                  <Icon name="check" size={15} />
                  保存消息配置
                </button>
              </div>
            </Panel>
          ) : null}

          {section === "jobs" ? (
            <Panel
              icon="activity"
              subtitle="保留最近 30 次 AI 分析、评论回复与文档任务"
              title="AI 任务记录"
            >
              {state.aiJobs.length === 0 ? (
                <EmptyState
                  description="执行 AI 分析或文档生成后，任务状态会显示在这里。"
                  icon="spark"
                  title="还没有 AI 任务"
                />
              ) : (
                <div className="job-list">
                  {state.aiJobs.map((job) => (
                    <article
                      key={job.id}
                      className={`job-row job-${job.status}`}
                    >
                      <span className="job-icon">
                        <Icon
                          name={
                            job.kind === "document"
                              ? "file"
                              : job.kind === "comment"
                                ? "message"
                                : "spark"
                          }
                          size={16}
                        />
                      </span>
                      <div>
                        <strong>
                          {job.projectTitle || "已删除项目"} ·{" "}
                          {job.kind === "analysis"
                            ? "可行性分析"
                            : job.kind === "comment"
                              ? "评论回复"
                              : "文档生成"}
                        </strong>
                        <small>
                          {job.createdAt}
                          {job.completedAt ? ` → ${job.completedAt}` : ""}
                        </small>
                        {job.error ? <p>{job.error}</p> : null}
                      </div>
                      <span
                        className={`status-pill ${job.status === "succeeded" ? "online" : job.status === "failed" ? "offline" : ""}`}
                      >
                        {JOB_STATUS[job.status]}
                      </span>
                    </article>
                  ))}
                </div>
              )}
            </Panel>
          ) : null}
        </div>
      </div>
    </div>
  );
}

export function AuditLogs({ logs }: { logs: AuditLog[] }) {
  const ranking = React.useMemo(
    () =>
      actionRanking(logs).map((item) => ({
        ...item,
        label: ACTION_LABELS[item.key] ?? item.key,
      })),
    [logs],
  );

  return (
    <div className="screen">
      <PageHeader
        description="追踪登录、项目和配置变更，便于审计与排查问题。"
        eyebrow="管理面板"
        title="系统日志"
      />
      <div className="logs-layout">
        <Panel
          icon="chart"
          subtitle={`共 ${logs.length} 条记录`}
          table={
            <DataTable
              caption="各操作类型的记录数"
              columns={[
                { key: "action", label: "操作类型" },
                { key: "count", label: "次数", numeric: true },
              ]}
              rows={ranking.map((item) => ({
                action: item.label,
                count: item.value,
              }))}
            />
          }
          title="操作类型分布"
        >
          <RankedBars emptyLabel="暂无操作记录" items={ranking} unit="次" />
        </Panel>
        <Panel
          className="panel-grow"
          icon="history"
          subtitle="按时间倒序"
          title="最近操作"
        >
          {logs.length === 0 ? (
            <EmptyState
              description="团队成员开始使用后，操作会显示在这里。"
              icon="clock"
              title="还没有操作记录"
            />
          ) : (
            <ul className="audit-list">
              {logs.map((log) => (
                <li key={log.id}>
                  <span className="audit-icon">
                    <Icon name="shield" size={15} />
                  </span>
                  <div className="audit-main">
                    <strong>{ACTION_LABELS[log.action] ?? log.action}</strong>
                    <span>{log.detail || log.target}</span>
                  </div>
                  <span className="audit-actor">{log.actor}</span>
                  <time>{log.createdAt}</time>
                </li>
              ))}
            </ul>
          )}
        </Panel>
      </div>
    </div>
  );
}

export function Members({
  state,
  onAdd,
  onToggle,
  onReset,
  onRole,
  onToast,
}: {
  state: AppState;
  onAdd: (
    name: string,
    email: string,
    password: string,
    role: UserRole,
  ) => Promise<void>;
  onToggle: (id: string, active: boolean) => Promise<void>;
  onReset: (id: string, password: string) => Promise<void>;
  onRole: (id: string, role: UserRole) => Promise<void>;
  onToast: (message: string, tone?: "success" | "error" | "info") => void;
}) {
  const [isAdding, setAdding] = React.useState(false);
  const [name, setName] = React.useState("");
  const [email, setEmail] = React.useState("");
  const [newPassword, setNewPassword] = React.useState("");
  const [newRole, setNewRole] = React.useState<UserRole>("member");
  const [memberQuery, setMemberQuery] = React.useState("");
  const [resetId, setResetId] = React.useState<string | null>(null);
  const [password, setPassword] = React.useState("");
  const [busy, setBusy] = React.useState<string | null>(null);
  const filteredUsers = state.users.filter((user) =>
    `${user.name} ${user.email}`
      .toLowerCase()
      .includes(memberQuery.toLowerCase()),
  );
  const projectsOf = (userName: string) =>
    state.projects.filter((project) => project.members.includes(userName))
      .length;
  const resetInput = React.useRef<HTMLInputElement>(null);

  React.useEffect(() => {
    if (resetId) resetInput.current?.focus();
  }, [resetId]);

  const addMember = async () => {
    if (!name.trim() || !email.trim() || newPassword.length < 8) return;
    setBusy("add");
    try {
      await onAdd(name.trim(), email.trim(), newPassword, newRole);
      setName("");
      setEmail("");
      setNewPassword("");
      setNewRole("member");
      setAdding(false);
    } catch (error) {
      onToast(error instanceof Error ? error.message : "成员添加失败", "error");
    } finally {
      setBusy(null);
    }
  };
  const perform = async (
    id: string,
    task: () => Promise<void>,
    fallback: string,
  ) => {
    setBusy(id);
    try {
      await task();
    } catch (error) {
      onToast(error instanceof Error ? error.message : fallback, "error");
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="screen">
      <PageHeader
        actions={
          <button
            className="btn btn-primary"
            type="button"
            onClick={() => setAdding((current) => !current)}
          >
            <Icon name={isAdding ? "close" : "plus"} size={16} />
            {isAdding ? "收起" : "新建用户"}
          </button>
        }
        description="账号仅由管理员创建。可分配角色、重置密码或禁用访问。"
        eyebrow="管理面板"
        title="成员管理"
      />
      {isAdding ? (
        <form
          className="add-member-form"
          onSubmit={(event) => {
            event.preventDefault();
            void addMember();
          }}
        >
          <div className="field">
            <label htmlFor="member-name">姓名</label>
            <input
              required
              id="member-name"
              placeholder="例如：张三"
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="member-email">邮箱</label>
            <input
              required
              id="member-email"
              placeholder="name@example.com"
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="member-password">初始密码</label>
            <input
              required
              autoComplete="new-password"
              id="member-password"
              minLength={8}
              placeholder="至少 8 个字符"
              type="password"
              value={newPassword}
              onChange={(event) => setNewPassword(event.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="member-role">角色</label>
            <select
              id="member-role"
              value={newRole}
              onChange={(event) => setNewRole(event.target.value as UserRole)}
            >
              <option value="member">普通成员</option>
              <option value="guest">游客</option>
              <option value="admin">管理员</option>
            </select>
          </div>
          <button
            className="btn btn-primary"
            disabled={busy === "add" || newPassword.length < 8}
            type="submit"
          >
            <Icon name="plus" size={15} />
            {busy === "add" ? "添加中…" : "添加成员"}
          </button>
        </form>
      ) : null}
      <Panel
        action={
          <label className="search search-sm">
            <Icon name="search" size={15} />
            <input
              aria-label="搜索成员"
              placeholder="搜索成员"
              value={memberQuery}
              onChange={(event) => setMemberQuery(event.target.value)}
            />
          </label>
        }
        icon="users"
        subtitle="管理员拥有工作区设置和全部项目管理权限"
        title={`团队成员 · ${state.users.length}`}
      >
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th scope="col">成员</th>
                <th scope="col">角色</th>
                <th className="numeric" scope="col">
                  参与项目
                </th>
                <th scope="col">最近活动</th>
                <th scope="col">状态</th>
                <th scope="col">操作</th>
              </tr>
            </thead>
            <tbody>
              {filteredUsers.map((user) => (
                <tr key={user.id}>
                  <td data-label="成员">
                    <div className="member-identity">
                      <Avatar
                        initials={user.initials}
                        name={user.name}
                        size="md"
                      />
                      <div>
                        <strong>
                          {user.name}
                          {user.id === state.currentUser.id ? (
                            <em>你</em>
                          ) : null}
                        </strong>
                        <small>{user.email}</small>
                      </div>
                    </div>
                  </td>
                  <td data-label="角色">
                    <select
                      aria-label={`设置 ${user.name} 的角色`}
                      className="role-select"
                      disabled={
                        busy === user.id || user.id === state.currentUser.id
                      }
                      value={user.role}
                      onChange={(event) =>
                        void perform(
                          user.id,
                          () => onRole(user.id, event.target.value as UserRole),
                          "角色更新失败",
                        )
                      }
                    >
                      <option value="member">普通成员</option>
                      <option value="guest">游客</option>
                      <option value="admin">管理员</option>
                    </select>
                  </td>
                  <td className="numeric" data-label="参与项目">
                    {projectsOf(user.name)}
                  </td>
                  <td data-label="最近活动">{user.lastSeen}</td>
                  <td data-label="状态">
                    <span
                      className={`status-pill ${user.active ? "online" : "offline"}`}
                    >
                      <Icon name={user.active ? "check" : "pause"} size={12} />
                      {user.active ? "正常" : "已禁用"}
                    </span>
                  </td>
                  <td data-label="操作">
                    {resetId === user.id ? (
                      <div className="reset-form">
                        <input
                          ref={resetInput}
                          aria-label={`为 ${user.name} 设置新密码`}
                          minLength={8}
                          placeholder="至少 8 个字符"
                          type="password"
                          value={password}
                          onChange={(event) => setPassword(event.target.value)}
                          onKeyDown={(event) => {
                            if (event.key === "Escape") {
                              setResetId(null);
                              setPassword("");
                            }
                          }}
                        />
                        <button
                          className="btn btn-primary btn-sm"
                          disabled={password.length < 8 || busy === user.id}
                          type="button"
                          onClick={() =>
                            void perform(
                              user.id,
                              async () => {
                                await onReset(user.id, password);
                                setResetId(null);
                                setPassword("");
                              },
                              "密码重置失败",
                            )
                          }
                        >
                          确认
                        </button>
                        <button
                          className="btn btn-ghost btn-sm"
                          type="button"
                          onClick={() => {
                            setResetId(null);
                            setPassword("");
                          }}
                        >
                          取消
                        </button>
                      </div>
                    ) : (
                      <div className="row-actions">
                        <button
                          className="btn btn-ghost btn-sm"
                          disabled={
                            busy === user.id || user.id === state.currentUser.id
                          }
                          type="button"
                          onClick={() =>
                            void perform(
                              user.id,
                              () => onToggle(user.id, !user.active),
                              "成员更新失败",
                            )
                          }
                        >
                          <Icon name="power" size={14} />
                          {user.active ? "禁用" : "启用"}
                        </button>
                        <button
                          className="btn btn-ghost btn-sm"
                          type="button"
                          onClick={() => {
                            setResetId(user.id);
                            setPassword("");
                          }}
                        >
                          <Icon name="key" size={14} />
                          重置密码
                        </button>
                      </div>
                    )}
                  </td>
                </tr>
              ))}
              {filteredUsers.length === 0 ? (
                <tr>
                  <td className="table-empty" colSpan={6}>
                    没有匹配的成员
                  </td>
                </tr>
              ) : null}
            </tbody>
          </table>
        </div>
      </Panel>
    </div>
  );
}
