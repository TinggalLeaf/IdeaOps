"use client";

import type { Project, ProjectStatus } from "./ideaops-types";

import * as React from "react";

import { STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { Avatar, Icon, PageHeader, Score, StageBadge, type IconName } from "./ideaops-ui";

import { projectCode } from "@/lib/format";

export const ALL_TAGS = "全部标签";

type BoardView = "kanban" | "rows" | "list" | "grid" | "table";

const BOARD_VIEWS: { id: BoardView; label: string; icon: IconName; hint: string }[] = [
  { id: "kanban", label: "看板", icon: "board", hint: "五列阶段流转，支持拖拽" },
  { id: "rows", label: "横排", icon: "columns", hint: "每个阶段独占一行，卡片横向浏览" },
  { id: "list", label: "竖排", icon: "layers", hint: "单列完整信息，适合连续阅读" },
  { id: "grid", label: "紧凑", icon: "grid", hint: "自适应卡片网格，提高项目密度" },
  { id: "table", label: "表格", icon: "table", hint: "工程字段对照，便于快速扫描" },
];

function ProjectCard({
  project,
  view,
  draggedId,
  aiLoading,
  canEdit,
  canDelete,
  onSelect,
  onAnalyze,
  onDelete,
  onMove,
  onDragStart,
  onDragEnd,
}: {
  project: Project;
  view: BoardView;
  draggedId: string | null;
  aiLoading: string | null;
  canEdit: boolean;
  canDelete: boolean;
  onSelect: (id: string) => void;
  onAnalyze: (project: Project) => void;
  onDelete: (project: Project) => void;
  onMove: (id: string, status: ProjectStatus) => void;
  onDragStart?: (event: React.DragEvent, project: Project) => void;
  onDragEnd?: () => void;
}) {
  const draggable = (view === "kanban" || view === "rows") && canEdit;
  return (
    <article
      className={`kcard kcard-${view} ${draggedId === project.id ? "dragging" : ""}`}
      draggable={draggable}
      onDragEnd={onDragEnd}
      onDragStart={(event) => onDragStart?.(event, project)}
    >
      <button className="kcard-main" type="button" onClick={() => onSelect(project.id)}>
        <div className="kcard-top">
          <span className="project-id">{projectCode(project.id)}</span>
          <span className="kcard-time">
            <Icon name="clock" size={12} />
            {project.updatedAt}
          </span>
        </div>
        <h3>{project.title}</h3>
        <p>{project.summary}</p>
        <div className="tag-row">
          {project.tags.map((tag) => (
            <span key={tag} className="tag">#{tag}</span>
          ))}
        </div>
        <div className="kcard-foot">
          <div className="member-stack">
            {project.members.slice(0, 3).map((member) => (
              <Avatar key={member} initials={member.slice(0, 1)} name={member} size="sm" />
            ))}
            {project.members.length > 3 ? (
              <span className="member-more">+{project.members.length - 3}</span>
            ) : null}
          </div>
          <Score value={project.aiScore} />
        </div>
      </button>
      {canDelete ? (
        <button
          aria-label={`删除项目「${project.title}」`}
          className="icon-btn danger-action kcard-delete"
          title="删除项目"
          type="button"
          onClick={() => onDelete(project)}
        >
          <Icon name="trash" size={14} />
        </button>
      ) : null}
      <div className="kcard-actions">
        <button
          className="btn btn-ghost btn-sm"
          disabled={!canEdit || aiLoading === project.id}
          type="button"
          onClick={() => onAnalyze(project)}
        >
          <Icon name="spark" size={14} />
          {aiLoading === project.id ? "分析中…" : "AI 分析"}
        </button>
        <select
          aria-label={`移动「${project.title}」`}
          disabled={!canEdit}
          value={project.status}
          onChange={(event) => onMove(project.id, event.target.value as ProjectStatus)}
        >
          {STATUS_ORDER.map((option) => (
            <option key={option} value={option}>{STATUS_META[option].label}</option>
          ))}
        </select>
      </div>
    </article>
  );
}

export function Board({
  projects,
  tags,
  tagFilter,
  setTagFilter,
  onCreate,
  onSelect,
  onMove,
  onAnalyze,
  onDelete,
  aiLoading,
  canEdit,
  canDelete,
  canCreate,
  isFiltered,
  onClearFilter,
}: {
  projects: Project[];
  tags: string[];
  tagFilter: string;
  setTagFilter: (value: string) => void;
  onCreate: () => void;
  onSelect: (id: string) => void;
  onMove: (id: string, status: ProjectStatus) => void;
  onAnalyze: (project: Project) => void;
  onDelete: (project: Project) => void;
  aiLoading: string | null;
  canEdit: (project: Project) => boolean;
  canDelete: (project: Project) => boolean;
  canCreate: boolean;
  isFiltered: boolean;
  onClearFilter: () => void;
}) {
  const [view, setView] = React.useState<BoardView>("kanban");
  const [draggedId, setDraggedId] = React.useState<string | null>(null);
  const [dragOver, setDragOver] = React.useState<ProjectStatus | null>(null);

  React.useEffect(() => {
    const saved = window.localStorage.getItem("ideaops-board-view") as BoardView | null;
    if (saved && BOARD_VIEWS.some((item) => item.id === saved)) setView(saved);
  }, []);

  const changeView = (next: BoardView) => {
    setView(next);
    window.localStorage.setItem("ideaops-board-view", next);
  };

  const drop = (event: React.DragEvent, status: ProjectStatus) => {
    event.preventDefault();
    const id = event.dataTransfer.getData("text/plain") || draggedId;
    const dragged = projects.find((project) => project.id === id);
    setDraggedId(null);
    setDragOver(null);
    if (dragged && dragged.status !== status && canEdit(dragged)) onMove(dragged.id, status);
  };

  const stageEvents = (status: ProjectStatus) => ({
    onDragLeave: (event: React.DragEvent) => {
      if (!event.currentTarget.contains(event.relatedTarget as Node)) {
        setDragOver((current) => (current === status ? null : current));
      }
    },
    onDragOver: (event: React.DragEvent) => {
      event.preventDefault();
      event.dataTransfer.dropEffect = "move";
      if (dragOver !== status) setDragOver(status);
    },
    onDrop: (event: React.DragEvent) => drop(event, status),
  });

  const card = (project: Project) => (
    <ProjectCard
      key={project.id}
      project={project}
      view={view}
      draggedId={draggedId}
      aiLoading={aiLoading}
      canEdit={canEdit(project)}
      canDelete={canDelete(project)}
      onSelect={onSelect}
      onAnalyze={onAnalyze}
      onDelete={onDelete}
      onMove={onMove}
      onDragEnd={() => {
        setDraggedId(null);
        setDragOver(null);
      }}
      onDragStart={(event, dragged) => {
        if (!canEdit(dragged)) {
          event.preventDefault();
          return;
        }
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", dragged.id);
        setDraggedId(dragged.id);
      }}
    />
  );

  const currentView = BOARD_VIEWS.find((item) => item.id === view)!;

  return (
    <div className="screen">
      <PageHeader
        actions={
          canCreate ? (
            <button className="btn btn-primary" type="button" onClick={onCreate}>
              <Icon name="plus" size={16} />
              新建想法
            </button>
          ) : undefined
        }
        description="从一个想法开始，持续沉淀讨论与决策。按项目密度和个人习惯切换工作视图。"
        eyebrow="项目中心"
        title="项目看板"
      />

      <div className="toolbar board-toolbar">
        <div aria-label="按标签筛选" className="chip-group" role="group">
          {tags.map((tag) => (
            <button
              key={tag}
              aria-pressed={tagFilter === tag}
              className={tagFilter === tag ? "chip active" : "chip"}
              type="button"
              onClick={() => setTagFilter(tag)}
            >
              {tag}
            </button>
          ))}
        </div>
        <span className="toolbar-count">
          <strong>{projects.length}</strong> 个项目
          {isFiltered ? (
            <button className="link-button" type="button" onClick={onClearFilter}>清除筛选</button>
          ) : null}
        </span>
      </div>

      <div className="board-viewbar">
        <div aria-label="看板布局" className="board-view-switch" role="group">
          {BOARD_VIEWS.map((item) => (
            <button
              key={item.id}
              aria-pressed={view === item.id}
              className={view === item.id ? "active" : ""}
              type="button"
              onClick={() => changeView(item.id)}
            >
              <Icon name={item.icon} size={14} />
              {item.label}
            </button>
          ))}
        </div>
        <span>{currentView.hint}</span>
      </div>

      {projects.length === 0 && !isFiltered ? (
        <div className="board-empty">
          <span className="empty-icon"><Icon name="board" size={24} /></span>
          <div>
            <strong>从第一个真实项目开始</strong>
            <p>工作区没有预置项目。记录一个问题、想法或正在推进的工作，再逐步沉淀讨论与文档。</p>
          </div>
          {canCreate ? (
            <button className="btn btn-primary" type="button" onClick={onCreate}>
              <Icon name="plus" size={16} />
              创建项目
            </button>
          ) : (
            <span className="status-pill">仅管理员可创建</span>
          )}
        </div>
      ) : null}

      {projects.length === 0 && isFiltered ? (
        <div className="board-view-empty">
          <Icon name="search" size={20} />
          当前筛选条件下没有项目
          <button className="link-button" type="button" onClick={onClearFilter}>清除筛选</button>
        </div>
      ) : null}

      {projects.length > 0 && view === "kanban" ? (
        <div className="kanban">
          {STATUS_ORDER.map((status) => {
            const meta = STATUS_META[status];
            const items = projects.filter((project) => project.status === status);
            return (
              <section
                key={status}
                aria-label={meta.label}
                className={`kanban-col stage-${status} ${dragOver === status ? "drag-over" : ""}`}
                {...stageEvents(status)}
              >
                <header className="kanban-head">
                  <span className="kanban-icon"><Icon name={meta.icon} size={15} /></span>
                  <strong>{meta.label}</strong>
                  <b>{items.length}</b>
                  {canCreate ? (
                    <button aria-label={`在${meta.label}中新建想法`} className="icon-btn" type="button" onClick={onCreate}>
                      <Icon name="plus" size={15} />
                    </button>
                  ) : null}
                </header>
                <div className="kanban-body">
                  {items.map(card)}
                  {items.length === 0 ? (
                    <div className="kanban-empty"><Icon name="plus" size={16} /><span>拖动项目到这里</span></div>
                  ) : null}
                </div>
              </section>
            );
          })}
        </div>
      ) : null}

      {projects.length > 0 && view === "rows" ? (
        <div className="board-stage-rows">
          {STATUS_ORDER.map((status) => {
            const meta = STATUS_META[status];
            const items = projects.filter((project) => project.status === status);
            return (
              <section
                key={status}
                aria-label={`${meta.label}横排`}
                className={`board-stage-row stage-${status} ${dragOver === status ? "drag-over" : ""}`}
                {...stageEvents(status)}
              >
                <header className="board-stage-row-head">
                  <span className="kanban-icon"><Icon name={meta.icon} size={15} /></span>
                  <strong>{meta.label}</strong>
                  <b>{items.length}</b>
                  <span>{meta.hint}</span>
                </header>
                <div className="board-row-scroll">
                  {items.map(card)}
                  {items.length === 0 ? (
                    <div className="kanban-empty"><Icon name="plus" size={16} /><span>拖动项目到这里</span></div>
                  ) : null}
                </div>
              </section>
            );
          })}
        </div>
      ) : null}

      {projects.length > 0 && view === "list" ? (
        <div className="board-list-view">
          {projects.map((project) => (
            <article className="board-list-item" key={project.id}>
              <button className="board-list-main" type="button" onClick={() => onSelect(project.id)}>
                <span className="project-id">{projectCode(project.id)}</span>
                <div>
                  <h3>{project.title}</h3>
                  <p>{project.summary}</p>
                  <div className="tag-row">
                    {project.tags.map((tag) => <span className="tag" key={tag}>#{tag}</span>)}
                  </div>
                </div>
              </button>
              <div className="board-list-meta">
                <StageBadge status={project.status} />
                <span><Icon name="users" size={13} />{project.teamName}</span>
                <span><Icon name="message" size={13} />{project.comments.length}</span>
                <Score value={project.aiScore} />
              </div>
              <div className="board-list-actions">
                <button
                  className="btn btn-ghost btn-sm"
                  disabled={!canEdit(project) || aiLoading === project.id}
                  type="button"
                  onClick={() => onAnalyze(project)}
                >
                  <Icon name="spark" size={14} />
                  {aiLoading === project.id ? "分析中…" : "AI 分析"}
                </button>
                <select
                  aria-label={`移动「${project.title}」`}
                  disabled={!canEdit(project)}
                  value={project.status}
                  onChange={(event) => onMove(project.id, event.target.value as ProjectStatus)}
                >
                  {STATUS_ORDER.map((option) => <option key={option} value={option}>{STATUS_META[option].label}</option>)}
                </select>
              </div>
            </article>
          ))}
        </div>
      ) : null}

      {projects.length > 0 && view === "grid" ? (
        <div className="board-grid-view">{projects.map(card)}</div>
      ) : null}

      {projects.length > 0 && view === "table" ? (
        <div className="board-table-wrap">
          <table className="board-table">
            <thead>
              <tr>
                <th>项目</th>
                <th>阶段</th>
                <th>团队 / 负责人</th>
                <th>标签</th>
                <th>讨论</th>
                <th>AI 评分</th>
                <th>更新</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {projects.map((project) => (
                <tr key={project.id}>
                  <td>
                    <button className="board-table-project" type="button" onClick={() => onSelect(project.id)}>
                      <span className="project-id">{projectCode(project.id)}</span>
                      <strong>{project.title}</strong>
                      <small>{project.summary}</small>
                    </button>
                  </td>
                  <td><StageBadge status={project.status} /></td>
                  <td><strong>{project.teamName}</strong><small>{project.owner}</small></td>
                  <td><div className="tag-row">{project.tags.map((tag) => <span className="tag" key={tag}>#{tag}</span>)}</div></td>
                  <td>{project.comments.length}</td>
                  <td><Score value={project.aiScore} /></td>
                  <td>{project.updatedAt}</td>
                  <td>
                    <div className="board-table-actions">
                      <button
                        aria-label={`分析 ${project.title}`}
                        className="icon-btn"
                        disabled={!canEdit(project) || aiLoading === project.id}
                        type="button"
                        onClick={() => onAnalyze(project)}
                      >
                        <Icon name="spark" size={14} />
                      </button>
                      <select
                        aria-label={`移动「${project.title}」`}
                        disabled={!canEdit(project)}
                        value={project.status}
                        onChange={(event) => onMove(project.id, event.target.value as ProjectStatus)}
                      >
                        {STATUS_ORDER.map((option) => <option key={option} value={option}>{STATUS_META[option].label}</option>)}
                      </select>
                      {canDelete(project) ? (
                        <button aria-label={`删除项目「${project.title}」`} className="icon-btn danger-action" type="button" onClick={() => onDelete(project)}>
                          <Icon name="trash" size={14} />
                        </button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </div>
  );
}
