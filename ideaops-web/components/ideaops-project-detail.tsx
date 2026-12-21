"use client";

import type { Project, ProjectStatus, User } from "./ideaops-types";

import * as React from "react";

import { Meter } from "./ideaops-charts";
import { PHASE_META, STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { Avatar, Icon, Score } from "./ideaops-ui";
import { MarkdownComposer } from "./markdown-composer";
import { MarkdownView } from "./markdown-view";
import { RepositoryBrowser } from "./repository-browser";
import { CommentHistoryModal } from "./comment-history";

import { projectCode } from "@/lib/format";
import { api } from "@/lib/api";

type DrawerTab = "overview" | "discussion" | "docs" | "settings";
const DRAWER_TABS: {
  id: DrawerTab;
  label: string;
  icon: "info" | "message" | "code" | "settings";
}[] = [
  { id: "overview", label: "概览", icon: "info" },
  { id: "discussion", label: "讨论", icon: "message" },
  { id: "docs", label: "仓库", icon: "code" },
  { id: "settings", label: "项目设置", icon: "settings" },
];

type ProjectUpdate = Pick<
  Project,
  | "title"
  | "summary"
  | "description"
  | "tags"
  | "members"
  | "documentIntervalMinutes"
>;

function ProjectEditForm({
  project,
  users,
  onSave,
  onCancel,
}: {
  project: Project;
  users: User[];
  onSave: (input: ProjectUpdate) => Promise<void>;
  onCancel: () => void;
}) {
  const [busy, setBusy] = React.useState(false);
  const [description, setDescription] = React.useState(project.description);

  return (
    <form
      className="project-edit-form"
      onSubmit={async (event) => {
        event.preventDefault();
        setBusy(true);
        const form = new FormData(event.currentTarget);

        try {
          const documentInterval = String(
            form.get("documentIntervalMinutes") ?? "",
          ).trim();

          await onSave({
            title: String(form.get("title") ?? "").trim(),
            summary: String(form.get("summary") ?? "").trim(),
            description: String(form.get("description") ?? "").trim(),
            tags: String(form.get("tags") ?? "")
              .split(",")
              .map((tag) => tag.trim())
              .filter(Boolean),
            members: form.getAll("members").map(String),
            documentIntervalMinutes: documentInterval
              ? Number(documentInterval)
              : null,
          });
        } finally {
          setBusy(false);
        }
      }}
    >
      <div className="form-grid two">
        <div className="field span-2">
          <label htmlFor="edit-project-title">项目名称</label>
          <input
            required
            defaultValue={project.title}
            id="edit-project-title"
            maxLength={100}
            name="title"
          />
        </div>
        <div className="field span-2">
          <label htmlFor="edit-project-summary">一句话摘要</label>
          <textarea
            required
            defaultValue={project.summary}
            id="edit-project-summary"
            name="summary"
            rows={3}
          />
        </div>
        <div className="field span-2">
          <label htmlFor="edit-project-description">详细描述</label>
          <MarkdownComposer
            id="edit-project-description"
            label="详细描述"
            name="description"
            placeholder="使用 Markdown 描述背景、目标、流程和技术约束…"
            rows={9}
            value={description}
            onChange={setDescription}
          />
        </div>
        <div className="field span-2">
          <label htmlFor="edit-project-tags">标签</label>
          <input
            defaultValue={project.tags.join(", ")}
            id="edit-project-tags"
            name="tags"
            placeholder="用逗号分隔"
          />
        </div>
        <div className="field span-2">
          <label htmlFor="edit-document-interval">
            自动文档 Cron 间隔（分钟）
          </label>
          <input
            defaultValue={project.documentIntervalMinutes ?? ""}
            id="edit-document-interval"
            max="43200"
            min="1"
            name="documentIntervalMinutes"
            placeholder="留空继承团队设置"
            type="number"
          />
          <small>项目独立设置优先于团队；留空则使用团队的统一调度。</small>
        </div>
      </div>
      <fieldset className="member-picker">
        <legend>项目成员</legend>
        <p>
          成员可以编辑项目、参与讨论和生成文档；创建者身份不会因成员调整而改变。
        </p>
        <div>
          {users
            .filter((user) => user.active)
            .map((user) => (
              <label key={user.id} className="member-option">
                <input
                  defaultChecked={
                    project.members.includes(user.name) ||
                    project.ownerId === user.id
                  }
                  disabled={
                    project.ownerId === user.id ||
                    (!project.ownerId && project.owner === user.name)
                  }
                  name="members"
                  type="checkbox"
                  value={user.name}
                />
                <Avatar initials={user.initials} name={user.name} size="sm" />
                <span>
                  <strong>{user.name}</strong>
                  <small>{user.email}</small>
                </span>
              </label>
            ))}
        </div>
      </fieldset>
      <div className="form-actions">
        <button className="btn btn-ghost" type="button" onClick={onCancel}>
          取消
        </button>
        <button className="btn btn-primary" disabled={busy} type="submit">
          <Icon name="check" size={15} />
          {busy ? "保存中…" : "保存项目设置"}
        </button>
      </div>
    </form>
  );
}

/**
 * 原生 <dialog>：showModal() 提供焦点锁定、Esc 关闭和背景 inert，
 * 关闭后焦点由浏览器归还给触发元素。
 */
export function Modal({
  className,
  onClose,
  children,
}: {
  className: string;
  onClose: () => void;
  children: React.ReactNode;
}) {
  const ref = React.useRef<HTMLDialogElement>(null);

  React.useEffect(() => {
    const dialog = ref.current;

    if (dialog && !dialog.open) dialog.showModal();
  }, []);

  return (
    // 点击 dialog 自身即点击遮罩背景（::backdrop），用于点击背景关闭。
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
    <dialog
      ref={ref}
      className={className}
      onClose={onClose}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) ref.current?.close();
      }}
    >
      <div className="dialog-inner">{children}</div>
    </dialog>
  );
}

function recommendationFor(score: number) {
  if (score >= 85)
    return "用户场景明确，技术路径成熟。建议优先完成最小验证闭环。";
  if (score >= 70) return "方向有潜力，但需要更多真实用户反馈来确认优先级。";
  if (score > 0) return "暂时不建议投入开发，先补充目标用户和使用场景。";

  return "运行 AI 分析后，这里会给出可行性判断与下一步建议。";
}

export function ProjectDrawer({
  project,
  onClose,
  onMove,
  onAnalyze,
  aiLoading,
  onComment,
  onGenerate,
  onGraduate,
  currentUserInitials,
  currentUserName,
  currentUserID,
  currentUserRole,
  onRefresh,
  canEdit,
  canDelete,
  onDelete,
  users,
  onUpdate,
}: {
  project: Project;
  onClose: () => void;
  onMove: (id: string, status: ProjectStatus) => void;
  onAnalyze: (project: Project) => void;
  aiLoading: boolean;
  onComment: (id: string, body: string, replyTo?: string) => Promise<void>;
  onGenerate: (project: Project) => Promise<void>;
  onGraduate: (project: Project) => Promise<void>;
  currentUserInitials: string;
  currentUserName: string;
  currentUserID: string;
  currentUserRole: User["role"];
  onRefresh: () => Promise<unknown>;
  canEdit: boolean;
  canDelete: boolean;
  onDelete: (project: Project) => void;
  users: User[];
  onUpdate: (project: Project, input: ProjectUpdate) => Promise<void>;
}) {
  const [tab, setTab] = React.useState<DrawerTab>("overview");
  const tabRefs = React.useRef<(HTMLButtonElement | null)[]>([]);
  const [comment, setComment] = React.useState("");
  const [replyTo, setReplyTo] = React.useState("");
  const [sending, setSending] = React.useState(false);
  const [commentBusy, setCommentBusy] = React.useState("");
  const [editingComment, setEditingComment] = React.useState("");
  const [editBody, setEditBody] = React.useState("");
  const [historyComment, setHistoryComment] = React.useState("");
  const [confirmComment, setConfirmComment] = React.useState("");
  const [confirmGraduate, setConfirmGraduate] = React.useState(false);
  const [graduateBusy, setGraduateBusy] = React.useState(false);
  const [designIndex, setDesignIndex] = React.useState(0);
  const [docBusy, setDocBusy] = React.useState(false);
  const aiComment = [...project.comments].reverse().find((item) => item.isAI);
  const isDesign = project.phase === "design";
  const designVersions = project.designVersions ?? [];
  const designVersion =
    designVersions.length > 0
      ? designVersions[Math.min(designIndex, designVersions.length - 1)]
      : undefined;
  const visibleTabs = DRAWER_TABS.filter(
    (item) => item.id !== "settings" || canEdit,
  );

  React.useEffect(() => {
    if (tab === "settings" && !canEdit) setTab("overview");
  }, [canEdit, tab]);
  const submitComment = async () => {
    if (!comment.trim() || sending) return;
    setSending(true);
    const body = comment;

    setComment("");
    setReplyTo("");
    try {
      await onComment(project.id, body, replyTo || undefined);
    } finally {
      setSending(false);
    }
  };

  const saveEditedComment = async (commentID: string) => {
    if (!editBody.trim()) return;
    setCommentBusy(commentID);
    try {
      await api.updateComment(project.id, commentID, editBody.trim());
      setEditingComment("");
      await onRefresh();
    } finally {
      setCommentBusy("");
    }
  };

  const removeComment = async (commentID: string) => {
    setCommentBusy(commentID);
    try {
      await api.deleteComment(project.id, commentID);
      setConfirmComment("");
      await onRefresh();
    } finally {
      setCommentBusy("");
    }
  };

  const generate = async () => {
    setDocBusy(true);
    try {
      await onGenerate(project);
    } finally {
      setDocBusy(false);
    }
  };

  const graduate = async () => {
    setGraduateBusy(true);
    try {
      await onGraduate(project);
      setConfirmGraduate(false);
    } finally {
      setGraduateBusy(false);
    }
  };

  const onTabKeyDown = (event: React.KeyboardEvent, index: number) => {
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    event.preventDefault();
    const next =
      (index + (event.key === "ArrowRight" ? 1 : visibleTabs.length - 1)) %
      visibleTabs.length;

    setTab(visibleTabs[next].id);
    tabRefs.current[next]?.focus();
  };

  return (
    <Modal className="drawer" onClose={onClose}>
      <header className="drawer-head">
        <div className="drawer-title">
          <span className="project-id">{projectCode(project.id)}</span>
          <h2>{project.title}</h2>
        </div>
        <div className="drawer-head-actions">
          <button
            className="btn btn-ghost btn-sm"
            type="button"
            onClick={() => {
              window.location.href = `/project?id=${encodeURIComponent(project.id)}`;
            }}
          >
            <Icon name="external" size={15} />
            项目页面
          </button>
          {canDelete ? (
            <button
              aria-label="删除项目"
              className="btn btn-ghost btn-sm danger-action"
              type="button"
              onClick={() => onDelete(project)}
            >
              <Icon name="trash" size={15} />
              删除
            </button>
          ) : null}
          <button
            aria-label="关闭详情"
            className="icon-btn"
            type="button"
            onClick={onClose}
          >
            <Icon name="close" />
          </button>
        </div>
      </header>

      <div aria-label="项目详情" className="drawer-tabs" role="tablist">
        {visibleTabs.map((item, index) => (
          <button
            key={item.id}
            ref={(node) => {
              tabRefs.current[index] = node;
            }}
            aria-controls={`drawer-panel-${item.id}`}
            aria-selected={tab === item.id}
            className={tab === item.id ? "tab active" : "tab"}
            id={`drawer-tab-${item.id}`}
            role="tab"
            tabIndex={tab === item.id ? 0 : -1}
            type="button"
            onClick={() => setTab(item.id)}
            onKeyDown={(event) => onTabKeyDown(event, index)}
          >
            <Icon name={item.icon} size={15} />
            {item.label}
            {item.id === "discussion" ? <b>{project.comments.length}</b> : null}
          </button>
        ))}
      </div>

      <div className="drawer-body">
        {tab === "overview" ? (
          <div
            aria-labelledby="drawer-tab-overview"
            className="drawer-panel"
            id="drawer-panel-overview"
            role="tabpanel"
          >
            <div className="drawer-summary">
              <MarkdownView content={project.description} />
            </div>

            <dl className="meta-grid">
              <div>
                <dt>负责人</dt>
                <dd>
                  <Avatar
                    initials={project.ownerInitials}
                    name={project.owner}
                    size="sm"
                  />
                  {project.owner}
                </dd>
              </div>
              <div>
                <dt>当前阶段</dt>
                <dd>
                  <select
                    aria-label="更改项目阶段"
                    disabled={!canEdit}
                    value={project.status}
                    onChange={(event) =>
                      onMove(project.id, event.target.value as ProjectStatus)
                    }
                  >
                    {STATUS_ORDER.map((status) => (
                      <option key={status} value={status}>
                        {STATUS_META[status].label}
                      </option>
                    ))}
                  </select>
                </dd>
              </div>
              <div>
                <dt>项目阶段</dt>
                <dd>
                  <span className={`phase-badge phase-${project.phase}`}>
                    {PHASE_META[project.phase].label}
                  </span>
                  {isDesign && canDelete ? (
                    <button
                      className="btn btn-outline btn-sm"
                      disabled={graduateBusy}
                      type="button"
                      onClick={() => setConfirmGraduate(true)}
                    >
                      <Icon name="check" size={14} />
                      转入正式开发
                    </button>
                  ) : null}
                </dd>
              </div>
              <div>
                <dt>AI 评分</dt>
                <dd>
                  <Score value={project.aiScore} />
                </dd>
              </div>
              <div>
                <dt>最近更新</dt>
                <dd>{project.updatedAt}</dd>
              </div>
            </dl>

            <div className="drawer-block">
              <span className="field-label">成员</span>
              <div className="member-chips">
                {project.members.map((member) => (
                  <span key={member} className="member-chip">
                    <Avatar
                      initials={member.slice(0, 1)}
                      name={member}
                      size="sm"
                    />
                    {member}
                  </span>
                ))}
              </div>
            </div>

            <div className="drawer-block">
              <span className="field-label">标签</span>
              <div className="tag-row">
                {project.tags.map((tag) => (
                  <span key={tag} className="tag">
                    #{tag}
                  </span>
                ))}
              </div>
            </div>

            <section className="ai-card">
              <div className="ai-card-head">
                <div>
                  <span className="section-kicker">
                    <Icon name="spark" size={14} />
                    智能分析
                  </span>
                  <h3>可行性评估</h3>
                </div>
                <button
                  className="btn btn-outline btn-sm"
                  disabled={!canEdit || aiLoading}
                  type="button"
                  onClick={() => onAnalyze(project)}
                >
                  <Icon name="spark" size={14} />
                  {aiLoading
                    ? "分析中…"
                    : project.aiScore
                      ? "重新分析"
                      : "开始分析"}
                </button>
              </div>
              <div className="ai-score">
                <strong>
                  {project.aiScore || "--"}
                  <small>/100</small>
                </strong>
                <div>
                  <Meter
                    label="AI 可行性评分"
                    tone={
                      project.aiScore >= 85
                        ? "good"
                        : project.aiScore >= 70
                          ? "warning"
                          : "serious"
                    }
                    value={project.aiScore}
                  />
                  <span className="ai-label">{project.aiLabel}</span>
                </div>
              </div>
              <div className="ai-recommendation">
                {aiComment ? (
                  <MarkdownView content={aiComment.body} />
                ) : (
                  <p>{recommendationFor(project.aiScore)}</p>
                )}
              </div>
              {aiComment ? (
                <small className="ai-time">
                  AI 分析于 {aiComment.createdAt}
                </small>
              ) : null}
            </section>
          </div>
        ) : null}

        {tab === "discussion" ? (
          <div
            aria-labelledby="drawer-tab-discussion"
            className="drawer-panel"
            id="drawer-panel-discussion"
            role="tabpanel"
          >
            <ul className="comments">
              {project.comments.map((item) => {
                const ownComment =
                  !item.isAI &&
                  (item.authorId
                    ? item.authorId === currentUserID
                    : item.author === currentUserName);
                const canModify =
                  !item.deletedAt &&
                  (currentUserRole === "admin" || ownComment);

                return (
                  <li
                    key={item.id}
                    className={`${item.isAI ? "comment comment-ai" : "comment"} ${item.deletedAt ? "comment-deleted" : ""}`}
                  >
                    <Avatar initials={item.initials} name={item.author} />
                    <div className="comment-body">
                      <div className="comment-head">
                        <strong>{item.author}</strong>
                        {item.isAI ? (
                          <span className="ai-badge">
                            <Icon name="spark" size={11} />
                            AI 助手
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
                        <small>{item.createdAt}</small>
                        <button
                          className="link-button"
                          type="button"
                          onClick={() => setHistoryComment(item.id)}
                        >
                          历史
                        </button>
                        {canModify ? (
                          <button
                            className="link-button"
                            type="button"
                            onClick={() => {
                              setEditingComment(item.id);
                              setEditBody(item.body);
                            }}
                          >
                            修改
                          </button>
                        ) : null}
                        {canModify ? (
                          <button
                            className="link-button danger-action"
                            type="button"
                            onClick={() => setConfirmComment(item.id)}
                          >
                            删除
                          </button>
                        ) : null}
                        {!item.deletedAt ? (
                          <button
                            className="link-button"
                            type="button"
                            onClick={() => setReplyTo(item.author)}
                          >
                            回复
                          </button>
                        ) : null}
                      </div>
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
                            rows={4}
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
                                !editBody.trim() || commentBusy === item.id
                              }
                              type="button"
                              onClick={() => void saveEditedComment(item.id)}
                            >
                              保存修改
                            </button>
                          </div>
                        </div>
                      ) : (
                        <MarkdownView content={item.body} />
                      )}
                      {confirmComment === item.id ? (
                        <div className="comment-delete-confirm" role="alert">
                          <span>删除后仅管理员可见，历史记录会保留。</span>
                          <button
                            className="btn btn-ghost btn-sm"
                            type="button"
                            onClick={() => setConfirmComment("")}
                          >
                            取消
                          </button>
                          <button
                            className="btn btn-danger btn-sm"
                            disabled={commentBusy === item.id}
                            type="button"
                            onClick={() => void removeComment(item.id)}
                          >
                            确认删除
                          </button>
                        </div>
                      ) : null}
                    </div>
                  </li>
                );
              })}
              {project.comments.length === 0 ? (
                <li className="comments-empty">
                  还没有讨论，成为第一个发言的人。
                </li>
              ) : null}
            </ul>

            <form
              className="comment-form"
              onSubmit={(event) => {
                event.preventDefault();
                void submitComment();
              }}
            >
              <Avatar
                initials={currentUserInitials}
                name={currentUserName}
                size="md"
              />
              <div className="comment-input">
                {replyTo ? (
                  <span className="reply-chip">
                    回复 {replyTo}
                    <button
                      aria-label="取消回复"
                      type="button"
                      onClick={() => setReplyTo("")}
                    >
                      <Icon name="close" size={12} />
                    </button>
                  </span>
                ) : null}
                <MarkdownComposer
                  label="发表评论"
                  placeholder={
                    replyTo
                      ? `回复 ${replyTo}，支持 Markdown…`
                      : "写下你的想法，支持 Markdown；使用 @AI 请求回复…"
                  }
                  rows={4}
                  value={comment}
                  onChange={setComment}
                  onKeyDown={(event) => {
                    if (event.key === "Enter" && !event.shiftKey) {
                      event.preventDefault();
                      void submitComment();
                    }
                  }}
                />
                <button
                  aria-label="发送评论"
                  className="btn btn-primary btn-sm"
                  disabled={!comment.trim() || sending}
                  type="submit"
                >
                  <Icon name="send" size={14} />
                  {sending ? "发送中…" : "发送"}
                </button>
              </div>
            </form>
          </div>
        ) : null}

        {tab === "docs" ? (
          <div
            aria-labelledby="drawer-tab-docs"
            className="drawer-panel repository-drawer-panel"
            id="drawer-panel-docs"
            role="tabpanel"
          >
            <div className="doc-head">
              <div>
                <span className="section-kicker">
                  <Icon name="code" size={14} />
                  {isDesign ? "设计阶段" : "项目仓库"}
                </span>
                <h3>
                  {isDesign
                    ? "设计文档与需求评审"
                    : "工程文档、README 与项目文件"}
                </h3>
                <p>
                  {isDesign
                    ? "设计文档记录可行性分析与功能增删改需求；团队讨论后由 AI 自动更新，定稿后转入正式开发。"
                    : "可直接编辑，或在讨论中通过 @AI 让 Agent 修改。"}
                </p>
              </div>
              <button
                className="btn btn-outline btn-sm"
                disabled={!canEdit || docBusy}
                type="button"
                onClick={() => void generate()}
              >
                <Icon name="spark" size={14} />
                {docBusy
                  ? "处理中…"
                  : isDesign
                    ? "AI 更新设计文档"
                    : "生成工程文档"}
              </button>
            </div>
            {isDesign ? (
              <div className="design-doc-panel">
                {designVersion ? (
                  <>
                    <div className="panel-tools">
                      {designVersions.length > 1 ? (
                        <select
                          aria-label="选择设计文档版本"
                          value={Math.min(
                            designIndex,
                            designVersions.length - 1,
                          )}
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
                      <small>
                        {designVersion.label} · {designVersion.author} ·{" "}
                        {designVersion.changeSummary}
                      </small>
                    </div>
                    <MarkdownView content={designVersion.content} />
                  </>
                ) : (
                  <p className="chart-empty">
                    还没有设计文档。先发起讨论（可 @AI 询问），再点击右上角「AI
                    更新设计文档」生成首版。
                  </p>
                )}
              </div>
            ) : null}
            <RepositoryBrowser canEdit={canEdit} project={project} />
          </div>
        ) : null}

        {tab === "settings" && canEdit ? (
          <div
            aria-labelledby="drawer-tab-settings"
            className="drawer-panel"
            id="drawer-panel-settings"
            role="tabpanel"
          >
            <div className="project-settings-intro">
              <span className="section-kicker">
                <Icon name="settings" size={14} />
                项目设置
              </span>
              <h3>资料与协作成员</h3>
              <p>
                保存后立即同步到看板。修改资料不会自动触发 AI
                分析，可在概览中按需重新分析。
              </p>
            </div>
            <ProjectEditForm
              key={project.id}
              project={project}
              users={users}
              onCancel={() => setTab("overview")}
              onSave={async (input) => {
                await onUpdate(project, input);
                setTab("overview");
              }}
            />
          </div>
        ) : null}
      </div>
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
              确认后设计文档锁定，最新设计版本会迁移为首个正式项目文档；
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
            </dl>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                disabled={graduateBusy}
                type="button"
                onClick={() => setConfirmGraduate(false)}
              >
                取消
              </button>
              <button
                className="btn btn-primary"
                disabled={graduateBusy}
                type="button"
                onClick={() => void graduate()}
              >
                <Icon name="check" size={15} />
                {graduateBusy ? "正在转入…" : "确认转入正式开发"}
              </button>
            </div>
          </div>
        </Modal>
      ) : null}
      {historyComment ? (
        <CommentHistoryModal
          commentId={historyComment}
          projectId={project.id}
          onClose={() => setHistoryComment("")}
        />
      ) : null}
    </Modal>
  );
}

export function ChangePasswordModal({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (currentPassword: string, newPassword: string) => Promise<void>;
}) {
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState("");
  const currentRef = React.useRef<HTMLInputElement>(null);

  React.useEffect(() => currentRef.current?.focus(), []);

  return (
    <Modal className="modal" onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={async (event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const currentPassword = String(form.get("currentPassword") ?? "");
          const newPassword = String(form.get("newPassword") ?? "");
          const confirmation = String(form.get("confirmation") ?? "");

          if (newPassword !== confirmation) {
            setError("两次输入的新密码不一致");

            return;
          }
          setBusy(true);
          setError("");
          try {
            await onSubmit(currentPassword, newPassword);
          } catch (submitError) {
            setError(
              submitError instanceof Error
                ? submitError.message
                : "密码修改失败",
            );
            setBusy(false);
          }
        }}
      >
        <div className="modal-head">
          <div>
            <span className="section-kicker">
              <Icon name="shield" size={14} />
              账号安全
            </span>
            <h2>修改登录密码</h2>
            <p>成功后当前会话会继续有效，其他会话需要重新登录。</p>
          </div>
          <button
            aria-label="关闭"
            className="icon-btn"
            type="button"
            onClick={onClose}
          >
            <Icon name="close" />
          </button>
        </div>
        <label className="field">
          <span>当前密码</span>
          <input
            ref={currentRef}
            required
            autoComplete="current-password"
            name="currentPassword"
            type="password"
          />
        </label>
        <label className="field">
          <span>新密码</span>
          <input
            required
            autoComplete="new-password"
            minLength={8}
            name="newPassword"
            type="password"
          />
          <small>8–72 字节，建议使用密码管理器生成随机密码。</small>
        </label>
        <label className="field">
          <span>确认新密码</span>
          <input
            required
            autoComplete="new-password"
            minLength={8}
            name="confirmation"
            type="password"
          />
        </label>
        {error ? (
          <p className="field-error" role="alert">
            <Icon name="alert" size={14} />
            {error}
          </p>
        ) : null}
        <div className="modal-actions">
          <button className="btn btn-ghost" type="button" onClick={onClose}>
            取消
          </button>
          <button className="btn btn-primary" disabled={busy} type="submit">
            <Icon name="key" size={15} />
            {busy ? "正在修改…" : "确认修改"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function ConfirmProjectDelete({
  project,
  busy,
  onConfirm,
  onCancel,
}: {
  project: Project;
  busy: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const cancelRef = React.useRef<HTMLButtonElement>(null);

  React.useEffect(() => cancelRef.current?.focus(), []);

  return (
    <Modal className="modal confirm-modal" onClose={onCancel}>
      <div className="confirm-content">
        <span className="confirm-icon">
          <Icon name="trash" size={22} />
        </span>
        <div>
          <span className="section-kicker">危险操作</span>
          <h2>删除「{project.title}」？</h2>
        </div>
        <p>
          此操作无法撤销。项目讨论、文档版本、成员关系和 AI 任务记录将一并删除。
        </p>
        <dl className="confirm-stats">
          <div>
            <dt>讨论</dt>
            <dd>{project.comments.length} 条</dd>
          </div>
          <div>
            <dt>文档版本</dt>
            <dd>{project.documentVersions.length} 个</dd>
          </div>
          <div>
            <dt>项目成员</dt>
            <dd>{project.members.length} 人</dd>
          </div>
        </dl>
        <div className="modal-actions">
          <button
            ref={cancelRef}
            className="btn btn-ghost"
            disabled={busy}
            type="button"
            onClick={onCancel}
          >
            取消
          </button>
          <button
            className="btn btn-danger"
            disabled={busy}
            type="button"
            onClick={onConfirm}
          >
            <Icon name="trash" size={15} />
            {busy ? "正在删除…" : "确认删除项目"}
          </button>
        </div>
      </div>
    </Modal>
  );
}

export function CreateModal({
  onClose,
  onSubmit,
  users,
}: {
  onClose: () => void;
  onSubmit: (event: React.FormEvent<HTMLFormElement>) => Promise<boolean>;
  users: User[];
}) {
  const [submitting, setSubmitting] = React.useState(false);
  const [description, setDescription] = React.useState("");
  const titleRef = React.useRef<HTMLInputElement>(null);

  // 弹窗打开后把焦点放到第一个输入框（不用 autoFocus，避免页面加载时抢焦点）。
  React.useEffect(() => {
    titleRef.current?.focus();
  }, []);

  return (
    <Modal className="modal" onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={async (event) => {
          event.preventDefault();
          setSubmitting(true);
          const created = await onSubmit(event);

          if (!created) setSubmitting(false);
        }}
      >
        <div className="modal-head">
          <div>
            <span className="section-kicker">
              <Icon name="spark" size={14} />
              项目中心
            </span>
            <h2>创建一个新想法</h2>
            <p>先记录下来，AI 会帮助你判断下一步。</p>
          </div>
          <button
            aria-label="关闭"
            className="icon-btn"
            type="button"
            onClick={onClose}
          >
            <Icon name="close" />
          </button>
        </div>
        <label className="field">
          <span>想法名称</span>
          <input
            ref={titleRef}
            required
            name="title"
            placeholder="例如：校园二手交易智能助手"
          />
        </label>
        <label className="field">
          <span>一句话描述</span>
          <textarea
            required
            name="summary"
            placeholder="你想解决什么问题？"
            rows={3}
          />
        </label>
        <div className="field">
          <span>详细描述（可选）</span>
          <MarkdownComposer
            label="详细描述"
            name="description"
            placeholder="使用 Markdown 补充目标用户、核心流程、技术设想或限制…"
            rows={6}
            value={description}
            onChange={setDescription}
          />
          <small>内容越完整，AI 分析越有依据；留空时使用一句话描述。</small>
        </div>
        <label className="field">
          <span>标签（可选）</span>
          <input name="tags" placeholder="用逗号分隔，例如：AI, 后端" />
          <small>不预设标签；可在看板中按已填写的标签筛选。</small>
        </label>
        {users.length > 1 ? (
          <details className="create-members">
            <summary>添加项目成员（可选）</summary>
            <div className="member-picker-grid">
              {users
                .filter((user) => user.active)
                .map((user) => (
                  <label key={user.id} className="member-option">
                    <input name="members" type="checkbox" value={user.name} />
                    <Avatar
                      initials={user.initials}
                      name={user.name}
                      size="sm"
                    />
                    <span>
                      <strong>{user.name}</strong>
                      <small>{user.email}</small>
                    </span>
                  </label>
                ))}
            </div>
          </details>
        ) : null}
        <div className="modal-actions">
          <button className="btn btn-ghost" type="button" onClick={onClose}>
            取消
          </button>
          <button
            className="btn btn-primary"
            disabled={submitting}
            type="submit"
          >
            <Icon name="plus" size={16} />
            {submitting ? "创建中…" : "创建想法"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
