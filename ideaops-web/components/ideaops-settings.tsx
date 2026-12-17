"use client";

import type { AppState, AuditLog } from "./ideaops-types";

import * as React from "react";

import { DataTable, RankedBars } from "./ideaops-charts";
import { Avatar, EmptyState, Icon, PageHeader, Panel } from "./ideaops-ui";

import { actionRanking } from "@/lib/analytics";

const ACTION_LABELS: Record<string, string> = {
  "auth.login": "登录",
  "project.create": "创建项目",
  "project.status": "更新状态",
  "project.analyze": "AI 分析",
  "comment.create": "发布评论",
  "document.save": "保存文档",
  "document.generate": "生成文档",
  "document.generate.queued": "触发文档生成",
  "user.create": "创建成员",
  "user.update": "更新成员",
  "webhook.update": "更新集成",
  "upload.create": "上传图片",
  __other__: "其他",
};

export function Integrations({
  state,
  onSave,
  onTest,
  onSavePrompts,
  onToast,
}: {
  state: AppState;
  onSave: (url: string, enabled: boolean, events: string[]) => Promise<void>;
  onTest: () => Promise<void>;
  onSavePrompts: (
    analysisPrompt: string,
    documentPrompt: string,
  ) => Promise<void>;
  onToast: (message: string, tone?: "success" | "error" | "info") => void;
}) {
  const [url, setUrl] = React.useState(state.webhookUrl);
  const [enabled, setEnabled] = React.useState(state.webhookEnabled);
  const [events, setEvents] = React.useState(state.webhookEvents);
  const [analysisPrompt, setAnalysisPrompt] = React.useState(
    state.aiAnalysisPrompt,
  );
  const [documentPrompt, setDocumentPrompt] = React.useState(
    state.aiDocumentPrompt,
  );
  const [busy, setBusy] = React.useState<string | null>(null);

  const eventOptions = [
    {
      id: "new_idea",
      label: "新想法发布",
      description: "创建项目时发送卡片消息",
    },
    {
      id: "document_update",
      label: "文档更新",
      description: "AI 生成新版本时发送提醒",
    },
    {
      id: "status_change",
      label: "状态变更",
      description: "进入开发中或已完成时发送提醒",
    },
  ];

  const run = async (key: string, task: () => Promise<void>) => {
    setBusy(key);
    try {
      await task();
    } catch (error) {
      onToast(error instanceof Error ? error.message : "操作失败", "error");
    } finally {
      setBusy(null);
    }
  };

  const toggleEvent = (id: string) =>
    setEvents((current) =>
      current.includes(id)
        ? current.filter((item) => item !== id)
        : [...current, id],
    );

  return (
    <div className="screen">
      <PageHeader
        description="把重要的项目进展推送到团队正在使用的工具。"
        eyebrow="集成中心"
        title="连接你的工作流"
      />
      <div className="settings-layout">
        <div className="settings-stack">
          <Panel
            icon="spark"
            subtitle="调整实时分析与文档生成的系统提示词"
            title="AI Prompt 管理"
          >
            <div className="field">
              <label htmlFor="analysis-prompt">实时分析 Prompt</label>
              <textarea
                id="analysis-prompt"
                rows={5}
                value={analysisPrompt}
                onChange={(event) => setAnalysisPrompt(event.target.value)}
              />
              <small>
                支持 {"{{title}}"}、{"{{description}}"}、{"{{tags}}"} 变量。
              </small>
            </div>
            <div className="field">
              <label htmlFor="document-prompt">文档生成 Prompt</label>
              <textarea
                id="document-prompt"
                rows={6}
                value={documentPrompt}
                onChange={(event) => setDocumentPrompt(event.target.value)}
              />
              <small>
                支持 {"{{title}}"}、{"{{oldDocument}}"}、{"{{discussion}}"}{" "}
                变量。
              </small>
            </div>
            <div className="form-actions">
              <button
                className="btn btn-primary"
                disabled={busy !== null}
                type="button"
                onClick={() =>
                  void run("prompts", () =>
                    onSavePrompts(analysisPrompt, documentPrompt),
                  )
                }
              >
                <Icon name="check" size={15} />
                {busy === "prompts" ? "保存中…" : "保存 Prompt"}
              </button>
            </div>
          </Panel>

          <Panel
            action={
              <button
                aria-checked={enabled}
                className={enabled ? "switch on" : "switch"}
                role="switch"
                type="button"
                onClick={() => setEnabled((current) => !current)}
              >
                <span />
                <em>{enabled ? "已启用" : "已停用"}</em>
              </button>
            }
            icon="message"
            subtitle="通过 Webhook 将项目进展推送到群聊"
            title="企业微信机器人"
          >
            <div className="field">
              <label htmlFor="webhook-url">Webhook 地址</label>
              <input
                id="webhook-url"
                placeholder="https://qyapi.weixin.qq.com/..."
                value={url}
                onChange={(event) => setUrl(event.target.value)}
              />
              <small>地址仅保存在当前工作区配置中。</small>
            </div>
            <fieldset className="event-options">
              <legend>推送事件</legend>
              {eventOptions.map((event) => (
                <label key={event.id} className="check-option">
                  <input
                    checked={events.includes(event.id)}
                    type="checkbox"
                    onChange={() => toggleEvent(event.id)}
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
                onClick={() => void run("test", onTest)}
              >
                <Icon name="external" size={15} />
                {busy === "test" ? "发送中…" : "发送测试消息"}
              </button>
              <button
                className="btn btn-primary"
                disabled={busy !== null}
                type="button"
                onClick={() =>
                  void run("webhook", () => onSave(url, enabled, events))
                }
              >
                <Icon name="check" size={15} />
                {busy === "webhook" ? "保存中…" : "保存配置"}
              </button>
            </div>
          </Panel>
        </div>

        <aside className="settings-aside">
          <Panel icon="shield" subtitle="当前工作区" title="通知策略">
            <ul className="strategy-list">
              <li>
                <span className="strategy-icon">
                  <Icon name="shield" size={16} />
                </span>
                <div>
                  <strong>消息去重</strong>
                  <small>相同事件 5 分钟内只推送一次</small>
                </div>
                <span className="status-pill online">
                  <Icon name="check" size={12} />
                  已启用
                </span>
              </li>
              <li>
                <span className="strategy-icon">
                  <Icon name="refresh" size={16} />
                </span>
                <div>
                  <strong>失败重试</strong>
                  <small>最多重试 3 次，间隔 30 秒</small>
                </div>
                <span className="status-pill online">
                  <Icon name="check" size={12} />
                  已启用
                </span>
              </li>
            </ul>
          </Panel>
          <Panel icon="link" title="配置说明">
            <p className="help-text">
              在企业微信群机器人设置中复制 Webhook
              地址，粘贴到表单中保存即可。启用后， 勾选的事件会按通知策略推送。
            </p>
          </Panel>
        </aside>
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
          action={
            <span className="status-pill online">
              <i />
              实时记录
            </span>
          }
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
  onToast,
}: {
  state: AppState;
  onAdd: (name: string, email: string) => Promise<void>;
  onToggle: (id: string, active: boolean) => Promise<void>;
  onReset: (id: string, password: string) => Promise<void>;
  onToast: (message: string, tone?: "success" | "error" | "info") => void;
}) {
  const [isAdding, setAdding] = React.useState(false);
  const [name, setName] = React.useState("");
  const [email, setEmail] = React.useState("");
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
    if (!name.trim() || !email.trim()) return;
    setBusy("add");
    try {
      await onAdd(name.trim(), email.trim());
      setName("");
      setEmail("");
      setAdding(false);
    } catch (error) {
      onToast(error instanceof Error ? error.message : "成员添加失败", "error");
    } finally {
      setBusy(null);
    }
  };

  const toggle = async (id: string, active: boolean) => {
    setBusy(id);
    try {
      await onToggle(id, active);
    } catch (error) {
      onToast(error instanceof Error ? error.message : "成员更新失败", "error");
    } finally {
      setBusy(null);
    }
  };

  const reset = async (id: string) => {
    if (!password) return;
    setBusy(id);
    try {
      await onReset(id, password);
      setResetId(null);
      setPassword("");
    } catch (error) {
      onToast(error instanceof Error ? error.message : "密码重置失败", "error");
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
        description="管理工作区成员、角色和访问权限。"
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
              placeholder="name@ideaops.local"
              type="email"
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
          </div>
          <button
            className="btn btn-primary"
            disabled={busy === "add"}
            type="submit"
          >
            <Icon name="plus" size={15} />
            {busy === "add" ? "添加中…" : "添加成员"}
          </button>
          <p className="form-hint">
            新成员将以普通成员身份加入，初始密码为 demo。
          </p>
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
        subtitle="管理员可以重置密码或禁用账号"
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
                    <span className={`role-badge ${user.role}`}>
                      <Icon
                        name={user.role === "admin" ? "shield" : "users"}
                        size={12}
                      />
                      {user.role === "admin" ? "管理员" : "普通成员"}
                    </span>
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
                          placeholder="新密码"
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
                          disabled={!password || busy === user.id}
                          type="button"
                          onClick={() => void reset(user.id)}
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
                          disabled={busy === user.id}
                          type="button"
                          onClick={() => void toggle(user.id, !user.active)}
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
