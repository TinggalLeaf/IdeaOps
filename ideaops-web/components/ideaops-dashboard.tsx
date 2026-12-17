"use client";

import type {
  AppState,
  AuditLog,
  Project,
  ProjectStatus,
} from "./ideaops-types";

import { createPortal } from "react-dom";
import * as React from "react";

import { STATUS_META } from "./ideaops-data";
import { ALL_TAGS, Board } from "./ideaops-board";
import { Documents } from "./ideaops-documents";
import { Overview } from "./ideaops-overview";
import { CreateModal, ProjectDrawer } from "./ideaops-project-detail";
import { AuditLogs, Integrations, Members } from "./ideaops-settings";
import { AppShell, type View } from "./ideaops-shell";
import {
  BrandMark,
  Icon,
  LoadingScreen,
  Toast,
  type ToastTone,
} from "./ideaops-ui";

import { clearSession, getSession } from "@/lib/session";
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
  const [query, setQuery] = React.useState("");
  const [tagFilter, setTagFilter] = React.useState(ALL_TAGS);
  const [isCreateOpen, setCreateOpen] = React.useState(false);
  const [aiLoading, setAiLoading] = React.useState<string | null>(null);
  const [toast, setToast] = React.useState<ToastState | null>(null);
  const [logs, setLogs] = React.useState<AuditLog[]>([]);
  const [lastSynced, setLastSynced] = React.useState<Date | null>(null);
  const [toastHost, setToastHost] = React.useState<Element | null>(null);
  const searchRef = React.useRef<HTMLInputElement>(null);

  const notify = React.useCallback(
    (text: string, tone: ToastTone = "success") => {
      setToast({ id: Date.now(), text, tone });
    },
    [],
  );

  const refresh = React.useCallback(async () => {
    const next = await api.bootstrap();

    setState(next);
    setLastSynced(new Date());
    setLoadError(null);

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
    const timer = window.setInterval(() => {
      refresh().catch((error: unknown) => {
        if (isUnauthorized(error)) leave();
      });
    }, 4000);

    return () => window.clearInterval(timer);
  }, [leave, refresh]);

  const isAdmin = state?.currentUser.role === "admin";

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
    setToastHost(document.querySelector("dialog[open]") ?? document.body);
  }, [toast, selectedId, isCreateOpen]);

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
      (isAdmin ||
        project.owner === state.currentUser.name ||
        project.members.includes(state.currentUser.name)),
    );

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
      const baseline = project.comments.length;

      await api.analyzeProject(project.id);
      const next = await waitForChange((snapshot) => {
        const updated = snapshot.projects.find(
          (item) => item.id === project.id,
        );

        return Boolean(updated && updated.comments.length > baseline);
      });

      if (!next) throw new Error("AI 分析超时，请稍后刷新");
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
    const project = projects.find((item) => item.id === projectId);
    const baseline = project?.comments.length ?? 0;

    try {
      await api.createComment(projectId, body.trim(), replyTo);
      await refresh();
      notify("评论已发布，AI 正在回复", "info");
      setAiLoading(projectId);
      void waitForChange((snapshot) => {
        const updated = snapshot.projects.find((item) => item.id === projectId);

        return Boolean(updated && updated.comments.length > baseline + 1);
      }).finally(() => setAiLoading(null));
    } catch (error) {
      setAiLoading(null);
      notify(messageOf(error, "评论发布失败"), "error");
    }
  };

  const createProject = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    const title = String(form.get("title") ?? "").trim();
    const summary = String(form.get("summary") ?? "").trim();
    const tagsValue = String(form.get("tags") ?? "AI");

    if (!title || !summary) return false;
    try {
      const created = await api.createProject({
        title,
        summary,
        tags: tagsValue
          .split(",")
          .map((tag) => tag.trim())
          .filter(Boolean),
      });

      await refresh();
      setCreateOpen(false);
      setSelectedId(created.id);
      notify("想法已加入看板，AI 正在分析", "info");
      setAiLoading(created.id);
      void waitForChange((snapshot) => {
        const project = snapshot.projects.find(
          (item) => item.id === created.id,
        );

        return Boolean(project && project.aiLabel !== "AI 分析中");
      }).finally(() => setAiLoading(null));

      return true;
    } catch (error) {
      notify(messageOf(error, "创建想法失败"), "error");

      return false;
    }
  };

  const generateDocument = async (project: Project) => {
    try {
      const baseline = project.documentVersions.length;

      await api.generateDocument(project.id);
      const next = await waitForChange((snapshot) => {
        const updated = snapshot.projects.find(
          (item) => item.id === project.id,
        );

        return Boolean(updated && updated.documentVersions.length > baseline);
      });

      if (!next) throw new Error("文档生成超时，请稍后刷新");
      notify("AI 已生成新的项目文档");
    } catch (error) {
      notify(messageOf(error, "文档生成失败"), "error");
      throw error;
    }
  };

  const saveDocument = async (project: Project, content: string) => {
    if (!content.trim()) return;
    try {
      const version = await api.saveDocument(
        project.id,
        content,
        "手动编辑项目文档",
      );

      await refresh();
      notify(`已保存新版本 · ${version.label}`);
    } catch (error) {
      notify(messageOf(error, "文档保存失败"), "error");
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
  ) => {
    await api.updateWebhook({ url, enabled, events });
    setState((current) =>
      current
        ? {
            ...current,
            webhookUrl: url,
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

  const saveAIPrompts = async (
    analysisPrompt: string,
    documentPrompt: string,
  ) => {
    await api.updateAIPrompts({ analysisPrompt, documentPrompt });
    setState((current) =>
      current
        ? {
            ...current,
            aiAnalysisPrompt: analysisPrompt,
            aiDocumentPrompt: documentPrompt,
          }
        : current,
    );
    notify("AI Prompt 已保存");
  };

  const addMember = async (name: string, email: string) => {
    await api.createUser({ name, email, role: "member" });
    await refresh();
    notify("成员已添加");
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

  const uploadImage = async (file: File) => {
    const result = await api.upload(file);

    return result.url;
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
      onLogout={leave}
      onMarkRead={markNotificationsRead}
      onNavigate={setView}
      onQuery={setQuery}
    >
      {view === "overview" ? (
        <Overview
          isFiltered={query.trim() !== ""}
          projects={filteredProjects}
          state={state}
          onClearFilter={() => setQuery("")}
          onCreate={() => setCreateOpen(true)}
          onMarkRead={markNotificationsRead}
          onNavigate={(next) => setView(next)}
          onSelect={setSelectedId}
        />
      ) : null}
      {view === "board" ? (
        <Board
          aiLoading={aiLoading}
          canEdit={canEditProject}
          isFiltered={isFiltered}
          projects={filteredProjects}
          setTagFilter={setTagFilter}
          tagFilter={tagFilter}
          tags={tags}
          onAnalyze={runAIAnalysis}
          onClearFilter={clearFilter}
          onCreate={() => setCreateOpen(true)}
          onMove={moveProject}
          onSelect={setSelectedId}
        />
      ) : null}
      {view === "documents" ? (
        <Documents
          projects={state.projects}
          onGenerate={generateDocument}
          onSelect={setSelectedId}
        />
      ) : null}
      {view === "integrations" ? (
        <Integrations
          state={state}
          onSave={saveWebhook}
          onSavePrompts={saveAIPrompts}
          onTest={testWebhook}
          onToast={notify}
        />
      ) : null}
      {view === "members" ? (
        <Members
          state={state}
          onAdd={addMember}
          onReset={resetPassword}
          onToast={notify}
          onToggle={toggleMember}
        />
      ) : null}
      {view === "logs" ? <AuditLogs logs={logs} /> : null}

      {selectedProject ? (
        <ProjectDrawer
          aiLoading={aiLoading === selectedProject.id}
          canEdit={canEditProject(selectedProject)}
          currentUserInitials={state.currentUser.initials}
          currentUserName={state.currentUser.name}
          project={selectedProject}
          onAnalyze={runAIAnalysis}
          onClose={() => setSelectedId(null)}
          onComment={addComment}
          onGenerate={generateDocument}
          onMove={moveProject}
          onSaveDocument={saveDocument}
          onUpload={uploadImage}
        />
      ) : null}
      {isCreateOpen ? (
        <CreateModal
          onClose={() => setCreateOpen(false)}
          onSubmit={createProject}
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
