"use client";

import type { Project, ProjectStatus } from "./ideaops-types";

import * as React from "react";

import { STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { Avatar, Icon, PageHeader, Score } from "./ideaops-ui";

import { projectCode } from "@/lib/format";

export const ALL_TAGS = "全部标签";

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
  const [draggedId, setDraggedId] = React.useState<string | null>(null);
  const [dragOver, setDragOver] = React.useState<ProjectStatus | null>(null);

  const drop = (event: React.DragEvent, status: ProjectStatus) => {
    event.preventDefault();
    const id = event.dataTransfer.getData("text/plain") || draggedId;
    const dragged = projects.find((project) => project.id === id);

    setDraggedId(null);
    setDragOver(null);
    if (dragged && dragged.status !== status && canEdit(dragged)) {
      onMove(dragged.id, status);
    }
  };

  return (
    <div className="screen">
      <PageHeader
        actions={
          canCreate ? (
            <button
              className="btn btn-primary"
              type="button"
              onClick={onCreate}
            >
              <Icon name="plus" size={16} />
              新建想法
            </button>
          ) : undefined
        }
        description="从一个想法开始，持续沉淀讨论与决策。拖动卡片或使用下拉菜单即可流转阶段。"
        eyebrow="项目中心"
        title="项目看板"
      />

      <div className="toolbar">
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
            <button
              className="link-button"
              type="button"
              onClick={onClearFilter}
            >
              清除筛选
            </button>
          ) : null}
        </span>
      </div>

      {projects.length === 0 && !isFiltered ? (
        <div className="board-empty">
          <span className="empty-icon">
            <Icon name="board" size={24} />
          </span>
          <div>
            <strong>从第一个真实项目开始</strong>
            <p>
              工作区没有预置项目。记录一个问题、想法或正在推进的工作，再逐步沉淀讨论与文档。
            </p>
          </div>
          {canCreate ? (
            <button
              className="btn btn-primary"
              type="button"
              onClick={onCreate}
            >
              <Icon name="plus" size={16} />
              创建项目
            </button>
          ) : (
            <span className="status-pill">仅管理员可创建</span>
          )}
        </div>
      ) : null}

      <div className="kanban">
        {STATUS_ORDER.map((status) => {
          const meta = STATUS_META[status];
          const items = projects.filter((project) => project.status === status);

          return (
            <section
              key={status}
              aria-label={meta.label}
              className={`kanban-col stage-${status} ${dragOver === status ? "drag-over" : ""}`}
              onDragLeave={(event) => {
                if (
                  !event.currentTarget.contains(event.relatedTarget as Node)
                ) {
                  setDragOver((current) =>
                    current === status ? null : current,
                  );
                }
              }}
              onDragOver={(event) => {
                event.preventDefault();
                event.dataTransfer.dropEffect = "move";
                if (dragOver !== status) setDragOver(status);
              }}
              onDrop={(event) => drop(event, status)}
            >
              <header className="kanban-head">
                <span className="kanban-icon">
                  <Icon name={meta.icon} size={15} />
                </span>
                <strong>{meta.label}</strong>
                <b>{items.length}</b>
                {canCreate ? (
                  <button
                    aria-label={`在${meta.label}中新建想法`}
                    className="icon-btn"
                    title={`在${meta.label}中新建`}
                    type="button"
                    onClick={onCreate}
                  >
                    <Icon name="plus" size={15} />
                  </button>
                ) : null}
              </header>
              <div className="kanban-body">
                {items.map((project) => {
                  const editable = canEdit(project);

                  return (
                    <article
                      key={project.id}
                      className={`kcard ${draggedId === project.id ? "dragging" : ""}`}
                      draggable={editable}
                      onDragEnd={() => {
                        setDraggedId(null);
                        setDragOver(null);
                      }}
                      onDragStart={(event) => {
                        if (!editable) {
                          event.preventDefault();

                          return;
                        }
                        event.dataTransfer.effectAllowed = "move";
                        event.dataTransfer.setData("text/plain", project.id);
                        setDraggedId(project.id);
                      }}
                    >
                      <button
                        className="kcard-main"
                        type="button"
                        onClick={() => onSelect(project.id)}
                      >
                        <div className="kcard-top">
                          <span className="project-id">
                            {projectCode(project.id)}
                          </span>
                          <span className="kcard-time">
                            <Icon name="clock" size={12} />
                            {project.updatedAt}
                          </span>
                        </div>
                        <h3>{project.title}</h3>
                        <p>{project.summary}</p>
                        <div className="tag-row">
                          {project.tags.map((tag) => (
                            <span key={tag} className="tag">
                              #{tag}
                            </span>
                          ))}
                        </div>
                        <div className="kcard-foot">
                          <div className="member-stack">
                            {project.members.slice(0, 3).map((member) => (
                              <Avatar
                                key={member}
                                initials={member.slice(0, 1)}
                                name={member}
                                size="sm"
                              />
                            ))}
                            {project.members.length > 3 ? (
                              <span className="member-more">
                                +{project.members.length - 3}
                              </span>
                            ) : null}
                          </div>
                          <Score value={project.aiScore} />
                        </div>
                      </button>
                      {canDelete(project) ? (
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
                          disabled={!editable || aiLoading === project.id}
                          type="button"
                          onClick={() => onAnalyze(project)}
                        >
                          <Icon name="spark" size={14} />
                          {aiLoading === project.id ? "分析中…" : "AI 分析"}
                        </button>
                        <select
                          aria-label={`移动「${project.title}」`}
                          disabled={!editable}
                          value={project.status}
                          onChange={(event) =>
                            onMove(
                              project.id,
                              event.target.value as ProjectStatus,
                            )
                          }
                        >
                          {STATUS_ORDER.map((option) => (
                            <option key={option} value={option}>
                              {STATUS_META[option].label}
                            </option>
                          ))}
                        </select>
                      </div>
                    </article>
                  );
                })}
                {items.length === 0 ? (
                  <div className="kanban-empty">
                    <Icon name="plus" size={16} />
                    <span>拖动项目到这里</span>
                  </div>
                ) : null}
              </div>
            </section>
          );
        })}
      </div>
    </div>
  );
}
