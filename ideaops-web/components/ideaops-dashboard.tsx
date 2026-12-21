"use client";

import type {
  AISettingsInput,
  AppState,
  AuditLog,
  Project,
  ProjectStatus,
  UserRole,
  WorkspaceSettings,
} from "./ideaops-types";

import { createPortal } from "react-dom";
import * as React from "react";

import { STATUS_META } from "./ideaops-data";
import { ALL_TAGS, Board } from "./ideaops-board";
import { Documents } from "./ideaops-documents";
import { Overview } from "./ideaops-overview";
import {
  ChangePasswordModal,
  ConfirmProjectDelete,
  ProjectDrawer,
} from "./ideaops-project-detail";
import { AuditLogs, Integrations, Members } from "./ideaops-settings";
import { AppShell, type View } from "./ideaops-shell";
import { TeamCenter } from "./ideaops-teams";
import {
  BrandMark,
  Icon,
  LoadingScreen,
  Toast,
  type ToastTone,
} from "./ideaops-ui";

import { clearSession, getSession, setSession } from "@/lib/session";
import { APIError, api } from "@/lib/api";

type ToastState = { id: number; text: string; tone: ToastTone };

const messageOf = (error: unknown, fallback: string) =>
  error instanceof Error ? error.message : fallback;

const isUnauthorized = (error: unknown) =>
  error instanceof APIError && error.status === 401;

export function IdeaOpsDashboard({
  initialView = "overview",
}: {
  initialView?: View;
}) {
  const [state, setState] = React.useState<AppState | null>(null);
  const [hydrated, setHydrated] = React.useState(false);
  const [loadError, setLoadError] = React.useState<string | null>(null);
  const [view, setView] = React.useState<View>(initialView);
  const [selectedId, setSelectedId] = React.useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = React.useState<Project | null>(null);
  const [deleting, setDeleting] = React.useState(false);
  const [query, setQuery] = React.useState("");
  const [tagFilter, setTagFilter] = React.useState(ALL_TAGS);
  const [isPasswordOpen, setPasswordOpen] = React.useState(false);
  const [aiLoading, setAiLoading] = React.useState<string | null>(null);
  const [toast, setToast] = React.useState<ToastState | null>(null);
  const [logs, setLogs] = React.useState<AuditLog[]>([]);
  const [lastSynced, setLastSynced] = React.useState<Date | null>(null);
  const [toastHost, setToastHost] = React.useState<Element | null>(null);
  const searchRef = React.useRef<HTMLInputElement>(null);
  const refreshSequence = React.useRef(0);

  const notify = React.useCallback(
    (text: string, tone: ToastTone = "success") => {
      setToast({ id: Date.now(), text, tone });
    },
    [],
  );

  const refresh = React.useCallback(async () => {
    const requestID = ++refreshSequence.current;
    const next = await api.bootstrap();

    if (requestID === refreshSequence.current) {
      setState(next);
      setLastSynced(new Date());
      setLoadError(null);
    }

    return next;
  }, []);

  const leave = React.useCallback(() => {
    clearSession();
    window.location.href = "/login";
  }, []);

  React.useEffect(() => {
    if (!getSession()) {
      window.location.href = "/login";

      return;
    }
    refresh()
      .catch((error: unknown) => {
        if (isUnauthorized(error)) {
          leave();

          return;
        }
        setLoadError(messageOf(error, "加载工作区失败"));
      })
      .finally(() => setHydrated(true));
    const sync = () => {
      if (document.visibilityState === "hidden") return;
      refresh().catch((error: unknown) => {
        if (isUnauthorized(error)) leave();
      });
    };
    const onVisibilityChange = () => {
      if (document.visibilityState === "visible") sync();
    };
    const timer = window.setInterval(sync, 10000);

    document.addEventListener("visibilitychange", onVisibilityChange);

    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, [leave, refresh]);

  const isAdmin = state?.currentUser.role === "admin";
  const canCreateProject = Boolean(
    state &&
    state.teams.length > 0 &&
    state.currentUser.role !== "guest" &&
    (isAdmin ||
      state.workspace.allowMemberProjectCreate ||
      state.teams.some((team) => team.role === "owner")),
  );

  React.useEffect(() => {
    if (initialView !== "overview") return;
    const requested = new URLSearchParams(window.location.search).get("view");
    const valid: View[] = [
      "overview",
      "documents",
      "teams",
      "members",
      "logs",
      "integrations",
    ];

    if (valid.includes(requested as View)) setView(requested as View);
  }, [initialView]);

  React.useEffect(() => {
    if (view !== "logs" || !isAdmin) return;
    api
      .listLogs()
      .then(setLogs)
      .catch(() => notify("系统日志加载失败", "error"));
  }, [isAdmin, notify, view]);

  React.useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 3200);

    return () => window.clearTimeout(timer);
  }, [toast]);

  // 模态 <dialog> 位于顶层：提示需要挂到已打开的 dialog 内，否则会被遮罩盖住。
  React.useEffect(() => {
    if (!toast) {
      setToastHost(null);

      return;
    }
    const dialogs = document.querySelectorAll("dialog[open]");

    setToastHost(dialogs.item(dialogs.length - 1) ?? document.body);
  }, [toast, selectedId, deleteTarget, isPasswordOpen]);

  React.useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        searchRef.current?.focus();
      }
    };

    window.addEventListener("keydown", onKeyDown);

    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const projects = state?.projects ?? [];
  const tags = React.useMemo(
    () => [
      ALL_TAGS,
      ...Array.from(new Set(projects.flatMap((project) => project.tags))),
    ],
    [projects],
  );
  const selectedProject =
    projects.find((project) => project.id === selectedId) ?? null;
  const openProject = (id: string) => {
    if (projects.some((project) => project.id === id)) setSelectedId(id);
    else notify("该项目已删除或当前不可用", "info");
  };
  const openProjectPage = (id: string) => {
    if (projects.some((project) => project.id === id)) {
      window.location.href = `/project?id=${encodeURIComponent(id)}`;
    } else notify("该项目已删除或当前不可用", "info");
  };
  const filteredProjects = React.useMemo(
    () =>
      projects.filter((project) => {
        const matchesQuery =
          !query ||
          `${project.title} ${project.summary} ${project.tags.join(" ")}`
            .toLowerCase()
            .includes(query.toLowerCase());
        const matchesTag =
          tagFilter === ALL_TAGS || project.tags.includes(tagFilter);

        return matchesQuery && matchesTag;
      }),
    [projects, query, tagFilter],
  );
  const isFiltered = query.trim() !== "" || tagFilter !== ALL_TAGS;
  const clearFilter = () => {
    setQuery("");
    setTagFilter(ALL_TAGS);
  };

  const canEditProject = (project: Project) =>
    Boolean(
      state &&
      (isAdmin || state.teams.some((team) => team.id === project.teamId)),
    );
  const canDeleteProject = (project: Project) =>
    Boolean(
      state &&
      (isAdmin ||
        project.ownerId === state.currentUser.id ||
        state.teams.some(
          (team) => team.id === project.teamId && team.role === "owner",
        )),
    );

  const deleteProject = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    try {
      await api.deleteProject(deleteTarget.id);
      const deletedID = deleteTarget.id;

      setSelectedId(null);
      setDeleteTarget(null);
      setState((current) =>
        current
          ? {
              ...current,
              projects: current.projects.filter(
                (item) => item.id !== deletedID,
              ),
            }
          : current,
      );
      notify("项目及关联数据已删除");
    } catch (error) {
      notify(messageOf(error, "项目删除失败"), "error");
    } finally {
      setDeleting(false);
    }
  };

  const saveProjectDetails = async (
    project: Project,
    input: Pick<
      Project,
      "title" | "summary" | "description" | "tags" | "members"
    >,
  ) => {
    try {
      const updated = await api.updateProject(project.id, input);

      updateProject(project.id, updated);
      notify("项目资料与成员已更新");
    } catch (error) {
      notify(messageOf(error, "项目设置保存失败"), "error");
      throw error;
    }
  };

  const updateProject = (id: string, update: Partial<Project>) => {
    setState((current) =>
      current
        ? {
            ...current,
            projects: current.projects.map((project) =>
              project.id === id ? { ...project, ...update } : project,
            ),
          }
        : current,
    );
  };

  /** 轮询直到服务端数据满足条件（AI 分析、回复、文档生成都是异步任务）。 */
  const waitForChange = async (
    predicate: (next: AppState) => boolean,
    attempts = 24,
  ) => {
    for (let attempt = 0; attempt < attempts; attempt += 1) {
      await new Promise((resolve) => window.setTimeout(resolve, 600));
      try {
        const next = await refresh();

        if (predicate(next)) return next;
      } catch {
        // 瞬时网络失败时继续重试。
      }
    }

    return null;
  };

  const waitForAIJob = async (jobId: string) => {
    const next = await waitForChange((snapshot) => {
      const job = snapshot.aiJobs.find((item) => item.id === jobId);

      return Boolean(
        job && (job.status === "succeeded" || job.status === "failed"),
      );
    }, 320);
    const job = next?.aiJobs.find((item) => item.id === jobId);

    if (!job) throw new Error("AI 任务超时，请在系统设置的任务记录中查看状态");
    if (job.status === "failed")
      throw new Error(job.error || "AI 任务执行失败");

    return next;
  };

  const moveProject = async (id: string, status: ProjectStatus) => {
    const project = projects.find((item) => item.id === id);

    updateProject(id, { status, updatedAt: "刚刚" });
    if (project && (status === "doing" || status === "done")) {
      setState((current) =>
        current
          ? {
              ...current,
              notifications: [
                {
                  id: `n-${Date.now()}`,
                  title: "项目状态已更新",
                  detail: `${project.title} · ${STATUS_META[status].label}`,
                  projectId: project.id,
                  time: "刚刚",
                  read: false,
                  type: "status",
                },
                ...current.notifications,
              ],
            }
          : current,
      );
    }
    notify(`已移动至「${STATUS_META[status].label}」`);
    try {
      await api.updateProject(id, status);
    } catch (error) {
      notify(messageOf(error, "状态更新失败"), "error");
      await refresh().catch(() => undefined);
    }
  };

  const runAIAnalysis = async (project: Project) => {
    setAiLoading(project.id);
    try {
      const queued = await api.analyzeProject(project.id);

      await waitForAIJob(queued.jobId);
      notify("AI 已完成分析并写入评论区");
    } catch (error) {
      notify(messageOf(error, "AI 分析失败"), "error");
    } finally {
      setAiLoading(null);
    }
  };

  const addComment = async (
    projectId: string,
    body: string,
    replyTo?: string,
  ) => {
    if (!body.trim()) return;
    try {
      const created = await api.createComment(projectId, body.trim(), replyTo);

      await refresh();
      if (created.aiStatus === "queued") {
        notify("评论已发布，AI 正在回复", "info");
        setAiLoading(projectId);
        void waitForAIJob(created.jobId ?? "")
          .then(() => notify("AI 回复已完成"))
          .catch((error: unknown) =>
            notify(messageOf(error, "AI 回复失败"), "error"),
          )
          .finally(() => setAiLoading(null));
      } else {
        notify("评论已发布；在评论中使用 @AI 可请求回复", "info");
      }
    } catch (error) {
      setAiLoading(null);
      notify(messageOf(error, "评论发布失败"), "error");
    }
  };

  const openCreatePage = () => {
    window.location.href = "/projects/new";
  };

  const generateDocument = async (project: Project) => {
    try {
      const queued =
        project.phase === "design"
          ? await api.generateDesignDocument(project.id)
          : await api.generateDocument(project.id);

      await waitForAIJob(queued.jobId);
      notify(
        project.phase === "design"
          ? "AI 已更新设计文档"
          : "AI 已生成新的项目文档",
      );
    } catch (error) {
      notify(messageOf(error, "文档生成失败"), "error");
      throw error;
    }
  };

  const graduateProject = async (project: Project) => {
    try {
      await api.graduateProject(project.id);
      await refresh();
      notify(`「${project.title}」已转入正式开发`);
    } catch (error) {
      notify(messageOf(error, "转入正式开发失败"), "error");
      throw error;
    }
  };

  const markNotificationsRead = () => {
    setState((current) =>
      current
        ? {
            ...current,
            notifications: current.notifications.map((notification) => ({
              ...notification,
              read: true,
            })),
          }
        : current,
    );
    api.markNotificationsRead().catch(() => undefined);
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
            webhookAppUrl: appUrl,
            webhookEnabled: enabled,
            webhookEvents: events,
          }
        : current,
    );
    notify("Webhook 配置已保存");
  };

  const testWebhook = async () => {
    await api.testWebhook();
    notify("测试消息已发送");
  };

  const saveAISettings = async (input: AISettingsInput) => {
    const saved = await api.updateAISettings(input);

    setState((current) =>
      current
        ? {
            ...current,
            ai: saved,
            aiEnabled: Boolean(
              saved.enabled &&
              saved.apiKeyConfigured &&
              saved.baseUrl &&
              saved.model,
            ),
          }
        : current,
    );
    notify("AI 配置已保存并生效");

    return saved;
  };

  const testAISettings = async (input: AISettingsInput) => {
    const result = await api.testAISettings(input);

    notify("AI 服务连接成功");

    return result;
  };

  const listAIModels = async (input: AISettingsInput) => {
    const result = await api.listAIModels(input);

    return result.models;
  };

  const saveWorkspace = async (input: WorkspaceSettings) => {
    const saved = await api.updateWorkspace(input);

    setState((current) =>
      current ? { ...current, workspace: saved } : current,
    );
    notify("工作区设置已保存");
  };

  const addMember = async (
    name: string,
    email: string,
    password: string,
    role: UserRole,
  ) => {
    await api.createUser({ name, email, password, role });
    await refresh();
    notify("成员已添加");
  };

  const changeMemberRole = async (id: string, role: UserRole) => {
    await api.updateUser(id, { role });
    await refresh();
    notify("成员角色已更新");
  };

  const toggleMember = async (id: string, active: boolean) => {
    await api.updateUser(id, { active });
    await refresh();
    notify(active ? "成员已启用" : "成员已禁用");
  };

  const resetPassword = async (id: string, password: string) => {
    await api.updateUser(id, { password });
    notify("密码已重置");
  };

  const changePassword = async (
    currentPassword: string,
    newPassword: string,
  ) => {
    const session = await api.changePassword(currentPassword, newPassword);

    setSession(session);
    setState((current) =>
      current ? { ...current, currentUser: session.user } : current,
    );
    setPasswordOpen(false);
    notify("密码已修改，其他会话已失效");
  };

  const navigate = (next: View) => {
    if (next === "admin") {
      window.location.href = "/admin";

      return;
    }
    if (next === "board" || next === "teams") {
      if (initialView !== next) window.location.href = `/${next}`;
      else setView(next);

      return;
    }
    if (initialView === "board" || initialView === "teams") {
      window.location.href = next === "overview" ? "/" : `/?view=${next}`;

      return;
    }
    setView(next);
  };

  if (!hydrated) return <LoadingScreen label="正在加载工作区…" />;

  if (!state) {
    return (
      <div className="app-loading">
        <BrandMark size="lg" />
        <span>{loadError ?? "工作区暂时无法访问"}</span>
        <div className="loading-actions">
          <button
            className="btn btn-primary"
            type="button"
            onClick={() => {
              setHydrated(false);
              refresh()
                .catch((error: unknown) => {
                  if (isUnauthorized(error)) leave();
                  else setLoadError(messageOf(error, "加载工作区失败"));
                })
                .finally(() => setHydrated(true));
            }}
          >
            <Icon name="refresh" size={15} />
            重试
          </button>
          <button className="btn btn-ghost" type="button" onClick={leave}>
            返回登录
          </button>
        </div>
      </div>
    );
  }

  return (
    <AppShell
      isAdmin={Boolean(isAdmin)}
      lastSynced={lastSynced}
      notifications={state.notifications}
      query={query}
      searchRef={searchRef}
      user={state.currentUser}
      view={view}
      workspaceDescription={state.workspace.description}
      workspaceName={state.workspace.name}
      onChangePassword={() => setPasswordOpen(true)}
      onLogout={leave}
      onMarkRead={markNotificationsRead}
      onNavigate={navigate}
      onQuery={setQuery}
      onSelectProject={openProjectPage}
    >
      {view === "overview" ? (
        <Overview
          canCreate={canCreateProject}
          isFiltered={query.trim() !== ""}
          projects={filteredProjects}
          state={state}
          onClearFilter={() => setQuery("")}
          onCreate={openCreatePage}
          onMarkRead={markNotificationsRead}
          onNavigate={navigate}
          onSelect={openProject}
        />
      ) : null}
      {view === "board" ? (
        <Board
          aiLoading={aiLoading}
          canCreate={canCreateProject}
          canDelete={canDeleteProject}
          canEdit={canEditProject}
          isFiltered={isFiltered}
          projects={filteredProjects}
          setTagFilter={setTagFilter}
          tagFilter={tagFilter}
          tags={tags}
          onAnalyze={runAIAnalysis}
          onClearFilter={clearFilter}
          onCreate={openCreatePage}
          onDelete={setDeleteTarget}
          onMove={moveProject}
          onSelect={openProject}
        />
      ) : null}
      {view === "teams" ? (
        <TeamCenter
          state={state}
          onRefresh={async () => {
            await refresh();
          }}
          onToast={notify}
        />
      ) : null}
      {view === "documents" ? (
        <Documents
          projects={state.projects}
          onGenerate={generateDocument}
          onSelect={openProject}
        />
      ) : null}
      {view === "integrations" ? (
        <Integrations
          state={state}
          onListModels={listAIModels}
          onSave={saveWebhook}
          onSaveAI={saveAISettings}
          onSaveWorkspace={saveWorkspace}
          onTest={testWebhook}
          onTestAI={testAISettings}
          onToast={notify}
        />
      ) : null}
      {view === "members" ? (
        <Members
          state={state}
          onAdd={addMember}
          onReset={resetPassword}
          onRole={changeMemberRole}
          onToast={notify}
          onToggle={toggleMember}
        />
      ) : null}
      {view === "logs" ? <AuditLogs logs={logs} /> : null}

      {selectedProject ? (
        <ProjectDrawer
          aiLoading={aiLoading === selectedProject.id}
          canDelete={canDeleteProject(selectedProject)}
          canEdit={canEditProject(selectedProject)}
          currentUserID={state.currentUser.id}
          currentUserInitials={state.currentUser.initials}
          currentUserName={state.currentUser.name}
          currentUserRole={state.currentUser.role}
          project={selectedProject}
          users={state.users}
          onAnalyze={runAIAnalysis}
          onClose={() => setSelectedId(null)}
          onComment={addComment}
          onDelete={setDeleteTarget}
          onGenerate={generateDocument}
          onGraduate={graduateProject}
          onMove={moveProject}
          onRefresh={refresh}
          onUpdate={saveProjectDetails}
        />
      ) : null}
      {isPasswordOpen ? (
        <ChangePasswordModal
          onClose={() => setPasswordOpen(false)}
          onSubmit={changePassword}
        />
      ) : null}
      {deleteTarget ? (
        <ConfirmProjectDelete
          busy={deleting}
          project={deleteTarget}
          onCancel={() => {
            if (!deleting) setDeleteTarget(null);
          }}
          onConfirm={() => void deleteProject()}
        />
      ) : null}
      {toast && toastHost
        ? createPortal(
            <Toast key={toast.id} text={toast.text} tone={toast.tone} />,
            toastHost,
          )
        : null}
    </AppShell>
  );
}
