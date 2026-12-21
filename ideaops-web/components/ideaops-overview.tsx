"use client";

import type { AppState, Project, ProjectStatus } from "./ideaops-types";

import * as React from "react";

import { STATUS_META, STATUS_ORDER } from "./ideaops-data";
import { DataTable, Meter, RankedBars, SegmentedBar } from "./ideaops-charts";
import {
  AnimatedNumber,
  Avatar,
  Icon,
  Panel,
  Score,
  StageBadge,
  type IconName,
} from "./ideaops-ui";

import { projectCode } from "@/lib/format";
import {
  buildInsights,
  computeMetrics,
  memberRanking,
  scoreRanking,
  stageCounts,
  tagRanking,
} from "@/lib/analytics";

function KpiTile({
  label,
  value,
  note,
  icon,
}: {
  label: string;
  value: number;
  note: string;
  icon: IconName;
}) {
  return (
    <div className="kpi">
      <span className="kpi-icon">
        <Icon name={icon} size={18} />
      </span>
      <span className="kpi-label">{label}</span>
      <AnimatedNumber className="kpi-value" value={value} />
      <span className="kpi-note">{note}</span>
    </div>
  );
}

type StageLanesView = "stages" | "rows" | "grid" | "list";

const STAGE_LANES_VIEWS: { id: StageLanesView; label: string; icon: IconName }[] = [
  { id: "stages", label: "分类", icon: "board" },
  { id: "rows", label: "横排", icon: "columns" },
  { id: "grid", label: "紧凑", icon: "grid" },
  { id: "list", label: "列表", icon: "layers" },
];

function StageProjectCard({ project, onSelect }: { project: Project; onSelect: (id: string) => void }) {
  return (
    <button className="lane-card" type="button" onClick={() => onSelect(project.id)}>
      <strong>{project.title}</strong>
      <span className="lane-summary">{project.summary}</span>
      <span className="tag-row">
        {project.tags.slice(0, 2).map((tag) => (
          <span key={tag} className="tag">#{tag}</span>
        ))}
      </span>
      <span className="lane-card-meta">
        <Avatar initials={project.ownerInitials} name={project.owner} size="sm" />
        <span className="lane-owner">{project.owner}</span>
        <Score value={project.aiScore} />
      </span>
    </button>
  );
}

function StageLanes({ projects, onSelect }: { projects: Project[]; onSelect: (id: string) => void }) {
  const [view, setView] = React.useState<StageLanesView>("stages");

  React.useEffect(() => {
    const saved = window.localStorage.getItem("ideaops-overview-projects-view") as StageLanesView | null;
    if (saved && STAGE_LANES_VIEWS.some((item) => item.id === saved)) setView(saved);
  }, []);

  const changeView = (next: StageLanesView) => {
    setView(next);
    window.localStorage.setItem("ideaops-overview-projects-view", next);
  };

  return (
    <div className="stage-lanes">
      <div className="stage-lanes-viewbar">
        <div aria-label="项目全景布局" className="stage-lanes-switch" role="group">
          {STAGE_LANES_VIEWS.map((item) => (
            <button
              key={item.id}
              aria-pressed={view === item.id}
              className={view === item.id ? "active" : ""}
              type="button"
              onClick={() => changeView(item.id)}
            >
              <Icon name={item.icon} size={12} />
              {item.label}
            </button>
          ))}
        </div>
        <span>{projects.length} 个项目</span>
      </div>

      {projects.length === 0 ? <p className="lane-empty">暂无项目</p> : null}

      {view === "stages" && projects.length > 0 ? (
        <div className="lanes">
          {STATUS_ORDER.map((status) => {
            const meta = STATUS_META[status];
            const items = projects.filter((project) => project.status === status);
            return (
              <div key={status} className={`lane lane-${status}`}>
                <div className="lane-head">
                  <span className="lane-icon"><Icon name={meta.icon} size={15} /></span>
                  <span className="lane-name">{meta.label}</span>
                  <b>{items.length}</b>
                </div>
                <div className="lane-body">
                  {items.map((project) => <StageProjectCard key={project.id} project={project} onSelect={onSelect} />)}
                  {items.length === 0 ? <p className="lane-empty">暂无项目</p> : null}
                </div>
              </div>
            );
          })}
        </div>
      ) : null}

      {view === "rows" && projects.length > 0 ? (
        <div className="lane-rows">
          {STATUS_ORDER.map((status) => {
            const meta = STATUS_META[status];
            const items = projects.filter((project) => project.status === status);
            return (
              <section className={`lane-row lane-${status}`} key={status}>
                <header>
                  <span className="lane-icon"><Icon name={meta.icon} size={14} /></span>
                  <strong>{meta.label}</strong>
                  <b>{items.length}</b>
                </header>
                <div className="lane-row-scroll">
                  {items.map((project) => <StageProjectCard key={project.id} project={project} onSelect={onSelect} />)}
                  {items.length === 0 ? <p className="lane-empty">暂无项目</p> : null}
                </div>
              </section>
            );
          })}
        </div>
      ) : null}

      {view === "grid" && projects.length > 0 ? (
        <div className="lanes-grid">
          {projects.map((project) => <StageProjectCard key={project.id} project={project} onSelect={onSelect} />)}
        </div>
      ) : null}

      {view === "list" && projects.length > 0 ? (
        <div className="lanes-list">
          {projects.map((project) => (
            <button className="lanes-list-item" key={project.id} type="button" onClick={() => onSelect(project.id)}>
              <span className="project-id">{projectCode(project.id)}</span>
              <span className="lanes-list-copy">
                <strong>{project.title}</strong>
                <small>{project.summary}</small>
              </span>
              <StageBadge status={project.status} />
              <span className="lanes-list-owner">{project.owner}</span>
              <Score value={project.aiScore} />
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

const NOTIFICATION_ICON: Record<string, IconName> = {
  comment: "message",
  document: "file",
  status: "arrow",
  mention: "users",
};

type OverviewColumn = "left" | "main" | "right";
type OverviewPanelID =
  | "kpis"
  | "pipeline"
  | "health"
  | "projects"
  | "activity"
  | "team"
  | "tags"
  | "insights";

const DEFAULT_OVERVIEW_LAYOUT: Record<OverviewColumn, OverviewPanelID[]> = {
  left: ["kpis", "pipeline", "team"],
  main: ["health", "projects"],
  right: ["activity", "tags", "insights"],
};
const OVERVIEW_PANEL_IDS: OverviewPanelID[] = [
  "kpis",
  "pipeline",
  "health",
  "projects",
  "activity",
  "team",
  "tags",
  "insights",
];
const OVERVIEW_STORAGE_KEY = "ideaops-overview-layout-v1";

function defaultOverviewLayout() {
  return {
    left: [...DEFAULT_OVERVIEW_LAYOUT.left],
    main: [...DEFAULT_OVERVIEW_LAYOUT.main],
    right: [...DEFAULT_OVERVIEW_LAYOUT.right],
  };
}

export function Overview({
  state,
  projects,
  isFiltered,
  onClearFilter,
  onCreate,
  canCreate,
  onNavigate,
  onSelect,
  onMarkRead,
}: {
  state: AppState;
  projects: Project[];
  isFiltered: boolean;
  onClearFilter: () => void;
  onCreate: () => void;
  canCreate: boolean;
  onNavigate: (view: "board") => void;
  onSelect: (id: string) => void;
  onMarkRead: () => void;
}) {
  const metrics = React.useMemo(
    () => computeMetrics(state, projects),
    [state, projects],
  );
  const stages = React.useMemo(() => stageCounts(projects), [projects]);
  const scores = React.useMemo(() => scoreRanking(projects), [projects]);
  const tags = React.useMemo(() => tagRanking(projects, 5), [projects]);
  const members = React.useMemo(
    () => memberRanking(state, projects),
    [state, projects],
  );
  const insights = React.useMemo(() => buildInsights(projects), [projects]);
  const unread = state.notifications.filter(
    (notification) => !notification.read,
  ).length;
  const stage = (status: ProjectStatus) =>
    stages.find((item) => item.status === status)?.count ?? 0;

  const tiles: {
    label: string;
    value: number;
    note: string;
    icon: IconName;
  }[] = [
    {
      label: "项目总数",
      value: metrics.total,
      note: `已完成 ${metrics.done} · 搁置 ${metrics.paused}`,
      icon: "grid",
    },
    {
      label: "推进中",
      value: metrics.active,
      note: `分析 ${stage("analysis")} · 开发 ${stage("doing")}`,
      icon: "bolt",
    },
    {
      label: "待验证想法",
      value: metrics.ideas,
      note: metrics.total
        ? `占全部 ${Math.round((metrics.ideas / metrics.total) * 100)}%`
        : "暂无项目",
      icon: "lightbulb",
    },
    {
      label: "活跃成员",
      value: metrics.activeMembers,
      note: `共 ${metrics.totalMembers} 位成员`,
      icon: "users",
    },
    {
      label: "文档版本",
      value: metrics.docVersions,
      note: `覆盖 ${metrics.docsCovered} 个项目`,
      icon: "file",
    },
    {
      label: "讨论互动",
      value: metrics.comments,
      note: `其中 AI 回复 ${metrics.aiComments} 条`,
      icon: "message",
    },
  ];

  const [layout, setLayout] = React.useState(defaultOverviewLayout);
  const [savedLayout, setSavedLayout] = React.useState(defaultOverviewLayout);
  const [editing, setEditing] = React.useState(false);
  const [draggedPanel, setDraggedPanel] = React.useState<OverviewPanelID | null>(null);
  const [dropTarget, setDropTarget] = React.useState<OverviewColumn | null>(null);

  React.useEffect(() => {
    try {
      const stored = JSON.parse(
        window.localStorage.getItem(OVERVIEW_STORAGE_KEY) ?? "null",
      ) as Record<OverviewColumn, OverviewPanelID[]> | null;
      if (!stored) return;
      const next = defaultOverviewLayout();
      (Object.keys(next) as OverviewColumn[]).forEach((column) => {
        if (Array.isArray(stored[column])) {
          next[column] = stored[column].filter((id) =>
            OVERVIEW_PANEL_IDS.includes(id),
          );
        }
      });
      const placed = new Set(Object.values(next).flat());
      OVERVIEW_PANEL_IDS.forEach((id) => {
        if (placed.has(id)) return;
        const column = (Object.keys(DEFAULT_OVERVIEW_LAYOUT) as OverviewColumn[]).find(
          (key) => DEFAULT_OVERVIEW_LAYOUT[key].includes(id),
        );
        if (column) next[column].push(id);
      });
      setLayout(next);
      setSavedLayout(next);
    } catch {
      window.localStorage.removeItem(OVERVIEW_STORAGE_KEY);
    }
  }, []);

  const movePanel = (column: OverviewColumn, targetID?: OverviewPanelID) => {
    if (!draggedPanel) return;
    setLayout((current) => {
      const next = {
        left: current.left.filter((id) => id !== draggedPanel),
        main: current.main.filter((id) => id !== draggedPanel),
        right: current.right.filter((id) => id !== draggedPanel),
      };
      const index = targetID ? next[column].indexOf(targetID) : -1;
      if (index >= 0) next[column].splice(index, 0, draggedPanel);
      else next[column].push(draggedPanel);
      return next;
    });
    setDraggedPanel(null);
    setDropTarget(null);
  };

  const moveByOffset = (
    id: OverviewPanelID,
    column: OverviewColumn,
    offset: number,
  ) => {
    const columns: OverviewColumn[] = ["left", "main", "right"];
    const target = columns[columns.indexOf(column) + offset];
    if (!target) return;
    setLayout((current) => {
      const next = {
        left: current.left.filter((item) => item !== id),
        main: current.main.filter((item) => item !== id),
        right: current.right.filter((item) => item !== id),
      };
      next[target].push(id);
      return next;
    });
    setDraggedPanel(null);
  };

  const renderPanel = (id: OverviewPanelID) => {
    switch (id) {
      case "kpis":
        return (
          <Panel icon="activity" subtitle="当前工作区实时概况" title="核心指标">
            <div className="kpi-grid">
              {tiles.map((tile) => <KpiTile key={tile.label} {...tile} />)}
            </div>
          </Panel>
        );
      case "pipeline":
        return (
          <Panel
            icon="layers"
            subtitle="项目在五个阶段中的分布"
            table={
              <DataTable
                caption="各阶段项目数与占比"
                columns={[
                  { key: "stage", label: "阶段" },
                  { key: "count", label: "项目数", numeric: true },
                  { key: "share", label: "占比", numeric: true },
                ]}
                rows={stages.map((item) => ({
                  stage: item.label,
                  count: item.count,
                  share: `${item.share}%`,
                }))}
              />
            }
            title="孵化流水线"
          >
            <SegmentedBar
              segments={stages.map((item) => ({
                key: item.status,
                label: item.label,
                value: item.count,
                share: item.share,
              }))}
              total={metrics.total}
              onSelect={() => onNavigate("board")}
            />
          </Panel>
        );
      case "health":
        return (
          <Panel
            icon="target"
            subtitle="AI 可行性评分 · 满分 100"
            table={
              <DataTable
                caption="各项目 AI 评分"
                columns={[
                  { key: "project", label: "项目" },
                  { key: "stage", label: "阶段" },
                  { key: "score", label: "AI 评分", numeric: true },
                ]}
                rows={scores.map((item) => ({
                  project: item.label,
                  stage: STATUS_META[item.project.status].label,
                  score: item.value,
                }))}
              />
            }
            title="项目健康度"
            tone="blue"
          >
            <div className="health">
              <div className="hero">
                <span className="hero-label">平均 AI 评分</span>
                <div className="overview-score-line">
                  {metrics.avgScore === null ? (
                    <strong className="hero-value">--</strong>
                  ) : (
                    <AnimatedNumber className="hero-value" value={metrics.avgScore} />
                  )}
                  <span className="hero-unit">/ 100</span>
                </div>
                <Meter label="平均 AI 评分" value={metrics.avgScore ?? 0} />
                <span className="hero-note">
                  {metrics.scoredCount
                    ? `${metrics.scoredCount} 个已评分 · 最高 ${metrics.topScore} · 最低 ${metrics.lowScore}`
                    : "还没有项目完成 AI 评分"}
                </span>
              </div>
              <div className="health-bars">
                <RankedBars
                  track
                  emptyLabel="还没有项目完成 AI 评分"
                  items={scores}
                  max={100}
                  unit="分"
                  onSelect={onSelect}
                />
              </div>
            </div>
          </Panel>
        );
      case "projects":
        return (
          <Panel
            bodyClassName="lanes-body"
            className="panel-grow"
            icon="board"
            subtitle="点击卡片查看详情、讨论与文档"
            title="项目全景"
          >
            <StageLanes projects={projects} onSelect={onSelect} />
          </Panel>
        );
      case "activity":
        return (
          <Panel
            action={
              unread > 0 ? (
                <button className="link-button" type="button" onClick={onMarkRead}>
                  全部已读
                </button>
              ) : null
            }
            className="panel-grow"
            icon="bell"
            subtitle={unread > 0 ? `${unread} 条未读` : "全部已读"}
            title="实时动态"
          >
            {state.notifications.length === 0 ? (
              <p className="chart-empty">暂无动态</p>
            ) : (
              <ul className="feed-list">
                {state.notifications.slice(0, 8).map((notification) => (
                  <li
                    key={notification.id}
                    className={notification.read ? "feed-item" : "feed-item unread"}
                  >
                    <span className={`feed-icon feed-${notification.type}`}>
                      <Icon name={NOTIFICATION_ICON[notification.type] ?? "bell"} size={15} />
                    </span>
                    {notification.projectId ? (
                      <button
                        className="notification-content"
                        type="button"
                        onClick={() => onSelect(notification.projectId!)}
                      >
                        <strong>{notification.title}</strong>
                        <span>{notification.detail}</span>
                        <small>{notification.time}</small>
                      </button>
                    ) : (
                      <div>
                        <strong>{notification.title}</strong>
                        <span>{notification.detail}</span>
                        <small>{notification.time}</small>
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </Panel>
        );
      case "team":
        return (
          <Panel
            icon="users"
            subtitle="每位成员参与的项目数"
            table={
              <DataTable
                caption="成员参与与负责的项目数"
                columns={[
                  { key: "member", label: "成员" },
                  { key: "joined", label: "参与", numeric: true },
                  { key: "owned", label: "负责", numeric: true },
                ]}
                rows={members.map((item) => ({
                  member: item.label,
                  joined: item.value,
                  owned: item.owned,
                }))}
              />
            }
            title="团队参与度"
          >
            <RankedBars emptyLabel="暂无成员" items={members} unit="个项目" />
          </Panel>
        );
      case "tags":
        return (
          <Panel
            icon="tag"
            subtitle="标签覆盖的项目数"
            table={
              <DataTable
                caption="标签覆盖的项目数"
                columns={[
                  { key: "tag", label: "标签" },
                  { key: "count", label: "项目数", numeric: true },
                ]}
                rows={tags.map((item) => ({ tag: item.label, count: item.value }))}
              />
            }
            title="标签热度"
          >
            <RankedBars emptyLabel="暂无标签" items={tags} total={metrics.total} unit="个项目" />
          </Panel>
        );
      case "insights":
        return (
          <Panel icon="spark" subtitle="基于当前数据的行动建议" title="AI 洞察" tone="dark">
            <ul className="insight-list">
              {insights.map((insight) => (
                <li key={insight.key}>
                  <span className={`insight-icon insight-${insight.tone}`}>
                    <Icon name={insight.icon} size={16} />
                  </span>
                  <div>
                    <strong>{insight.title}</strong>
                    <p>{insight.body}</p>
                    {insight.projectId ? (
                      <button className="link-button" type="button" onClick={() => onSelect(insight.projectId!)}>
                        查看项目 <Icon name="arrow" size={13} />
                      </button>
                    ) : null}
                  </div>
                </li>
              ))}
            </ul>
          </Panel>
        );
    }
  };

  const renderSlot = (id: OverviewPanelID, column: OverviewColumn, index: number) => (
    <section
      key={id}
      className={`overview-panel-slot overview-panel-${id} ${editing ? "is-editing" : ""} ${dropTarget === column ? "is-drop-target" : ""}`}
      draggable={editing}
      onDragEnd={() => {
        setDraggedPanel(null);
        setDropTarget(null);
      }}
      onDragOver={(event) => {
        if (!editing) return;
        event.preventDefault();
        setDropTarget(column);
      }}
      onDragStart={(event) => {
        if (!editing) return;
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", id);
        setDraggedPanel(id);
      }}
      onDrop={(event) => {
        if (!editing) return;
        event.preventDefault();
        event.stopPropagation();
        movePanel(column, id);
      }}
    >
      {editing ? (
        <div className="overview-slot-tools">
          <span>拖动调整位置</span>
          <button
            aria-label={`向左移动 ${id}`}
            disabled={column === "left"}
            type="button"
            onClick={() => {
              moveByOffset(id, column, -1);
            }}
          >
            <Icon className="overview-flip-icon" name="arrow" size={12} />
          </button>
          <button
            aria-label={`向右移动 ${id}`}
            disabled={column === "right"}
            type="button"
            onClick={() => {
              moveByOffset(id, column, 1);
            }}
          >
            <Icon name="arrow" size={12} />
          </button>
        </div>
      ) : null}
      {renderPanel(id)}
    </section>
  );

  return (
    <div className="screen overview">
      {isFiltered ? (
        <div className="filter-banner">
          <Icon name="search" size={15} />
          <span>筛选结果：<strong>{projects.length}</strong> 个项目</span>
          <button className="link-button" type="button" onClick={onClearFilter}>清除筛选</button>
        </div>
      ) : null}

      <header className="screen-head overview-command">
        <div>
          <p className="kicker">工作台 / 实时总览</p>
          <h1 className="screen-title">工程协作总览</h1>
          <p className="screen-intro">聚合项目流转、交付健康度、团队讨论与文档进展。</p>
        </div>
        <div className="overview-command-actions">
          <span className="overview-live"><i />实时数据 · {unread} 条未读</span>
          {canCreate ? (
            <button className="btn btn-primary" type="button" onClick={onCreate}>
              <Icon name="plus" size={16} />
              新建想法
            </button>
          ) : null}
        </div>
      </header>

      <div className="overview-layout-toolbar">
        <span>
          <Icon name="layers" size={14} />
          总览卡片布局
        </span>
        <button
          aria-pressed={editing}
          className="btn btn-outline btn-sm"
          type="button"
          onClick={() => {
            if (editing) setLayout(savedLayout);
            setEditing((current) => !current);
            setDraggedPanel(null);
          }}
        >
          <Icon name="edit" size={14} />
          {editing ? "退出编辑" : "编辑布局"}
        </button>
      </div>

      {editing ? (
        <div className="overview-editbar" role="status">
          <span>拖动卡片调整顺序，也可放到其他列；保存后仅当前浏览器生效。</span>
          <div>
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => {
                const next = defaultOverviewLayout();
                setLayout(next);
                setSavedLayout(next);
                window.localStorage.setItem(OVERVIEW_STORAGE_KEY, JSON.stringify(next));
                setEditing(false);
              }}
            >
              恢复默认
            </button>
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => {
                setLayout(savedLayout);
                setEditing(false);
              }}
            >
              取消
            </button>
            <button
              className="btn btn-primary btn-sm"
              type="button"
              onClick={() => {
                setSavedLayout(layout);
                window.localStorage.setItem(OVERVIEW_STORAGE_KEY, JSON.stringify(layout));
                setEditing(false);
              }}
            >
              <Icon name="check" size={14} />
              保存布局
            </button>
          </div>
        </div>
      ) : null}

      <div className={`overview-grid ${editing ? "is-editing" : ""}`}>
        {(["left", "main", "right"] as OverviewColumn[]).map((column) => (
          <div
            key={column}
            className={`overview-col overview-${column}`}
            onDragOver={(event) => {
              if (!editing) return;
              event.preventDefault();
              setDropTarget(column);
            }}
            onDrop={(event) => {
              if (!editing) return;
              event.preventDefault();
              movePanel(column);
            }}
          >
            {layout[column].map((id, index) => renderSlot(id, column, index))}
            {editing ? <div className="overview-column-dropzone">拖放到此列</div> : null}
          </div>
        ))}
      </div>
    </div>
  );
}
