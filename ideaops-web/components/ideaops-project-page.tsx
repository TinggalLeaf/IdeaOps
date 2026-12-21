"use client";

import type { AppState, Project, ProjectStatus } from "./ideaops-types";

import * as React from "react";

import {
  PHASE_META,
  PIPELINE_STAGES,
  STATUS_META,
  STATUS_ORDER,
} from "./ideaops-data";
import { ConfirmProjectDelete, Modal } from "./ideaops-project-detail";
import { ThemeToggle } from "./ideaops-shell";
import {
  Avatar,
  BrandMark,
  Icon,
  LoadingScreen,
  Score,
  StageBadge,
} from "./ideaops-ui";
import { MarkdownComposer } from "./markdown-composer";
import { MarkdownView } from "./markdown-view";
import { RepositoryBrowser } from "./repository-browser";
import { CommentHistoryModal } from "./comment-history";
import { ClientPicker, DeliveryPanel } from "./ideaops-delivery";

import { APIError, api } from "@/lib/api";
import { projectCode } from "@/lib/format";
import { clearSession, getSession } from "@/lib/session";

export function ProjectPage() {
  const [projectID, setProjectID] = React.useState("");
  const [project, setProject] = React.useState<Project | null>(null);
  const [workspace, setWorkspace] = React.useState<AppState | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState("");
  const [notice, setNotice] = React.useState("");
  const [busy, setBusy] = React.useState("");
  const [comment, setComment] = React.useState("");
  const [confirmComment, setConfirmComment] = React.useState("");
  const [historyComment, setHistoryComment] = React.useState("");
  const [editingComment, setEditingComment] = React.useState("");
  const [editBody, setEditBody] = React.useState("");
  const [confirmProject, setConfirmProject] = React.useState(false);
  const [confirmGraduate, setConfirmGraduate] = React.useState(false);
  const [designIndex, setDesignIndex] = React.useState(0);
  const [editingDesign, setEditingDesign] = React.useState(false);
  const [designDraft, setDesignDraft] = React.useState("");

  const DESIGN_COMMENT_TEMPLATES = [
    {
      label: "新增功能",
      text: "【新增功能】\n- 功能名称：\n- 使用场景：\n- 验收标准：\n",
    },
    {
      label: "修改功能",
      text: "【修改功能】\n- 功能名称：\n- 当前问题：\n- 期望调整：\n",
    },
    {
      label: "移除功能",
      text: "【移除功能】\n- 功能名称：\n- 移除原因：\n",
    },
    {
      label: "可行性分析",
      text: "【可行性分析】\n- 技术可行性：\n- 成本与周期：\n- 主要风险：\n",
    },
    { label: "询问 AI", text: "@AI " },
  ];

  const leave = React.useCallback(() => {
    clearSession();
    window.location.href = "/login";
  }, []);

  const refresh = React.useCallback(async () => {
    if (!projectID) return;
    try {
      const [nextProject, nextWorkspace] = await Promise.all([
        api.getProject(projectID),
        api.bootstrap(),
      ]);

      setProject(nextProject);
      setWorkspace(nextWorkspace);
      setError("");
    } catch (loadError) {
      if (loadError instanceof APIError && loadError.status === 401) {
        leave();

        return;
      }
      setError(loadError instanceof Error ? loadError.message : "项目加载失败");
    } finally {
      setLoading(false);
    }
  }, [leave, projectID]);

  React.useEffect(() => {
    if (!getSession()) {
      leave();

      return;
    }
    const id = new URLSearchParams(window.location.search).get("id") ?? "";

    setProjectID(id);
    if (!id) {
      setError("缺少项目 ID");
      setLoading(false);
    }
  }, [leave]);

  React.useEffect(() => {
    if (projectID) void refresh();
  }, [projectID, refresh]);

  React.useEffect(() => {
    if (!projectID) return;
    const sync = () => {
      if (document.visibilityState === "visible") void refresh();
    };
    const timer = window.setInterval(sync, 6000);

    document.addEventListener("visibilitychange", sync);

    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", sync);
    };
  }, [projectID, refresh]);

  const waitForJob = async (jobId: string) => {
    for (let attempt = 0; attempt < 320; attempt += 1) {
      await new Promise((resolve) => window.setTimeout(resolve, 600));
      const snapshot = await api.bootstrap();
      const job = snapshot.aiJobs.find((item) => item.id === jobId);

      if (job?.status === "failed") throw new Error(job.error || "AI 任务失败");
      if (job?.status === "succeeded") return;
    }
    throw new Error("AI 任务超时，请稍后刷新查看");
  };

  const perform = async (key: string, task: () => Promise<void>) => {
    if (busy) return;
    setBusy(key);
    setNotice("");
    try {
      await task();
    } catch (actionError) {
      if (actionError instanceof APIError && actionError.status === 401) {
        leave();

        return;
      }
      setNotice(
        actionError instanceof Error ? actionError.message : "操作失败",
      );
    } finally {
      setBusy("");
    }
  };

  const analyze = () =>
    perform("analysis", async () => {
      const queued = await api.analyzeProject(projectID);

      await waitForJob(queued.jobId);
      await refresh();
      setNotice("AI 分析已完成");
    });

  const submitComment = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!comment.trim()) return;
    void perform("comment", async () => {
      const created = await api.createComment(projectID, comment.trim());

      setComment("");
      await refresh();
      if (created.jobId) await waitForJob(created.jobId);
      await refresh();
      setNotice(created.jobId ? "评论已发布，AI 回复已完成" : "评论已发布");
    });
  };

  const generateDocument = () =>
    perform("document", async () => {
      const queued = await api.generateDocument(projectID);

      await waitForJob(queued.jobId);
      await refresh();
      setNotice("项目文档已生成");
    });

  const generateDesignDocument = () =>
    perform("design-document", async () => {
      const queued = await api.generateDesignDocument(projectID);

      await waitForJob(queued.jobId);
      setDesignIndex(0);
      await refresh();
      setNotice("设计文档已更新");
    });

  const saveDesignDocument = () =>
    perform("design-save", async () => {
      if (!designDraft.trim()) return;
      await api.saveDesignDocument(
        projectID,
        designDraft.trim(),
        "手动编辑设计文档",
      );
      setEditingDesign(false);
      setDesignIndex(0);
      await refresh();
      setNotice("设计文档已保存");
    });

  const graduate = () =>
    perform("graduate", async () => {
      const updated = await api.graduateProject(projectID);

      setProject(updated);
      setConfirmGraduate(false);
      setEditingDesign(false);
      setNotice("项目已转入正式开发，定稿设计文档已迁移为项目文档");
    });

  const deleteComment = (commentID: string) =>
    perform(`comment-${commentID}`, async () => {
      await api.deleteComment(projectID, commentID);
      setConfirmComment("");
      await refresh();
      setNotice("评论已删除；管理员仍可查看删除记录");
    });

  const saveComment = (commentID: string) =>
    perform(`comment-${commentID}`, async () => {
      if (!editBody.trim()) return;
      await api.updateComment(projectID, commentID, editBody.trim());
      setEditingComment("");
      await refresh();
      setNotice("评论已修改，版本 Diff 已保存");
    });

  const move = (status: ProjectStatus) =>
    perform("status", async () => {
      const updated = await api.updateProject(projectID, status);

      setProject(updated);
      setNotice(`项目已移动到${STATUS_META[status].label}`);
    });

  const removeProject = () =>
    perform("delete-project", async () => {
      await api.deleteProject(projectID);
      window.location.href = "/board";
    });

  if (loading) return <LoadingScreen label="正在加载项目页面…" />;
  if (!project || !workspace || error) {
    return (
      <main className="app-loading">
        <BrandMark size="lg" />
        <h1>无法打开项目</h1>
        <span>{error || "项目不存在"}</span>
        <button
          className="btn btn-primary"
          type="button"
          onClick={() => {
            window.location.href = "/board";
          }}
        >
          <Icon name="arrow" size={15} />
          返回项目看板
        </button>
      </main>
    );
  }

  const current = workspace.currentUser;
  const isAdmin = current.role === "admin";
  const teamRole = workspace.teams.find(
    (team) => team.id === project.teamId,
  )?.role;
  const isTeamOwner = teamRole === "owner";
  const canEdit = isAdmin || Boolean(teamRole);
  const canDelete = isAdmin || isTeamOwner || project.ownerId === current.id;
  const isDesign = project.phase === "design";
  const designVersions = project.designVersions ?? [];
  const designVersion =
    designVersions.length > 0
      ? designVersions[Math.min(designIndex, designVersions.length - 1)]
      : undefined;

  return (
    <div className="issue-page">
      <header className="issue-topbar">
        <div className="issue-topbar-inner">
          <button
            className="issue-brand"
            type="button"
            onClick={() => {
              window.location.href = "/";
            }}
          >
            <BrandMark />
            <strong>{workspace.workspace.name}</strong>
          </button>
          <button
            className="btn btn-ghost btn-sm"
            type="button"
            onClick={() => {
              window.location.href = "/board";
            }}
          >
            <Icon name="board" size={15} />
            项目看板
          </button>
          <div className="issue-account">
            <ThemeToggle />
            <Avatar initials={current.initials} name={current.name} />
            <button
              aria-label="退出登录"
              className="icon-btn"
              title="退出登录"
              type="button"
              onClick={leave}
            >
              <Icon name="logout" size={16} />
            </button>
          </div>
        </div>
      </header>

      <main className="issue-container">
        <nav aria-label="项目路径" className="issue-breadcrumb">
          <button
            type="button"
            onClick={() => {
              window.location.href = "/board";
            }}
          >
            项目
          </button>
          <Icon name="chevron" size={13} />
          <span>{projectCode(project.id)}</span>
        </nav>

        <section className="issue-hero">
          <div>
            <div className="issue-status-row">
              <StageBadge status={project.status} />
              <span className={`phase-badge phase-${project.phase}`}>
                {PHASE_META[project.phase].label}
              </span>
              <span className="issue-number">
                #{projectCode(project.id).replace("IDEA-", "")}
              </span>
            </div>
            <h1>{project.title}</h1>
            <p className="issue-summary">{project.summary}</p>
            <p>
              <strong>{project.owner}</strong> 创建的项目 · 最近更新{" "}
              {project.updatedAt}
            </p>
            <div className="repository-project-meta">
              <span>
                <Icon name="branch" size={13} />
                main
              </span>
              <span>
                <Icon name="code" size={13} />
                {project.teamName} / {projectCode(project.id)}
              </span>
              <span>
                <Icon name="message" size={13} />
                {project.comments.length} 条讨论
              </span>
              {project.tags.map((tag) => (
                <span key={tag}>
                  <Icon name="tag" size={12} />
                  {tag}
                </span>
              ))}
            </div>
          </div>
          <div className="issue-hero-actions">
            {isDesign && canDelete ? (
              <button
                className="btn btn-primary"
                disabled={Boolean(busy)}
                type="button"
                onClick={() => setConfirmGraduate(true)}
              >
                <Icon name="check" size={16} />
                {busy === "graduate" ? "处理中…" : "转入正式开发"}
              </button>
            ) : null}
            <button
              className="btn btn-outline"
              disabled={!canEdit || Boolean(busy)}
              type="button"
              onClick={analyze}
            >
              <Icon name="spark" size={16} />
              {busy === "analysis" ? "AI 分析中…" : "AI 分析"}
            </button>
            {canDelete ? (
              <button
                className="btn btn-ghost danger-action"
                type="button"
                onClick={() => setConfirmProject(true)}
              >
                <Icon name="trash" size={15} />
                删除项目
              </button>
            ) : null}
          </div>
        </section>

        {notice ? (
          <p className="issue-notice" role="status">
            <Icon name="info" size={15} />
            {notice}
          </p>
        ) : null}

        <div className="issue-layout">
          <div className="issue-main">
            {isDesign ? (
              <section className="issue-design-doc">
                <div className="issue-section-head">
                  <div>
                    <h2>设计文档</h2>
                    <p>
                      {designVersions.length} 个版本 ·
                      团队在设计阶段评审可行性、提交功能增删改需求，AI
                      会根据讨论自动更新本文档
                    </p>
                  </div>
                  <div className="panel-tools">
                    {designVersions.length > 1 ? (
                      <select
                        aria-label="选择设计文档版本"
                        value={Math.min(designIndex, designVersions.length - 1)}
                        onChange={(event) =>
                          setDesignIndex(Number(event.target.value))
                        }
                      >
                        {designVersions.map((item, index) => (
                          <option key={item.id} value={index}>
                            {item.label} · {item.createdAt}
                          </option>
                        ))}
                      </select>
                    ) : null}
                    <button
                      className="btn btn-outline btn-sm"
                      disabled={!canEdit || Boolean(busy)}
                      type="button"
                      onClick={() => {
                        setDesignDraft(designVersion?.content ?? "");
                        setEditingDesign(true);
                      }}
                    >
                      <Icon name="edit" size={14} />
                      编辑
                    </button>
                    <button
                      className="btn btn-outline btn-sm"
                      disabled={!canEdit || Boolean(busy)}
                      type="button"
                      onClick={generateDesignDocument}
                    >
                      <Icon name="spark" size={14} />
                      {busy === "design-document"
                        ? "更新中…"
                        : "AI 更新设计文档"}
                    </button>
                  </div>
                </div>
                {editingDesign ? (
                  <div className="comment-edit-panel">
                    <MarkdownComposer
                      label="编辑设计文档"
                      placeholder="维护可行性分析、需求与功能设计…"
                      rows={14}
                      value={designDraft}
                      onChange={setDesignDraft}
                    />
                    <div className="comment-edit-actions">
                      <button
                        className="btn btn-ghost btn-sm"
                        type="button"
                        onClick={() => setEditingDesign(false)}
                      >
                        取消
                      </button>
                      <button
                        className="btn btn-primary btn-sm"
                        disabled={!designDraft.trim() || busy === "design-save"}
                        type="button"
                        onClick={() => void saveDesignDocument()}
                      >
                        保存为新版本
                      </button>
                    </div>
                  </div>
                ) : designVersion ? (
                  <div className="issue-post-body">
                    <p className="design-doc-meta">
                      {designVersion.label} · {designVersion.author} ·{" "}
                      {designVersion.createdAt} · {designVersion.changeSummary}
                    </p>
                    <MarkdownView content={designVersion.content} />
                  </div>
                ) : (
                  <div className="issue-empty">
                    <Icon name="file" size={22} />
                    <strong>还没有设计文档</strong>
                    <span>
                      先在下方用模板提交需求与可行性意见，再点击「AI
                      更新设计文档」生成首版；也可以直接手动编辑。
                    </span>
                  </div>
                )}
              </section>
            ) : null}

            <RepositoryBrowser
              canEdit={canEdit}
              project={project}
              onChange={refresh}
            />

            <DeliveryPanel
              aiEnabled={workspace.aiEnabled}
              canEdit={canEdit}
              project={project}
              waitForJob={waitForJob}
              onProjectUpdate={setProject}
            />

            <section className="issue-discussion">
              <div className="issue-section-head">
                <div>
                  <h2>讨论记录</h2>
                  <p>
                    {project.comments.length} 条评论 · 使用 @AI 请求智能回复
                  </p>
                </div>
                <Icon name="message" size={18} />
              </div>
              <div className="issue-timeline">
                {project.comments.map((item) => {
                  const ownComment =
                    !item.isAI &&
                    (item.authorId
                      ? item.authorId === current.id
                      : item.author === current.name);
                  const canEditComment =
                    !item.deletedAt && (isAdmin || ownComment);
                  const canDeleteComment =
                    canEditComment ||
                    (isTeamOwner && item.isAI && !item.deletedAt);

                  return (
                    <article
                      key={item.id}
                      className={`${item.isAI ? "issue-post issue-ai-post" : "issue-post"} ${item.deletedAt ? "comment-deleted" : ""}`}
                    >
                      <header className="issue-post-head">
                        <Avatar initials={item.initials} name={item.author} />
                        <div>
                          <strong>{item.author}</strong>
                          <span>
                            {item.isAI ? "AI 生成的回复" : "项目讨论"}
                          </span>
                        </div>
                        {item.isAI ? (
                          <span className="ai-badge">
                            <Icon name="spark" size={11} />
                            AI
                          </span>
                        ) : null}
                        {item.updatedAt ? (
                          <button
                            className="comment-edited-badge"
                            type="button"
                            onClick={() => setHistoryComment(item.id)}
                          >
                            ✏️ 已修改
                          </button>
                        ) : null}
                        {item.deletedAt ? (
                          <span className="comment-deleted-badge">
                            🗑️ 已删除
                          </span>
                        ) : null}
                        <time>{item.createdAt}</time>
                        <button
                          aria-label={`查看 ${item.author} 的评论历史`}
                          className="icon-btn"
                          title="查看修改历史"
                          type="button"
                          onClick={() => setHistoryComment(item.id)}
                        >
                          <Icon name="history" size={14} />
                        </button>
                        {canEditComment ? (
                          <button
                            aria-label={`修改 ${item.author} 的评论`}
                            className="icon-btn"
                            title="修改评论"
                            type="button"
                            onClick={() => {
                              setEditingComment(item.id);
                              setEditBody(item.body);
                            }}
                          >
                            <Icon name="edit" size={14} />
                          </button>
                        ) : null}
                        {canDeleteComment ? (
                          <button
                            aria-label={`删除 ${item.author} 的评论`}
                            className="icon-btn danger-action"
                            title="删除评论"
                            type="button"
                            onClick={() => setConfirmComment(item.id)}
                          >
                            <Icon name="trash" size={14} />
                          </button>
                        ) : null}
                      </header>
                      {item.deletedAt ? (
                        <p className="comment-delete-meta">
                          由 {item.deletedBy} 于 {item.deletedAt}{" "}
                          删除，仅管理员可见。
                        </p>
                      ) : null}
                      {editingComment === item.id ? (
                        <div className="comment-edit-panel">
                          <MarkdownComposer
                            label={`修改 ${item.author} 的评论`}
                            placeholder="修改评论内容…"
                            rows={5}
                            value={editBody}
                            onChange={setEditBody}
                          />
                          <div className="comment-edit-actions">
                            <button
                              className="btn btn-ghost btn-sm"
                              type="button"
                              onClick={() => setEditingComment("")}
                            >
                              取消
                            </button>
                            <button
                              className="btn btn-primary btn-sm"
                              disabled={
                                !editBody.trim() ||
                                busy === `comment-${item.id}`
                              }
                              type="button"
                              onClick={() => void saveComment(item.id)}
                            >
                              保存修改
                            </button>
                          </div>
                        </div>
                      ) : (
                        <div className="issue-post-body">
                          <MarkdownView content={item.body} />
                        </div>
                      )}
                      {confirmComment === item.id ? (
                        <div className="comment-delete-confirm" role="alert">
                          <span>
                            确认删除这条评论？删除后仅管理员可见，修改历史会保留。
                          </span>
                          <button
                            className="btn btn-ghost btn-sm"
                            type="button"
                            onClick={() => setConfirmComment("")}
                          >
                            取消
                          </button>
                          <button
                            className="btn btn-danger btn-sm"
                            disabled={busy === `comment-${item.id}`}
                            type="button"
                            onClick={() => void deleteComment(item.id)}
                          >
                            {busy === `comment-${item.id}`
                              ? "删除中…"
                              : "确认删除"}
                          </button>
                        </div>
                      ) : null}
                    </article>
                  );
                })}
                {project.comments.length === 0 ? (
                  <div className="issue-empty">
                    <Icon name="message" size={22} />
                    <strong>还没有讨论</strong>
                    <span>补充背景、决策或问题，让项目持续向前。</span>
                  </div>
                ) : null}
              </div>
            </section>

            <form className="issue-comment-form" onSubmit={submitComment}>
              <Avatar initials={current.initials} name={current.name} />
              <div>
                <label htmlFor="issue-comment">添加评论</label>
                {isDesign ? (
                  <div className="template-row">
                    <span>评审模板：</span>
                    {DESIGN_COMMENT_TEMPLATES.map((template) => (
                      <button
                        key={template.label}
                        className="btn btn-ghost btn-sm"
                        type="button"
                        onClick={() =>
                          setComment((currentText) =>
                            currentText && !currentText.endsWith("\n")
                              ? `${currentText}\n${template.text}`
                              : currentText + template.text,
                          )
                        }
                      >
                        {template.label}
                      </button>
                    ))}
                  </div>
                ) : null}
                <MarkdownComposer
                  id="issue-comment"
                  label="添加评论"
                  placeholder="记录决策、提出问题，支持 Markdown；输入 @AI 请求分析…"
                  rows={6}
                  value={comment}
                  onChange={setComment}
                />
                <div className="issue-comment-actions">
                  <small>普通评论不会触发 AI，包含 @AI 时才会请求回复。</small>
                  <button
                    className="btn btn-primary"
                    disabled={!comment.trim() || Boolean(busy)}
                    type="submit"
                  >
                    <Icon name="send" size={15} />
                    {busy === "comment" ? "发布中…" : "发布评论"}
                  </button>
                </div>
              </div>
            </form>
          </div>

          <aside className="issue-sidebar">
            <section className="issue-side-section">
              <h2>项目阶段</h2>
              <div className="issue-score">
                <span className={`phase-badge phase-${project.phase}`}>
                  {PHASE_META[project.phase].label}
                </span>
              </div>
              <p className="issue-doc-count">
                {isDesign
                  ? "设计定稿后由负责人确认转入正式开发。"
                  : "设计文档已锁定，正式项目文档持续演进。"}
              </p>
            </section>
            <section className="issue-side-section">
              <h2>项目状态</h2>
              <select
                aria-label="项目页面状态"
                disabled={!canEdit || Boolean(busy)}
                value={project.status}
                onChange={(event) =>
                  void move(event.target.value as ProjectStatus)
                }
              >
                {STATUS_ORDER.map((status) => (
                  <option key={status} value={status}>
                    {STATUS_META[status].label}
                  </option>
                ))}
              </select>
            </section>
            <section className="issue-side-section">
              <h2>AI 可行性</h2>
              <div className="issue-score">
                <Score value={project.aiScore} />
                <span>{project.aiLabel}</span>
              </div>
            </section>
            <section className="issue-side-section">
              <h2>负责人</h2>
              <div className="issue-person">
                <Avatar
                  initials={project.ownerInitials}
                  name={project.owner}
                  size="sm"
                />
                <span>{project.owner}</span>
              </div>
            </section>
            <section className="issue-side-section">
              <h2>
                成员 <span>{project.members.length}</span>
              </h2>
              <div className="issue-members">
                {project.members.map((member) => (
                  <div key={member} className="issue-person">
                    <Avatar
                      initials={member.slice(0, 1)}
                      name={member}
                      size="sm"
                    />
                    <span>{member}</span>
                  </div>
                ))}
              </div>
            </section>
            <section className="issue-side-section">
              <h2>标签</h2>
              <div className="tag-row">
                {project.tags.map((tag) => (
                  <span key={tag} className="tag">
                    #{tag}
                  </span>
                ))}
              </div>
            </section>
            <section className="issue-side-section">
              <h2>主流程阶段</h2>
              <div className="issue-score">
                <span className="phase-badge phase-development">
                  {PIPELINE_STAGES.find(
                    (item) => item.id === project.deliveryStage,
                  )?.label ?? project.deliveryStage}
                </span>
              </div>
            </section>
            <section className="issue-side-section">
              <ClientPicker
                canEdit={canDelete}
                project={project}
                onChange={() => undefined}
              />
            </section>
            <section className="issue-side-section">
              <h2>工程仓库</h2>
              <p className="issue-doc-count">
                README.md · docs/ARCHITECTURE.md
              </p>
              <p className="issue-doc-count">
                在评论中要求 @AI 新建或修改文件，操作会写入审计。
              </p>
              <button
                className="btn btn-outline btn-sm"
                disabled={!canEdit || Boolean(busy)}
                type="button"
                onClick={generateDocument}
              >
                <Icon name="spark" size={14} />
                {busy === "document" ? "生成中…" : "生成到 docs/"}
              </button>
            </section>
          </aside>
        </div>
      </main>

      {historyComment ? (
        <CommentHistoryModal
          commentId={historyComment}
          projectId={projectID}
          onClose={() => setHistoryComment("")}
        />
      ) : null}
      {confirmGraduate ? (
        <Modal
          className="modal confirm-modal"
          onClose={() => setConfirmGraduate(false)}
        >
          <div className="confirm-content">
            <span className="confirm-icon">
              <Icon name="check" size={22} />
            </span>
            <div>
              <span className="section-kicker">设计定稿</span>
              <h2>将「{project.title}」转入正式开发？</h2>
            </div>
            <p>
              确认后进入正式开发：设计文档锁定，最新设计版本会迁移为首个正式项目文档，
              之后的讨论用于更新项目工程文档。
            </p>
            <dl className="confirm-stats">
              <div>
                <dt>设计版本</dt>
                <dd>{designVersions.length} 个</dd>
              </div>
              <div>
                <dt>讨论</dt>
                <dd>{project.comments.length} 条</dd>
              </div>
              <div>
                <dt>项目成员</dt>
                <dd>{project.members.length} 人</dd>
              </div>
            </dl>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                disabled={Boolean(busy)}
                type="button"
                onClick={() => setConfirmGraduate(false)}
              >
                取消
              </button>
              <button
                className="btn btn-primary"
                disabled={Boolean(busy)}
                type="button"
                onClick={() => void graduate()}
              >
                <Icon name="check" size={15} />
                {busy === "graduate" ? "正在转入…" : "确认转入正式开发"}
              </button>
            </div>
          </div>
        </Modal>
      ) : null}
      {confirmProject ? (
        <ConfirmProjectDelete
          busy={busy === "delete-project"}
          project={project}
          onCancel={() => setConfirmProject(false)}
          onConfirm={removeProject}
        />
      ) : null}
    </div>
  );
}
