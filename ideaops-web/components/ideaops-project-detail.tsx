"use client";

import type { Project, ProjectStatus } from "./ideaops-types";

import * as React from "react";

import { Meter } from "./ideaops-charts";
import { STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { Avatar, Icon, Score } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

import { projectCode } from "@/lib/format";
import { diffLines } from "@/lib/diff";

type DrawerTab = "overview" | "discussion" | "docs";
const DRAWER_TABS: {
  id: DrawerTab;
  label: string;
  icon: "info" | "message" | "file";
}[] = [
  { id: "overview", label: "概览", icon: "info" },
  { id: "discussion", label: "讨论", icon: "message" },
  { id: "docs", label: "文档", icon: "file" },
];

/**
 * 原生 <dialog>：showModal() 提供焦点锁定、Esc 关闭和背景 inert，
 * 关闭后焦点由浏览器归还给触发元素。
 */
function Modal({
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
  const aiComment = [...project.comments].reverse().find((item) => item.isAI);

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
      (index + (event.key === "ArrowRight" ? 1 : DRAWER_TABS.length - 1)) %
      DRAWER_TABS.length;

    setTab(DRAWER_TABS[next].id);
    tabRefs.current[next]?.focus();
  };

  return (
    <Modal className="drawer" onClose={onClose}>
      <header className="drawer-head">
        <div className="drawer-title">
          <span className="project-id">{projectCode(project.id)}</span>
          <h2>{project.title}</h2>
        </div>
        <button
          aria-label="关闭详情"
          className="icon-btn"
          type="button"
          onClick={onClose}
        >
          <Icon name="close" />
        </button>
      </header>

      <div aria-label="项目详情" className="drawer-tabs" role="tablist">
        {DRAWER_TABS.map((item, index) => (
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
              <p className="ai-recommendation">
                {aiComment
                  ? aiComment.body
                  : recommendationFor(project.aiScore)}
              </p>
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
                    <p>{item.body}</p>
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
                <textarea
                  aria-label="发表评论"
                  placeholder={
                    replyTo
                      ? `回复 ${replyTo}…`
                      : "写下你的想法，使用 @ 提及成员…"
                  }
                  rows={2}
                  value={comment}
                  onChange={(event) => setComment(event.target.value)}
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
                <textarea
                  aria-label="Markdown 文档编辑器"
                  rows={14}
                  value={draftDoc}
                  onChange={(event) => setDraftDoc(event.target.value)}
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
                  <pre className="diff-view">
                    {activeDiff.length === 0 ? (
                      <span className="diff-same">
                        该版本是首个版本，暂无对比基线。
                      </span>
                    ) : (
                      activeDiff.map((line, index) => (
                        <span
                          key={`${line.type}-${index}`}
                          className={`diff-${line.type}`}
                        >
                          {line.type === "added"
                            ? "+ "
                            : line.type === "removed"
                              ? "- "
                              : "  "}
                          {line.text || " "}
                          {"\n"}
                        </span>
                      ))
                    )}
                  </pre>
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
      </div>
    </Modal>
  );
}

export function CreateModal({
  onClose,
  onSubmit,
}: {
  onClose: () => void;
  onSubmit: (event: React.FormEvent<HTMLFormElement>) => Promise<boolean>;
}) {
  const [submitting, setSubmitting] = React.useState(false);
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
        <label className="field">
          <span>标签</span>
          <input
            defaultValue="AI, 待验证"
            name="tags"
            placeholder="用逗号分隔，例如：AI, 后端"
          />
          <small>标签可以在看板中筛选。</small>
        </label>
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
