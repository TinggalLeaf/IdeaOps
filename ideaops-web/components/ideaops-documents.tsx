"use client";

import type { Project } from "./ideaops-types";

import * as React from "react";

import { DataTable, RankedBars } from "./ideaops-charts";
import { EmptyState, Icon, PageHeader, Panel, StageBadge } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

import { projectCode } from "@/lib/format";
import { documentRanking } from "@/lib/analytics";

export function Documents({
  projects,
  onSelect,
  onGenerate,
}: {
  projects: Project[];
  onSelect: (id: string) => void;
  onGenerate: (project: Project) => Promise<void>;
}) {
  const versionsFor = (project: Project) =>
    project.phase === "design" && project.designVersions.length > 0
      ? project.designVersions
      : project.documentVersions;
  const docs = projects.filter((project) => versionsFor(project).length > 0);
  const ranking = React.useMemo(() => documentRanking(projects), [projects]);
  const [activeId, setActiveId] = React.useState<string | null>(null);
  const [versionIndex, setVersionIndex] = React.useState(0);
  const [busyId, setBusyId] = React.useState<string | null>(null);

  const active = docs.find((project) => project.id === activeId) ?? docs[0];
  const versions = active ? versionsFor(active) : [];
  const version = versions[Math.min(versionIndex, versions.length - 1)];
  const timeline = docs.flatMap((project) =>
    versionsFor(project).map((item) => ({ item, project })),
  );

  const generate = async (project: Project) => {
    setBusyId(project.id);
    try {
      await onGenerate(project);
    } finally {
      setBusyId(null);
    }
  };

  const pick = (id: string) => {
    setActiveId(id);
    setVersionIndex(0);
  };

  return (
    <div className="screen">
      <PageHeader
        description="AI 根据最新讨论增量整理项目文档，保留每一次决策。"
        eyebrow="智能中心"
        title="文档中心"
      />

      <div className="docs-layout">
        <div className="docs-side">
          <Panel
            icon="file"
            subtitle={`${docs.length} 个项目已建立文档`}
            title="项目文档"
          >
            {docs.length === 0 ? (
              <EmptyState
                description="在项目详情中生成第一版文档。"
                icon="file"
                title="还没有项目文档"
              />
            ) : (
              <ul className="doc-list">
                {docs.map((project) => {
                  const latest = versionsFor(project)[0];

                  return (
                    <li key={project.id}>
                      <button
                        aria-current={
                          active?.id === project.id ? "true" : undefined
                        }
                        className={
                          active?.id === project.id
                            ? "doc-row active"
                            : "doc-row"
                        }
                        type="button"
                        onClick={() => pick(project.id)}
                      >
                        <span className="doc-icon">
                          <Icon name="file" size={17} />
                        </span>
                        <span className="doc-copy">
                          <strong>{project.title}</strong>
                          <small>
                            {latest.label} · {latest.createdAt} ·{" "}
                            {latest.author}
                          </small>
                        </span>
                        <span className="doc-count">
                          {versionsFor(project).length} 版
                        </span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </Panel>

          <Panel
            icon="chart"
            subtitle="每个项目沉淀的文档版本数"
            table={
              <DataTable
                caption="各项目的文档版本数"
                columns={[
                  { key: "project", label: "项目" },
                  { key: "versions", label: "版本数", numeric: true },
                ]}
                rows={ranking.map((item) => ({
                  project: item.label,
                  versions: item.value,
                }))}
              />
            }
            title="版本分布"
          >
            <RankedBars
              emptyLabel="暂无文档版本"
              items={ranking}
              unit="个版本"
              onSelect={pick}
            />
          </Panel>
        </div>

        <div className="docs-main">
          <Panel
            action={
              active ? (
                <div className="panel-tools">
                  <select
                    aria-label="选择文档版本"
                    value={Math.min(versionIndex, versions.length - 1)}
                    onChange={(event) =>
                      setVersionIndex(Number(event.target.value))
                    }
                  >
                    {versions.map((item, index) => (
                      <option key={item.id} value={index}>
                        {item.label} · {item.createdAt}
                      </option>
                    ))}
                  </select>
                  <button
                    className="btn btn-ghost btn-sm"
                    disabled={busyId === active.id}
                    type="button"
                    onClick={() => void generate(active)}
                  >
                    <Icon name="spark" size={14} />
                    {busyId === active.id
                      ? "生成中…"
                      : active.phase === "design"
                        ? "更新设计文档"
                        : "重新生成"}
                  </button>
                  <button
                    className="btn btn-outline btn-sm"
                    type="button"
                    onClick={() => onSelect(active.id)}
                  >
                    打开详情
                    <Icon name="arrow" size={14} />
                  </button>
                </div>
              ) : null
            }
            className="panel-grow"
            icon="file"
            subtitle={
              active && version
                ? `${projectCode(active.id)} · ${version.changeSummary}`
                : "选择一个项目查看文档"
            }
            title={active ? active.title : "文档预览"}
          >
            {active && version ? (
              <div className="doc-preview">
                <div className="doc-preview-meta">
                  <StageBadge status={active.status} />
                  {active.phase === "design" ? (
                    <span className="phase-badge phase-design">设计文档</span>
                  ) : null}
                  <span>
                    {version.label} · {version.author} · {version.createdAt}
                  </span>
                </div>
                <MarkdownView content={version.content} />
              </div>
            ) : (
              <EmptyState
                description="AI 会根据项目讨论生成结构化文档。"
                icon="file"
                title="还没有可预览的文档"
              />
            )}
          </Panel>

          <Panel icon="history" subtitle="最近生成的文档版本" title="版本活动">
            {timeline.length === 0 ? (
              <p className="chart-empty">暂无版本记录</p>
            ) : (
              <ol className="timeline">
                {timeline.slice(0, 8).map(({ item, project }) => (
                  <li key={item.id}>
                    <span className="timeline-dot" />
                    <div>
                      <strong>
                        {item.label} · {project.title}
                      </strong>
                      <span>{item.changeSummary}</span>
                      <small>
                        {item.createdAt} · {item.author}
                      </small>
                    </div>
                  </li>
                ))}
              </ol>
            )}
          </Panel>
        </div>
      </div>
    </div>
  );
}
