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
  type IconName,
} from "./ideaops-ui";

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

function StageLanes({
  projects,
  onSelect,
}: {
  projects: Project[];
  onSelect: (id: string) => void;
}) {
  return (
    <div className="lanes">
      {STATUS_ORDER.map((status) => {
        const meta = STATUS_META[status];
        const items = projects.filter((project) => project.status === status);

        return (
          <div key={status} className={`lane lane-${status}`}>
            <div className="lane-head">
              <span className="lane-icon">
                <Icon name={meta.icon} size={15} />
              </span>
              <span className="lane-name">{meta.label}</span>
              <b>{items.length}</b>
            </div>
            <div className="lane-body">
              {items.map((project) => (
                <button
                  key={project.id}
                  className="lane-card"
                  type="button"
                  onClick={() => onSelect(project.id)}
                >
                  <strong>{project.title}</strong>
                  <span className="lane-summary">{project.summary}</span>
                  <span className="tag-row">
                    {project.tags.slice(0, 2).map((tag) => (
                      <span key={tag} className="tag">
                        #{tag}
                      </span>
                    ))}
                  </span>
                  <span className="lane-card-meta">
                    <Avatar
                      initials={project.ownerInitials}
                      name={project.owner}
                      size="sm"
                    />
                    <span className="lane-owner">{project.owner}</span>
                    <Score value={project.aiScore} />
                  </span>
                </button>
              ))}
              {items.length === 0 ? (
                <p className="lane-empty">暂无项目</p>
              ) : null}
            </div>
          </div>
        );
      })}
    </div>
  );
}

const NOTIFICATION_ICON: Record<string, IconName> = {
  comment: "message",
  document: "file",
  status: "arrow",
  mention: "users",
};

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

  return (
    <div className="screen overview">
      {isFiltered ? (
        <div className="filter-banner">
          <Icon name="search" size={15} />
          <span>
            筛选结果：<strong>{projects.length}</strong> 个项目
          </span>
          <button className="link-button" type="button" onClick={onClearFilter}>
            清除筛选
          </button>
        </div>
      ) : null}

      <header className="screen-head">
        <div>
          <p className="kicker">工作台 / 实时总览</p>
          <h1 className="screen-title">想法，正在成形。</h1>
          <p className="screen-intro">
            从构思到交付，一屏看清每个项目的状态、结构与进展。
          </p>
        </div>
        {canCreate ? (
          <button className="btn btn-primary" type="button" onClick={onCreate}>
            <Icon name="plus" size={16} />
            新建想法
          </button>
        ) : null}
      </header>

      <div className="overview-grid">
        <div className="overview-col overview-left">
          <Panel icon="activity" subtitle="当前工作区实时概况" title="核心指标">
            <div className="kpi-grid">
              {tiles.map((tile) => (
                <KpiTile key={tile.label} {...tile} />
              ))}
            </div>
          </Panel>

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

          <Panel
            className="panel-grow"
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
        </div>

        <div className="overview-col overview-main">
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
                {metrics.avgScore === null ? (
                  <strong className="hero-value">--</strong>
                ) : (
                  <AnimatedNumber
                    className="hero-value"
                    value={metrics.avgScore}
                  />
                )}
                <span className="hero-unit">/ 100</span>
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

          <Panel
            bodyClassName="lanes-body"
            className="panel-grow"
            icon="board"
            subtitle="点击卡片查看详情、讨论与文档"
            title="项目全景"
          >
            <StageLanes projects={projects} onSelect={onSelect} />
          </Panel>
        </div>

        <div className="overview-col overview-right">
          <Panel
            action={
              unread > 0 ? (
                <button
                  className="link-button"
                  type="button"
                  onClick={onMarkRead}
                >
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
                    className={
                      notification.read ? "feed-item" : "feed-item unread"
                    }
                  >
                    <span className={`feed-icon feed-${notification.type}`}>
                      <Icon
                        name={NOTIFICATION_ICON[notification.type] ?? "bell"}
                        size={15}
                      />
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
                rows={tags.map((item) => ({
                  tag: item.label,
                  count: item.value,
                }))}
              />
            }
            title="标签热度"
          >
            <RankedBars
              emptyLabel="暂无标签"
              items={tags}
              total={metrics.total}
              unit="个项目"
            />
          </Panel>

          <Panel
            icon="spark"
            subtitle="基于当前数据的行动建议"
            title="AI 洞察"
            tone="dark"
          >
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
                      <button
                        className="link-button"
                        type="button"
                        onClick={() => onSelect(insight.projectId!)}
                      >
                        查看项目 <Icon name="arrow" size={13} />
                      </button>
                    ) : null}
                  </div>
                </li>
              ))}
            </ul>
          </Panel>
        </div>
      </div>
    </div>
  );
}
