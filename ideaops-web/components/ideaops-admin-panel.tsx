"use client";

import type {
  AISettingsInput,
  AppState,
  AuditLog,
  TeamDetail,
  User,
  UserRole,
  WorkspaceSettings,
} from "./ideaops-types";

import * as React from "react";

import { RankedBars, SegmentedBar } from "./ideaops-charts";
import { Modal } from "./ideaops-project-detail";
import { Integrations } from "./ideaops-settings";
import { ThemeToggle } from "./ideaops-shell";
import {
  AnimatedNumber,
  Avatar,
  BrandMark,
  EmptyState,
  Icon,
  LoadingScreen,
  Panel,
  Toast,
  type IconName,
  type ToastTone,
} from "./ideaops-ui";

import { actionRanking, stageCounts } from "@/lib/analytics";
import { APIError, api } from "@/lib/api";
import { clearSession, getSession } from "@/lib/session";

type AdminView = "overview" | "teams" | "users" | "logs" | "settings";
type UserOperation = "create" | "edit" | "assign" | "delete";

const ADMIN_NAV: { id: AdminView; label: string; icon: IconName }[] = [
  { id: "overview", label: "系统总况", icon: "grid" },
  { id: "teams", label: "团队管理", icon: "users" },
  { id: "users", label: "用户管理", icon: "shield" },
  { id: "logs", label: "全局审计", icon: "history" },
  { id: "settings", label: "系统设置", icon: "settings" },
];

const ROLE_LABEL: Record<UserRole, string> = {
  admin: "管理员",
  member: "普通用户",
  guest: "游客",
};
const ACTION_LABEL: Record<string, string> = {
  "auth.login": "登录",
  "auth.register": "注册",
  "auth.password.change": "修改密码",
  "team.create": "创建团队",
  "team.update": "更新团队",
  "team.delete": "删除团队",
  "team.member.add": "添加团队成员",
  "team.member.remove": "移除团队成员",
  "project.create": "创建项目",
  "project.update": "更新项目",
  "project.delete": "删除项目",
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
  "user.create": "创建用户",
  "user.update": "更新用户",
  "user.teams.update": "调整用户团队",
  "user.delete": "删除用户",
};

export function AdminPanel() {
  const [state, setState] = React.useState<AppState | null>(null);
  const [logs, setLogs] = React.useState<AuditLog[]>([]);
  const [view, setView] = React.useState<AdminView>("overview");
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [userQuery, setUserQuery] = React.useState("");
  const [operation, setOperation] = React.useState<UserOperation | null>(null);
  const [selectedUser, setSelectedUser] = React.useState<User | null>(null);
  const [formName, setFormName] = React.useState("");
  const [formEmail, setFormEmail] = React.useState("");
  const [formPassword, setFormPassword] = React.useState("");
  const [formRole, setFormRole] = React.useState<UserRole>("guest");
  const [formActive, setFormActive] = React.useState(true);
  const [formTeams, setFormTeams] = React.useState<string[]>([]);
  const [formTeamRole, setFormTeamRole] = React.useState<"member" | "owner">(
    "member",
  );
  const [teamDetail, setTeamDetail] = React.useState<TeamDetail | null>(null);
  const [busy, setBusy] = React.useState("");
  const [toast, setToast] = React.useState<{
    text: string;
    tone: ToastTone;
  } | null>(null);

  const notify = (text: string, tone: ToastTone = "success") =>
    setToast({ text, tone });
  const leave = React.useCallback(() => {
    clearSession();
    window.location.href = "/login";
  }, []);

  const refresh = React.useCallback(async () => {
    const snapshot = await api.bootstrap();

    if (snapshot.currentUser.role !== "admin") {
      window.location.href = "/";

      return snapshot;
    }
    setState(snapshot);
    setError("");

    return snapshot;
  }, []);

  React.useEffect(() => {
    if (!getSession()) {
      leave();

      return;
    }
    Promise.all([refresh(), api.listLogs()])
      .then(([, entries]) => setLogs(entries))
      .catch((loadError) => {
        if (loadError instanceof APIError && loadError.status === 401) leave();
        else
          setError(
            loadError instanceof Error ? loadError.message : "管理面板加载失败",
          );
      })
      .finally(() => setLoading(false));
  }, [leave, refresh]);

  React.useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 3200);

    return () => window.clearTimeout(timer);
  }, [toast]);

  const run = async (key: string, task: () => Promise<void>) => {
    setBusy(key);
    try {
      await task();
    } catch (actionError) {
      if (actionError instanceof APIError && actionError.status === 401)
        leave();
      else
        notify(
          actionError instanceof Error ? actionError.message : "操作失败",
          "error",
        );
    } finally {
      setBusy("");
    }
  };

  const openUserOperation = (kind: UserOperation, user?: User) => {
    setOperation(kind);
    setSelectedUser(user ?? null);
    setFormName(user?.name ?? "");
    setFormEmail(user?.email ?? "");
    setFormPassword("");
    setFormRole(user?.role ?? "guest");
    setFormActive(user?.active ?? true);
    setFormTeams(user?.teamIds ?? []);
    setFormTeamRole("member");
  };

  const saveUserOperation = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void run("user", async () => {
      if (operation === "create") {
        await api.createUser({
          name: formName,
          email: formEmail,
          password: formPassword,
          role: formRole,
          teamIds: formTeams,
        });
      } else if (operation === "edit" && selectedUser) {
        await api.updateUser(selectedUser.id, {
          role: formRole,
          active: formActive,
          ...(formPassword ? { password: formPassword } : {}),
        });
      } else if (operation === "assign" && selectedUser) {
        await api.updateUser(selectedUser.id, {
          teamIds: formTeams,
          teamRole: formTeamRole,
        });
      } else if (operation === "delete" && selectedUser) {
        await api.deleteUser(selectedUser.id);
      }
      setOperation(null);
      await refresh();
      if (operation === "assign") await api.listLogs().then(setLogs);
      notify(
        operation === "create"
          ? "用户已创建"
          : operation === "delete"
            ? "用户已删除"
            : operation === "assign"
              ? "团队分配已保存"
              : "用户设置已保存",
      );
    });
  };

  const openTeam = (id: string) => {
    void run("team", async () => setTeamDetail(await api.getTeam(id)));
  };

  const saveAI = async (input: AISettingsInput) => {
    const saved = await api.updateAISettings(input);

    setState((current) =>
      current
        ? {
            ...current,
            ai: saved,
            aiEnabled: saved.enabled && saved.apiKeyConfigured,
          }
        : current,
    );
    notify("AI 配置已保存");

    return saved;
  };
  const saveWorkspace = async (input: WorkspaceSettings) => {
    const saved = await api.updateWorkspace(input);

    setState((current) =>
      current ? { ...current, workspace: saved } : current,
    );
    notify("工作区设置已保存");
  };
  const saveWebhook = async (
    url: string,
    enabled: boolean,
    events: string[],
    appUrl: string,
  ) => {
    await api.updateWebhook({ url, enabled, events, appUrl });
    setState((current) =>
      current
        ? {
            ...current,
            webhookUrl: url,
            webhookEnabled: enabled,
            webhookEvents: events,
            webhookAppUrl: appUrl,
          }
        : current,
    );
    notify("默认 Webhook 配置已保存");
  };

  if (loading) return <LoadingScreen label="正在加载管理员面板…" />;
  if (!state)
    return (
      <main className="app-loading">
        <BrandMark size="lg" />
        <span>{error || "无法访问管理面板"}</span>
        <button
          className="btn btn-primary"
          type="button"
          onClick={() => {
            window.location.href = "/";
          }}
        >
          返回工作台
        </button>
      </main>
    );

  const projects = state.projects;
  const teams = state.teams;
  const users = state.users;
  const stages = stageCounts(projects);
  const totalComments = projects.reduce(
    (sum, project) => sum + project.comments.length,
    0,
  );
  const totalDocuments = projects.reduce(
    (sum, project) => sum + project.documentVersions.length,
    0,
  );
  const activeMembers = users.filter((user) => user.active).length;
  const teamRanking = teams.map((team) => ({
    key: team.id,
    label: team.name,
    value: team.projectCount,
  }));
  const actionStats = actionRanking(logs).map((item) => ({
    ...item,
    label: ACTION_LABEL[item.key] ?? item.key,
  }));
  const filteredUsers = users.filter((user) =>
    `${user.name} ${user.email} ${user.teamNames?.join(" ") ?? ""}`
      .toLowerCase()
      .includes(userQuery.toLowerCase()),
  );
  const metrics = [
    {
      label: "团队",
      value: teams.length,
      note: `${teams.reduce((sum, team) => sum + team.memberCount, 0)} 次团队加入`,
      icon: "users" as const,
    },
    {
      label: "用户",
      value: users.length,
      note: `${activeMembers} 个可用 · ${users.filter((user) => user.role === "guest").length} 位游客`,
      icon: "shield" as const,
    },
    {
      label: "项目",
      value: projects.length,
      note: `${projects.filter((project) => project.status === "done").length} 个已完成`,
      icon: "board" as const,
    },
    {
      label: "讨论",
      value: totalComments,
      note: `${projects.reduce((sum, project) => sum + project.comments.filter((comment) => comment.isAI).length, 0)} 条 AI 回复`,
      icon: "message" as const,
    },
    {
      label: "文档版本",
      value: totalDocuments,
      note: `${projects.filter((project) => project.documentVersions.length > 0).length} 个项目有文档`,
      icon: "file" as const,
    },
    {
      label: "AI 任务",
      value: state.aiJobs.length,
      note: `${state.aiJobs.filter((job) => job.status === "failed").length} 个失败`,
      icon: "spark" as const,
    },
  ];

  return (
    <div className="admin-shell">
      <aside className="admin-sidebar">
        <button
          className="admin-brand"
          type="button"
          onClick={() => {
            window.location.href = "/";
          }}
        >
          <BrandMark />
          <span>
            <strong>{state.workspace.name}</strong>
            <small>系统管理中心</small>
          </span>
        </button>
        <nav aria-label="管理员功能">
          {ADMIN_NAV.map((item) => (
            <button
              key={item.id}
              aria-current={view === item.id ? "page" : undefined}
              className={view === item.id ? "active" : ""}
              type="button"
              onClick={() => setView(item.id)}
            >
              <Icon name={item.icon} size={17} />
              <span>{item.label}</span>
            </button>
          ))}
        </nav>
        <div className="admin-sidebar-foot">
          <Avatar
            initials={state.currentUser.initials}
            name={state.currentUser.name}
          />
          <div>
            <strong>{state.currentUser.name}</strong>
            <span>全局管理员</span>
          </div>
        </div>
      </aside>
      <div className="admin-workspace">
        <header className="admin-topbar">
          <div>
            <span className="status-pill online">
              <Icon name="shield" size={12} />
              管理员模式
            </span>
            <span className="admin-topbar-note">全团队可见 · 全局审计</span>
          </div>
          <div>
            <ThemeToggle />
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => {
                window.location.href = "/";
              }}
            >
              <Icon name="arrow" size={14} />
              返回工作区
            </button>
            <button
              aria-label="退出登录"
              className="icon-btn"
              type="button"
              onClick={leave}
            >
              <Icon name="logout" size={16} />
            </button>
          </div>
        </header>
        <main className="admin-main">
          <header className="admin-page-head">
            <span className="eyebrow">ADMIN CONSOLE</span>
            <h1>{ADMIN_NAV.find((item) => item.id === view)?.label}</h1>
            <p>
              {view === "overview"
                ? "掌握系统运行、团队协作和内容增长。"
                : view === "teams"
                  ? "查看所有团队、成员与项目详情。"
                  : view === "users"
                    ? "管理账号生命周期、角色和团队分配。"
                    : view === "logs"
                      ? "审计所有用户的登录、团队、项目和配置操作。"
                      : "管理全局 AI、工作区和默认消息配置。"}
            </p>
          </header>

          {view === "overview" ? (
            <div className="admin-overview">
              <div className="admin-metric-grid">
                {metrics.map((metric) => (
                  <article key={metric.label} className="admin-metric">
                    <span>
                      <Icon name={metric.icon} size={18} />
                    </span>
                    <small>{metric.label}</small>
                    <AnimatedNumber value={metric.value} />
                    <p>{metric.note}</p>
                  </article>
                ))}
              </div>
              <div className="admin-chart-grid">
                <Panel icon="chart" title="项目阶段分布">
                  <SegmentedBar
                    segments={stages.map((item) => ({
                      key: item.status,
                      label: item.label,
                      value: item.count,
                      share: item.share,
                    }))}
                    total={projects.length}
                  />
                </Panel>
                <Panel icon="users" title="团队项目规模">
                  <RankedBars
                    emptyLabel="暂无团队"
                    items={teamRanking}
                    unit="个项目"
                    onSelect={openTeam}
                  />
                </Panel>
                <Panel icon="activity" title="操作类型分布">
                  <RankedBars
                    emptyLabel="暂无审计记录"
                    items={actionStats}
                    unit="次"
                  />
                </Panel>
              </div>
              <div className="admin-bottom-grid">
                <Panel icon="board" title="最近项目">
                  <div className="admin-project-list">
                    {projects.slice(0, 6).map((project) => (
                      <button
                        key={project.id}
                        type="button"
                        onClick={() => {
                          window.location.href = `/project?id=${project.id}`;
                        }}
                      >
                        <span>
                          <strong>{project.title}</strong>
                          <small>
                            {project.teamName} · {project.owner}
                          </small>
                        </span>
                        <span>{project.updatedAt}</span>
                        <Icon name="chevron" size={14} />
                      </button>
                    ))}
                  </div>
                </Panel>
                <Panel icon="history" title="最新审计">
                  <div className="admin-audit-compact">
                    {logs.slice(0, 7).map((log) => (
                      <div key={log.id}>
                        <span />
                        <div>
                          <strong>
                            {ACTION_LABEL[log.action] ?? log.action}
                          </strong>
                          <small>
                            {log.actor} · {log.detail}
                          </small>
                        </div>
                        <time>{log.createdAt}</time>
                      </div>
                    ))}
                  </div>
                </Panel>
              </div>
            </div>
          ) : null}

          {view === "teams" ? (
            <Panel
              icon="users"
              subtitle={`${teams.length} 个团队，点击查看完整详情`}
              title="全部团队"
            >
              {teams.length === 0 ? (
                <EmptyState
                  description="用户注册后可创建团队，管理员也可在这里查看和分配。"
                  icon="users"
                  title="还没有团队"
                />
              ) : (
                <div className="admin-team-table">
                  <div className="admin-table-head">
                    <span>团队</span>
                    <span>负责人</span>
                    <span>成员</span>
                    <span>项目</span>
                    <span>操作</span>
                  </div>
                  {teams.map((team) => (
                    <div key={team.id} className="admin-team-row">
                      <div>
                        <span className="team-avatar">
                          {team.name.slice(0, 1)}
                        </span>
                        <span>
                          <strong>{team.name}</strong>
                          <small>{team.description || "暂无描述"}</small>
                        </span>
                      </div>
                      <span>{team.ownerName}</span>
                      <span>{team.memberCount}</span>
                      <span>{team.projectCount}</span>
                      <div>
                        <button
                          className="btn btn-ghost btn-sm"
                          type="button"
                          onClick={() => openTeam(team.id)}
                        >
                          查看详情
                        </button>
                        <button
                          className="btn btn-outline btn-sm"
                          type="button"
                          onClick={() => {
                            window.location.href = `/teams?team=${team.id}`;
                          }}
                        >
                          管理团队
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </Panel>
          ) : null}

          {view === "users" ? (
            <Panel
              action={
                <div className="admin-user-tools">
                  <label className="search search-sm">
                    <Icon name="search" size={14} />
                    <input
                      aria-label="搜索所有用户"
                      placeholder="搜索姓名、邮箱、团队"
                      value={userQuery}
                      onChange={(event) => setUserQuery(event.target.value)}
                    />
                  </label>
                  <button
                    className="btn btn-primary btn-sm"
                    type="button"
                    onClick={() => openUserOperation("create")}
                  >
                    <Icon name="plus" size={14} />
                    创建用户
                  </button>
                </div>
              }
              icon="shield"
              subtitle="所有操作通过弹窗完成，密码变更会撤销旧会话"
              title={`用户与分组 · ${users.length}`}
            >
              <div className="admin-user-table">
                <div className="admin-table-head">
                  <span>用户</span>
                  <span>全局角色</span>
                  <span>所属团队</span>
                  <span>状态</span>
                  <span>操作</span>
                </div>
                {filteredUsers.map((user) => (
                  <div key={user.id} className="admin-user-row">
                    <div>
                      <Avatar initials={user.initials} name={user.name} />
                      <span>
                        <strong>{user.name}</strong>
                        <small>{user.email}</small>
                      </span>
                    </div>
                    <span className={`role-badge ${user.role}`}>
                      {ROLE_LABEL[user.role]}
                    </span>
                    <div className="admin-user-teams">
                      {user.teamNames?.length ? (
                        user.teamNames.map((name) => (
                          <span key={name}>{name}</span>
                        ))
                      ) : (
                        <small>游客分组</small>
                      )}
                    </div>
                    <span
                      className={`status-pill ${user.active ? "online" : "offline"}`}
                    >
                      {user.active ? "正常" : "禁用"}
                    </span>
                    <div className="admin-user-actions">
                      <button
                        className="btn btn-ghost btn-sm"
                        type="button"
                        onClick={() => openUserOperation("assign", user)}
                      >
                        分配团队
                      </button>
                      <button
                        className="btn btn-outline btn-sm"
                        type="button"
                        onClick={() => openUserOperation("edit", user)}
                      >
                        编辑
                      </button>
                      <button
                        aria-label={`删除用户 ${user.name}`}
                        className="icon-btn danger-action"
                        type="button"
                        onClick={() => openUserOperation("delete", user)}
                      >
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </Panel>
          ) : null}

          {view === "logs" ? (
            <Panel
              icon="history"
              subtitle={`最近 ${logs.length} 条全局操作`}
              title="全局审计日志"
            >
              {logs.length === 0 ? (
                <EmptyState
                  description="系统操作会记录在这里。"
                  icon="history"
                  title="暂无审计记录"
                />
              ) : (
                <div className="admin-full-log-list">
                  {logs.map((log) => (
                    <div key={log.id}>
                      <span className="audit-icon">
                        <Icon name="shield" size={14} />
                      </span>
                      <div>
                        <strong>
                          {ACTION_LABEL[log.action] ?? log.action}
                        </strong>
                        <span>{log.detail || log.target}</span>
                        <small>
                          {log.actor} · {log.target}
                        </small>
                      </div>
                      <time>{log.createdAt}</time>
                    </div>
                  ))}
                </div>
              )}
            </Panel>
          ) : null}

          {view === "settings" ? (
            <Integrations
              state={state}
              onListModels={async (input) =>
                (await api.listAIModels(input)).models
              }
              onSave={saveWebhook}
              onSaveAI={saveAI}
              onSaveWorkspace={saveWorkspace}
              onTest={async () => {
                await api.testWebhook();
                notify("默认测试消息已发送");
              }}
              onTestAI={async (input) => {
                const result = await api.testAISettings(input);

                notify("AI 连接成功");

                return result;
              }}
              onToast={notify}
            />
          ) : null}
        </main>
      </div>

      {operation ? (
        <Modal
          className="modal"
          onClose={() => {
            if (!busy) setOperation(null);
          }}
        >
          <form className="modal-form" onSubmit={saveUserOperation}>
            <div className="modal-head">
              <div>
                <span className="section-kicker">
                  <Icon name="shield" size={14} />
                  用户管理
                </span>
                <h2>
                  {operation === "create"
                    ? "创建用户"
                    : operation === "edit"
                      ? `编辑 ${selectedUser?.name}`
                      : operation === "assign"
                        ? `管理 ${selectedUser?.name} 的团队`
                        : `删除 ${selectedUser?.name}`}
                </h2>
                <p>
                  {operation === "delete"
                    ? "删除账号及其团队关系，历史评论保留作者快照。"
                    : "所有变更立即生效并写入全局审计。"}
                </p>
              </div>
              <button
                aria-label="关闭"
                className="icon-btn"
                type="button"
                onClick={() => setOperation(null)}
              >
                <Icon name="close" />
              </button>
            </div>
            {operation === "create" || operation === "edit" ? (
              <>
                <div className="form-grid two">
                  <label className="field">
                    <span>姓名</span>
                    <input
                      required
                      disabled={operation === "edit"}
                      value={formName}
                      onChange={(event) => setFormName(event.target.value)}
                    />
                  </label>
                  <label className="field">
                    <span>邮箱</span>
                    <input
                      required
                      disabled={operation === "edit"}
                      type="email"
                      value={formEmail}
                      onChange={(event) => setFormEmail(event.target.value)}
                    />
                  </label>
                </div>
                <label className="field">
                  <span>全局角色</span>
                  <select
                    value={formRole}
                    onChange={(event) =>
                      setFormRole(event.target.value as UserRole)
                    }
                  >
                    <option value="guest">游客（默认无团队内容）</option>
                    <option value="member">普通用户</option>
                    <option value="admin">管理员</option>
                  </select>
                </label>
                {operation === "create" ? (
                  <fieldset className="member-picker admin-team-picker">
                    <legend>初始团队（可多选）</legend>
                    <p>新成员默认以团队成员身份加入，可稍后在团队管理中调整角色。</p>
                    <div>
                      {state.teams.map((team) => (
                        <label key={team.id} className="member-option" aria-label={team.name}>
                          <input
                            checked={formTeams.includes(team.id)}
                            type="checkbox"
                            onChange={(event) =>
                              setFormTeams((current) =>
                                event.target.checked
                                  ? [...current, team.id]
                                  : current.filter((id) => id !== team.id),
                              )
                            }
                          />
                          <span>
                            <strong>{team.name}</strong>
                            <small>{team.memberCount} 名成员 · {team.projectCount} 个项目</small>
                          </span>
                        </label>
                      ))}
                    </div>
                  </fieldset>
                ) : null}
                {operation === "create" ? (
                  <label className="field">
                    <span>初始密码</span>
                    <input
                      required
                      autoComplete="new-password"
                      minLength={8}
                      type="password"
                      value={formPassword}
                      onChange={(event) => setFormPassword(event.target.value)}
                    />
                  </label>
                ) : (
                  <>
                    <label className="field">
                      <span>重置密码（可选）</span>
                      <input
                        autoComplete="new-password"
                        minLength={8}
                        placeholder="留空则不修改"
                        type="password"
                        value={formPassword}
                        onChange={(event) =>
                          setFormPassword(event.target.value)
                        }
                      />
                    </label>
                    <label className="admin-active-toggle">
                      <input
                        checked={formActive}
                        type="checkbox"
                        onChange={(event) =>
                          setFormActive(event.target.checked)
                        }
                      />
                      允许该用户登录
                    </label>
                  </>
                )}
              </>
            ) : null}
            {operation === "assign" ? (
              <>
                <fieldset className="member-picker admin-team-picker">
                  <legend>所属团队（可多选）</legend>
                  <p>保留已有团队角色；下方角色仅用于新加入的团队。取消勾选会移除团队关系。</p>
                  <div>
                    {state.teams.map((team) => (
                      <label key={team.id} className="member-option" aria-label={team.name}>
                        <input
                          checked={formTeams.includes(team.id)}
                          type="checkbox"
                          onChange={(event) =>
                            setFormTeams((current) =>
                              event.target.checked
                                ? [...current, team.id]
                                : current.filter((id) => id !== team.id),
                            )
                          }
                        />
                        <span>
                          <strong>{team.name}</strong>
                          <small>{team.memberCount} 名成员 · {team.projectCount} 个项目</small>
                        </span>
                      </label>
                    ))}
                  </div>
                </fieldset>
                <label className="field">
                  <span>新加入团队的角色</span>
                  <select
                    value={formTeamRole}
                    onChange={(event) =>
                      setFormTeamRole(event.target.value as "member" | "owner")
                    }
                  >
                    <option value="member">团队成员</option>
                    <option value="owner">团队负责人</option>
                  </select>
                </label>
              </>
            ) : null}
            {operation === "delete" ? (
              <p className="admin-delete-warning">
                仍担任团队负责人的账号无法删除，请先调整团队负责人。
              </p>
            ) : null}
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                type="button"
                onClick={() => setOperation(null)}
              >
                取消
              </button>
              <button
                className={
                  operation === "delete" ? "btn btn-danger" : "btn btn-primary"
                }
                disabled={
                  busy === "user" ||
                  (operation === "create" && formPassword.length < 8)
                }
                type="submit"
              >
                {busy === "user" ? "处理中…" : "确认保存"}
              </button>
            </div>
          </form>
        </Modal>
      ) : null}

      {teamDetail ? (
        <Modal
          className="modal admin-team-modal"
          onClose={() => setTeamDetail(null)}
        >
          <div className="modal-form">
            <div className="modal-head">
              <div>
                <span className="section-kicker">
                  <Icon name="users" size={14} />
                  团队详情
                </span>
                <h2>{teamDetail.name}</h2>
                <p>{teamDetail.description || "暂无描述"}</p>
              </div>
              <button
                aria-label="关闭"
                className="icon-btn"
                type="button"
                onClick={() => setTeamDetail(null)}
              >
                <Icon name="close" />
              </button>
            </div>
            <div className="team-stat-grid">
              <div>
                <span>项目</span>
                <strong>{teamDetail.projects.length}</strong>
              </div>
              <div>
                <span>成员</span>
                <strong>{teamDetail.members.length}</strong>
              </div>
              <div>
                <span>负责人</span>
                <strong>
                  {
                    teamDetail.members.filter(
                      (member) => member.teamRole === "owner",
                    ).length
                  }
                </strong>
              </div>
            </div>
            <section className="admin-team-detail-section">
              <h3>成员</h3>
              <div>
                {teamDetail.members.map((member) => (
                  <span key={member.id} className="member-chip">
                    <Avatar
                      initials={member.initials}
                      name={member.name}
                      size="sm"
                    />
                    {member.name} ·{" "}
                    {member.teamRole === "owner" ? "负责人" : "成员"}
                  </span>
                ))}
              </div>
            </section>
            <section className="admin-team-detail-section">
              <h3>项目</h3>
              {teamDetail.projects.length ? (
                teamDetail.projects.map((project) => (
                  <button
                    key={project.id}
                    className="team-project-row"
                    type="button"
                    onClick={() => {
                      window.location.href = `/project?id=${project.id}`;
                    }}
                  >
                    <span>
                      <strong>{project.title}</strong>
                      <small>{project.summary}</small>
                    </span>
                    <Icon name="chevron" size={14} />
                  </button>
                ))
              ) : (
                <p>暂无项目</p>
              )}
            </section>
            <div className="modal-actions">
              <button
                className="btn btn-primary"
                type="button"
                onClick={() => {
                  window.location.href = `/teams?team=${teamDetail.id}`;
                }}
              >
                进入团队管理
              </button>
            </div>
          </div>
        </Modal>
      ) : null}
      {toast ? <Toast text={toast.text} tone={toast.tone} /> : null}
    </div>
  );
}
