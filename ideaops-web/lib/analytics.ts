import type {
  AppState,
  AuditLog,
  Project,
  ProjectStatus,
  User,
} from "@/components/ideaops-types";

import { STATUS_META, STATUS_ORDER } from "@/components/ideaops-data";

export type StageCount = {
  status: ProjectStatus;
  label: string;
  count: number;
  share: number;
};

export type Metrics = {
  total: number;
  active: number;
  ideas: number;
  done: number;
  paused: number;
  scoredCount: number;
  avgScore: number | null;
  topScore: number | null;
  lowScore: number | null;
  docVersions: number;
  docsCovered: number;
  comments: number;
  aiComments: number;
  activeMembers: number;
  totalMembers: number;
};

export type RankedItem = {
  key: string;
  label: string;
  value: number;
  note?: string;
  /** 可选阶段标记：在名称前显示阶段色点（阶段色为同一色相的明度色阶）。 */
  stage?: ProjectStatus;
};

export type ProjectRank = RankedItem & { project: Project };
export type MemberRank = RankedItem & { user: User; owned: number };

export type Insight = {
  key: string;
  icon: "target" | "lightbulb" | "file" | "checkCircle";
  tone: "good" | "warning" | "serious";
  title: string;
  body: string;
  projectId?: string;
};

const countBy = (projects: Project[], status: ProjectStatus) =>
  projects.filter((project) => project.status === status).length;

export function stageCounts(projects: Project[]): StageCount[] {
  const total = projects.length;

  return STATUS_ORDER.map((status) => {
    const count = countBy(projects, status);

    return {
      status,
      label: STATUS_META[status].label,
      count,
      share: total ? Math.round((count / total) * 100) : 0,
    };
  });
}

export function computeMetrics(state: AppState, projects: Project[]): Metrics {
  const scored = projects.filter((project) => project.aiScore > 0);
  const scores = scored.map((project) => project.aiScore);
  const comments = projects.flatMap((project) => project.comments);

  return {
    total: projects.length,
    active: countBy(projects, "analysis") + countBy(projects, "doing"),
    ideas: countBy(projects, "idea"),
    done: countBy(projects, "done"),
    paused: countBy(projects, "paused"),
    scoredCount: scored.length,
    avgScore: scores.length
      ? Math.round(
          scores.reduce((sum, score) => sum + score, 0) / scores.length,
        )
      : null,
    topScore: scores.length ? Math.max(...scores) : null,
    lowScore: scores.length ? Math.min(...scores) : null,
    docVersions: projects.reduce(
      (sum, project) => sum + project.documentVersions.length,
      0,
    ),
    docsCovered: projects.filter(
      (project) => project.documentVersions.length > 0,
    ).length,
    comments: comments.length,
    aiComments: comments.filter((comment) => comment.isAI).length,
    activeMembers: state.users.filter((user) => user.active).length,
    totalMembers: state.users.length,
  };
}

export function scoreRanking(projects: Project[]): ProjectRank[] {
  return projects
    .filter((project) => project.aiScore > 0)
    .sort((a, b) => b.aiScore - a.aiScore)
    .map((project) => ({
      key: project.id,
      label: project.title,
      value: project.aiScore,
      note: `${STATUS_META[project.status].label} · ${project.aiLabel}`,
      stage: project.status,
      project,
    }));
}

export function tagRanking(projects: Project[], limit = 8): RankedItem[] {
  const counts = new Map<string, number>();

  for (const project of projects) {
    for (const tag of project.tags) {
      counts.set(tag, (counts.get(tag) ?? 0) + 1);
    }
  }

  return Array.from(counts, ([label, value]) => ({ key: label, label, value }))
    .sort(
      (a, b) => b.value - a.value || a.label.localeCompare(b.label, "zh-CN"),
    )
    .slice(0, limit);
}

export function memberRanking(
  state: AppState,
  projects: Project[],
): MemberRank[] {
  return state.users
    .map((user) => ({
      key: user.id,
      label: user.name,
      value: projects.filter((project) => project.members.includes(user.name))
        .length,
      owned: projects.filter((project) => project.owner === user.name).length,
      user,
    }))
    .sort((a, b) => b.value - a.value || b.owned - a.owned);
}

export function documentRanking(projects: Project[], limit = 8): RankedItem[] {
  return projects
    .filter((project) => project.documentVersions.length > 0)
    .map((project) => ({
      key: project.id,
      label: project.title,
      value: project.documentVersions.length,
      note: `最新 ${project.documentVersions[0].label}`,
      stage: project.status,
    }))
    .sort((a, b) => b.value - a.value)
    .slice(0, limit);
}

export function actionRanking(logs: AuditLog[], limit = 8): RankedItem[] {
  const counts = new Map<string, number>();

  for (const log of logs) {
    counts.set(log.action, (counts.get(log.action) ?? 0) + 1);
  }
  const ranked = Array.from(counts, ([label, value]) => ({
    key: label,
    label,
    value,
  })).sort((a, b) => b.value - a.value);

  if (ranked.length <= limit) return ranked;
  // 超过上限的尾部合并为“其他”，不生成新的颜色或条目。
  const rest = ranked.slice(limit - 1);

  return [
    ...ranked.slice(0, limit - 1),
    {
      key: "__other__",
      label: "其他",
      value: rest.reduce((sum, item) => sum + item.value, 0),
    },
  ];
}

const quote = (title: string) => `「${title}」`;

export function buildInsights(projects: Project[]): Insight[] {
  const insights: Insight[] = [];
  const scored = [...projects]
    .filter((project) => project.aiScore > 0)
    .sort((a, b) => b.aiScore - a.aiScore);
  const top = scored[0];

  if (top) {
    insights.push({
      key: "top",
      icon: "target",
      tone: "good",
      title: "优先推进",
      body: `${quote(top.title)} AI 评分 ${top.aiScore}，${top.aiLabel}。`,
      projectId: top.id,
    });
  }
  const pending = projects.filter((project) => project.status === "idea");

  if (pending.length) {
    const names = pending
      .slice(0, 2)
      .map((project) => quote(project.title))
      .join("、");

    insights.push({
      key: "pending",
      icon: "lightbulb",
      tone: "warning",
      title: "待验证想法",
      body: `${pending.length} 个想法还在构思阶段：${names}${pending.length > 2 ? " 等" : ""}。`,
      projectId: pending[0].id,
    });
  }
  const undocumented = projects.filter(
    (project) =>
      (project.status === "doing" || project.status === "analysis") &&
      project.documentVersions.length === 0,
  );

  if (undocumented.length) {
    const names = undocumented
      .slice(0, 2)
      .map((project) => quote(project.title))
      .join("、");

    insights.push({
      key: "docs",
      icon: "file",
      tone: "serious",
      title: "缺少项目文档",
      body: `${names}${undocumented.length > 2 ? ` 等 ${undocumented.length} 个项目` : ""}正在推进，但还没有沉淀文档。`,
      projectId: undocumented[0].id,
    });
  }
  if (!insights.length) {
    insights.push({
      key: "calm",
      icon: "checkCircle",
      tone: "good",
      title: "状态良好",
      body: "当前没有需要特别关注的项目。",
    });
  }

  return insights.slice(0, 3);
}
