import type { ProjectStatus } from "./ideaops-types";

/**
 * 项目阶段是按顺序推进的流水线，所以阶段色使用同一色相的明度色阶
 * （idea → done 逐渐远离背景），搁置项目使用中性灰。颜色定义在 globals.css。
 */
export const STATUS_META: Record<
  ProjectStatus,
  {
    label: string;
    short: string;
    icon: "lightbulb" | "compass" | "bolt" | "checkCircle" | "pause";
    hint: string;
  }
> = {
  idea: {
    label: "创意构思",
    short: "构思",
    icon: "lightbulb",
    hint: "刚记录下来的想法",
  },
  analysis: {
    label: "可行性分析",
    short: "分析",
    icon: "compass",
    hint: "正在验证价值与技术路径",
  },
  doing: {
    label: "开发中",
    short: "开发",
    icon: "bolt",
    hint: "已进入实现阶段",
  },
  done: {
    label: "已完成",
    short: "完成",
    icon: "checkCircle",
    hint: "已交付或验证完毕",
  },
  paused: {
    label: "已搁置",
    short: "搁置",
    icon: "pause",
    hint: "暂时停止推进",
  },
};

export const STATUS_ORDER: ProjectStatus[] = [
  "idea",
  "analysis",
  "doing",
  "done",
  "paused",
];
