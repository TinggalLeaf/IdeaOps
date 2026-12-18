"use client";

import type { Project, ProjectStatus, User } from "./ideaops-types";

import * as React from "react";

import { Meter } from "./ideaops-charts";
import { STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { Avatar, Icon, Score } from "./ideaops-ui";
import { MarkdownComposer } from "./markdown-composer";
import { MarkdownView } from "./markdown-view";

import { projectCode } from "@/lib/format";
import { diffLines } from "@/lib/diff";

type DrawerTab = "overview" | "discussion" | "docs" | "settings";
const DRAWER_TABS: {
  id: DrawerTab;
  label: string;
  icon: "info" | "message" | "file" | "settings";
}[] = [
  { id: "overview", label: "概览", icon: "info" },
  { id: "discussion", label: "讨论", icon: "message" },
  { id: "docs", label: "文档", icon: "file" },
  { id: "settings", label: "项目设置", icon: "settings" },
];

type ProjectUpdate = Pick<
  Project,
  "title" | "summary" | "description" | "tags" | "members"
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
          await onSave({
            title: String(form.get("title") ?? "").trim(),
            summary: String(form.get("summary") ?? "").trim(),
            description: String(form.get("description") ?? "").trim(),
            tags: String(form.get("tags") ?? "")
              .split(",")
              .map((tag) => tag.trim())
              .filter(Boolean),
            members: form.getAll("members").map(String),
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
  onSaveDocument,
  onUpload,
  currentUserInitials,
  currentUserName,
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
  onSaveDocument: (project: Project, content: string) => Promise<void>;
  onUpload: (file: File) => Promise<string>;
  currentUserInitials: string;
  currentUserName: string;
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
  const [docTab, setDocTab] = React.useState<"latest" | "diff">("latest");
  const [editingDoc, setEditingDoc] = React.useState(false);
  const [versionIndex, setVersionIndex] = React.useState(0);
  const [docBusy, setDocBusy] = React.useState(false);
  const [uploading, setUploading] = React.useState(false);
  const [uploadError, setUploadError] = React.useState("");
  const [draftDoc, setDraftDoc] = React.useState(
    project.documentVersions[0]?.content ?? "",
  );
  const fileInput = React.useRef<HTMLInputElement>(null);

  const latest = project.documentVersions[0];
  const activeVersion = project.documentVersions[versionIndex] ?? latest;
  const previousVersion = project.documentVersions[versionIndex + 1];
  const activeDiff = activeVersion
    ? diffLines(previousVersion?.content ?? "", activeVersion.content)
    : [];
  const diffAdditions = activeDiff.filter(
    (line) => line.type === "added",
  ).length;
  const diffDeletions = activeDiff.filter(
    (line) => line.type === "removed",
  ).length;
  const hasDiffChanges = diffAdditions > 0 || diffDeletions > 0;
  const aiComment = [...project.comments].reverse().find((item) => item.isAI);
  const visibleTabs = DRAWER_TABS.filter(
    (item) => item.id !== "settings" || canEdit,
  );

  React.useEffect(() => {
    if (tab === "settings" && !canEdit) setTab("overview");
  }, [canEdit, tab]);
  React.useEffect(() => setDraftDoc(latest?.content ?? ""), [latest?.content]);
  React.useEffect(
    () => setVersionIndex(0),
    [project.id, project.documentVersions.length],
  );

  const readImage = async (file: File) => {
    if (!file.type.startsWith("image/")) {
      setUploadError("请选择图片文件");

      return;
    }
    setUploading(true);
    setUploadError("");
    try {
      const url = await onUpload(file);

      setDraftDoc((current) => `${current}\n\n![${file.name}](${url})`);
    } catch (error) {
      setUploadError(error instanceof Error ? error.message : "图片上传失败");
    } finally {
      setUploading(false);
    }
  };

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

  const generate = async () => {
    setDocBusy(true);
    try {
      await onGenerate(project);
    } finally {
      setDocBusy(false);
    }
  };

  const saveDoc = async () => {
    setDocBusy(true);
    try {
      await onSaveDocument(project, draftDoc);
      setEditingDoc(false);
    } finally {
      setDocBusy(false);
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
            {item.id === "docs" ? (
              <b>{project.documentVersions.length}</b>
            ) : null}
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
            <p className="drawer-summary">{project.description}</p>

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
              {project.comments.map((item) => (
                <li
                  key={item.id}
                  className={item.isAI ? "comment comment-ai" : "comment"}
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
                      <small>{item.createdAt}</small>
                      <button
                        className="link-button"
                        type="button"
                        onClick={() => setReplyTo(item.author)}
                      >
                        回复
                      </button>
                    </div>
                    <MarkdownView content={item.body} />
                  </div>
                </li>
              ))}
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
            className="drawer-panel"
            id="drawer-panel-docs"
            role="tabpanel"
          >
            <div className="doc-head">
              <div>
                <span className="section-kicker">
                  <Icon name="file" size={14} />
                  项目文档
                </span>
                <h3>
                  {latest
                    ? `${latest.label} · ${latest.changeSummary}`
                    : "还没有文档"}
                </h3>
              </div>
              <div className="doc-actions">
                {latest && canEdit ? (
                  <button
                    className="btn btn-ghost btn-sm"
                    type="button"
                    onClick={() => {
                      setEditingDoc((current) => !current);
                      setDraftDoc(latest.content);
                    }}
                  >
                    <Icon name="edit" size={14} />
                    {editingDoc ? "取消编辑" : "编辑文档"}
                  </button>
                ) : null}
                <button
                  className="btn btn-outline btn-sm"
                  disabled={!canEdit || docBusy}
                  type="button"
                  onClick={() => void generate()}
                >
                  <Icon name="spark" size={14} />
                  {docBusy ? "处理中…" : "生成文档"}
                </button>
              </div>
            </div>

            {latest && editingDoc ? (
              <div className="markdown-editor">
                <MarkdownComposer
                  label="Markdown 文档编辑器"
                  placeholder="使用 Markdown 编写工程文档…"
                  rows={16}
                  value={draftDoc}
                  onChange={setDraftDoc}
                />
                <input
                  ref={fileInput}
                  hidden
                  accept="image/*"
                  type="file"
                  onChange={(event) => {
                    const file = event.target.files?.[0];

                    if (file) void readImage(file);
                  }}
                />
                <button
                  className="upload-dropzone"
                  type="button"
                  onClick={() => fileInput.current?.click()}
                  onDragOver={(event) => event.preventDefault()}
                  onDrop={(event) => {
                    event.preventDefault();
                    const file = event.dataTransfer.files[0];

                    if (file) void readImage(file);
                  }}
                >
                  <Icon name="image" size={16} />
                  {uploading
                    ? "正在上传图片…"
                    : "拖入图片或点击上传，自动插入 Markdown 引用"}
                </button>
                {uploadError ? (
                  <p className="field-error">{uploadError}</p>
                ) : null}
                <div className="editor-actions">
                  <button
                    className="btn btn-primary"
                    disabled={docBusy || !draftDoc.trim()}
                    type="button"
                    onClick={() => void saveDoc()}
                  >
                    <Icon name="check" size={15} />
                    保存新版本
                  </button>
                </div>
              </div>
            ) : latest ? (
              <>
                <div className="doc-tabs">
                  <div
                    aria-label="文档视图"
                    className="chip-group"
                    role="group"
                  >
                    <button
                      aria-pressed={docTab === "latest"}
                      className={docTab === "latest" ? "chip active" : "chip"}
                      type="button"
                      onClick={() => setDocTab("latest")}
                    >
                      文档内容
                    </button>
                    <button
                      aria-pressed={docTab === "diff"}
                      className={docTab === "diff" ? "chip active" : "chip"}
                      type="button"
                      onClick={() => setDocTab("diff")}
                    >
                      版本 Diff
                    </button>
                  </div>
                  <select
                    aria-label="查看历史版本"
                    value={versionIndex}
                    onChange={(event) =>
                      setVersionIndex(Number(event.target.value))
                    }
                  >
                    {project.documentVersions.map((version, index) => (
                      <option key={version.id} value={index}>
                        {version.label} · {version.createdAt}
                      </option>
                    ))}
                  </select>
                  <span className="doc-version-count">
                    共 {project.documentVersions.length} 个版本
                  </span>
                </div>
                {docTab === "latest" && activeVersion ? (
                  <MarkdownView content={activeVersion.content} />
                ) : (
                  <div className="diff-card">
                    <div className="diff-summary">
                      <div>
                        <Icon name="history" size={15} />
                        <strong>
                          {previousVersion?.label ?? "空文档"} →{" "}
                          {activeVersion?.label}
                        </strong>
                        <span>
                          {previousVersion ? "逐行对比" : "首个版本全部新增"}
                        </span>
                      </div>
                      <div
                        aria-label={`${diffAdditions} 行新增，${diffDeletions} 行删除`}
                        className="diff-counts"
                      >
                        <span className="diff-add-count">+{diffAdditions}</span>
                        <span className="diff-delete-count">
                          −{diffDeletions}
                        </span>
                      </div>
                    </div>
                    {hasDiffChanges ? (
                      <div
                        aria-label="文档逐行变更对比"
                        className="diff-view"
                        role="table"
                      >
                        {activeDiff.map((line, index) => (
                          <div
                            key={`${line.type}-${line.oldLine ?? "new"}-${line.newLine ?? "old"}-${index}`}
                            className={`diff-line diff-${line.type}`}
                            role="row"
                          >
                            <span className="diff-line-number" role="cell">
                              {line.oldLine ?? ""}
                            </span>
                            <span className="diff-line-number" role="cell">
                              {line.newLine ?? ""}
                            </span>
                            <span className="diff-marker" role="cell">
                              {line.type === "added"
                                ? "+"
                                : line.type === "removed"
                                  ? "−"
                                  : ""}
                            </span>
                            <span className="diff-line-text" role="cell">
                              {line.text || " "}
                            </span>
                          </div>
                        ))}
                      </div>
                    ) : (
                      <div className="diff-empty">
                        <Icon name="checkCircle" size={17} />
                        两个版本没有文本差异
                      </div>
                    )}
                  </div>
                )}
              </>
            ) : (
              <div className="empty-doc">
                <span className="empty-icon">
                  <Icon name="file" size={22} />
                </span>
                <strong>还没有文档</strong>
                <span>AI 会根据项目讨论生成结构化文档。</span>
                <button
                  className="btn btn-outline btn-sm"
                  disabled={!canEdit || docBusy}
                  type="button"
                  onClick={() => void generate()}
                >
                  <Icon name="spark" size={14} />
                  立即生成
                </button>
              </div>
            )}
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
