"use client";

import type { ProjectStatus } from "./ideaops-types";

import * as React from "react";

import { STATUS_META } from "./ideaops-data";

const paths = {
  grid: (
    <>
      <rect height="7" rx="1.5" width="7" x="3" y="3" />
      <rect height="7" rx="1.5" width="7" x="14" y="3" />
      <rect height="7" rx="1.5" width="7" x="3" y="14" />
      <rect height="7" rx="1.5" width="7" x="14" y="14" />
    </>
  ),
  board: (
    <>
      <rect height="16" rx="1.5" width="6" x="4" y="4" />
      <rect height="10" rx="1.5" width="6" x="14" y="4" />
    </>
  ),
  file: (
    <>
      <path d="M6 3h8l4 4v14H6z" />
      <path d="M14 3v5h5M9 13h6M9 17h6" />
    </>
  ),
  folder: <path d="M3 6a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />,
  branch: (
    <>
      <circle cx="6" cy="5" r="2" />
      <circle cx="18" cy="6" r="2" />
      <circle cx="6" cy="19" r="2" />
      <path d="M6 7v10M8 12h6a4 4 0 0 0 4-4" />
    </>
  ),
  code: <path d="m8 8-4 4 4 4M16 8l4 4-4 4M14 5l-4 14" />,
  bolt: <path d="m13 2-9 12h7l-1 8 9-12h-7z" />,
  users: (
    <>
      <path d="M16 20v-1.5a4.5 4.5 0 0 0-4.5-4.5h-3A4.5 4.5 0 0 0 4 18.5V20" />
      <circle cx="10" cy="7" r="3" />
      <path d="M17 11a3 3 0 1 0-1.2-5.75M20 20v-1.5a4.5 4.5 0 0 0-3.2-4.3" />
    </>
  ),
  settings: (
    <>
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.06.06-1.42 1.42-.06-.06a1.7 1.7 0 0 0-1.88-.34 1.7 1.7 0 0 0-1.03 1.56V20h-2v-.09a1.7 1.7 0 0 0-1.03-1.56 1.7 1.7 0 0 0-1.88.34l-.06.06-1.42-1.42.06-.06A1.7 1.7 0 0 0 9.4 15a1.7 1.7 0 0 0-1.56-1.03H7v-2h.84A1.7 1.7 0 0 0 9.4 10a1.7 1.7 0 0 0-.34-1.88L9 8.06l1.42-1.42.06.06a1.7 1.7 0 0 0 1.88.34A1.7 1.7 0 0 0 13.4 5.5V5h2v.5a1.7 1.7 0 0 0 1.03 1.54 1.7 1.7 0 0 0 1.88-.34l.06-.06 1.42 1.42-.06.06A1.7 1.7 0 0 0 19.4 10a1.7 1.7 0 0 0 1.56 1.03H21v2h-.04A1.7 1.7 0 0 0 19.4 15Z" />
    </>
  ),
  bell: <path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4" />,
  search: (
    <>
      <circle cx="10.5" cy="10.5" r="6.5" />
      <path d="m16 16 5 5" />
    </>
  ),
  plus: <path d="M12 5v14M5 12h14" />,
  arrow: <path d="M5 12h14M13 6l6 6-6 6" />,
  chevron: <path d="m9 18 6-6-6-6" />,
  check: <path d="m5 12 4 4L19 6" />,
  spark: (
    <>
      <path d="m12 3-1.4 5.6L5 10l5.6 1.4L12 17l1.4-5.6L19 10l-5.6-1.4z" />
      <path d="m19 16-.7 2.3L16 19l2.3.7L19 22l.7-2.3L22 19l-2.3-.7z" />
    </>
  ),
  link: (
    <>
      <path d="M10 13a5 5 0 0 0 7.07.07l2-2a5 5 0 0 0-7.07-7.07l-1.15 1.15" />
      <path d="M14 11a5 5 0 0 0-7.07-.07l-2 2A5 5 0 0 0 7 20l1.15-1.15" />
    </>
  ),
  external: (
    <>
      <path d="M14 4h6v6M20 4l-9 9" />
      <path d="M19 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5" />
    </>
  ),
  menu: <path d="M4 6h16M4 12h16M4 18h16" />,
  close: <path d="m6 6 12 12M18 6 6 18" />,
  more: (
    <>
      <circle cx="5" cy="12" fill="currentColor" r="1" />
      <circle cx="12" cy="12" fill="currentColor" r="1" />
      <circle cx="19" cy="12" fill="currentColor" r="1" />
    </>
  ),
  clock: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v5l3 2" />
    </>
  ),
  shield: <path d="M12 3 20 6v5c0 5-3.4 8.5-8 10-4.6-1.5-8-5-8-10V6z" />,
  lightbulb: (
    <>
      <path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3Z" />
      <path d="M9.5 19h5M10.5 21.5h3" />
    </>
  ),
  compass: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="m15.5 8.5-2 5-5 2 2-5z" />
    </>
  ),
  checkCircle: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="m8.5 12.5 2.5 2.5 4.5-5" />
    </>
  ),
  pause: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M10 9v6M14 9v6" />
    </>
  ),
  activity: <path d="M3 12h4l2.5-6 5 12 2.5-6H21" />,
  tag: (
    <>
      <path d="M3 12V4a1 1 0 0 1 1-1h8l9 9-9 9z" />
      <circle cx="7.5" cy="7.5" r="1.2" />
    </>
  ),
  message: (
    <path d="M4 5h16a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H9l-5 4V6a1 1 0 0 1 1-1Z" />
  ),
  target: (
    <>
      <circle cx="12" cy="12" r="9" />
      <circle cx="12" cy="12" r="5" />
      <circle cx="12" cy="12" fill="currentColor" r="1" />
    </>
  ),
  layers: (
    <>
      <path d="m12 3 9 5-9 5-9-5z" />
      <path d="m3 13 9 5 9-5" />
    </>
  ),
  sun: (
    <>
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    </>
  ),
  moon: <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5Z" />,
  maximize: <path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5" />,
  minimize: <path d="M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5" />,
  refresh: (
    <>
      <path d="M20 11a8 8 0 0 0-14.5-4.5L4 8M4 4v4h4" />
      <path d="M4 13a8 8 0 0 0 14.5 4.5L20 16M20 20v-4h-4" />
    </>
  ),
  send: <path d="m21 3-9 9M21 3l-6 18-3-9-9-3z" />,
  image: (
    <>
      <rect height="16" rx="2" width="18" x="3" y="4" />
      <circle cx="8.5" cy="9.5" r="1.5" />
      <path d="m21 16-5-5L6 20" />
    </>
  ),
  eye: (
    <>
      <path d="M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6S2 12 2 12Z" />
      <circle cx="12" cy="12" r="2.5" />
    </>
  ),
  columns: (
    <>
      <rect height="16" rx="2" width="20" x="2" y="4" />
      <path d="M12 4v16" />
    </>
  ),
  edit: (
    <>
      <path d="M4 20h4L19 9a2.1 2.1 0 0 0-3-3L5 17z" />
      <path d="M14.5 7.5l3 3" />
    </>
  ),
  key: (
    <>
      <circle cx="8" cy="15" r="4" />
      <path d="m10.8 12.2 8.2-8.2M16 7l3 3M14 9l2 2" />
    </>
  ),
  power: <path d="M12 3v9M6.5 6.5a8 8 0 1 0 11 0" />,
  logout: <path d="M10 4H5v16h5M14 8l4 4-4 4M18 12H9" />,
  trash: (
    <>
      <path d="M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6" />
    </>
  ),
  alert: (
    <>
      <path d="M12 4 3 20h18z" />
      <path d="M12 10v4M12 17.5v.5" />
    </>
  ),
  info: (
    <>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 11v5M12 8v.5" />
    </>
  ),
  history: (
    <>
      <path d="M4 12a8 8 0 1 0 2.5-5.8L4 8M4 4v4h4" />
      <path d="M12 8v4l3 2" />
    </>
  ),
  table: (
    <>
      <rect height="16" rx="2" width="18" x="3" y="4" />
      <path d="M3 10h18M9 10v10" />
    </>
  ),
  chart: <path d="M3 20h18M6 20v-6M11 20V6M16 20v-9" />,
} satisfies Record<string, React.ReactNode>;

export type IconName = keyof typeof paths;

export function Icon({
  name,
  size = 18,
  className,
}: {
  name: IconName;
  size?: number;
  className?: string;
}) {
  return (
    <svg
      aria-hidden="true"
      className={className ? `icon ${className}` : "icon"}
      fill="none"
      height={size}
      stroke="currentColor"
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth={1.8}
      viewBox="0 0 24 24"
      width={size}
    >
      {paths[name]}
    </svg>
  );
}

const AVATAR_TONES = ["blue", "violet", "aqua", "orange", "magenta", "green"];

/** 头像颜色跟随成员本身（按名字哈希），不随排序或筛选变化。 */
function toneFor(value: string) {
  let hash = 0;

  for (const char of value) {
    hash = (hash * 31 + (char.codePointAt(0) ?? 0)) >>> 0;
  }

  return AVATAR_TONES[hash % AVATAR_TONES.length];
}

export function Avatar({
  initials,
  name,
  size = "md",
}: {
  initials: string;
  name?: string;
  size?: "sm" | "md" | "lg";
}) {
  return (
    <span
      className={`avatar avatar-${size} avatar-${toneFor(name ?? initials)}`}
      title={name}
    >
      {initials}
    </span>
  );
}

/** AI 评分：数字是标签，圆点形状 + 状态色表示档位（≥85 好，≥70 需关注，其余需验证）。 */
export function Score({ value }: { value: number }) {
  if (!value) {
    return (
      <span className="score score-pending">
        <i />
        待分析
      </span>
    );
  }
  const band = value >= 85 ? "good" : value >= 70 ? "warning" : "serious";

  return (
    <span className={`score score-${band}`} title={`AI 评分 ${value} / 100`}>
      <i />
      {value}
    </span>
  );
}

export function StageBadge({
  status,
  short = false,
}: {
  status: ProjectStatus;
  short?: boolean;
}) {
  const meta = STATUS_META[status];

  return (
    <span className={`stage-badge stage-${status}`}>
      <Icon name={meta.icon} size={14} />
      {short ? meta.short : meta.label}
    </span>
  );
}

export function Panel({
  title,
  subtitle,
  icon,
  action,
  table,
  tableLabel,
  tone = "light",
  className,
  bodyClassName,
  children,
}: {
  title: string;
  subtitle?: React.ReactNode;
  icon?: IconName;
  action?: React.ReactNode;
  /** 图表的表格视图（无障碍等价物）；传入后标题栏出现切换按钮。 */
  table?: React.ReactNode;
  tableLabel?: string;
  /** 卡片底色：纸面、蓝底或深底；下方的底板颜色随之取深或取浅。 */
  tone?: "light" | "blue" | "dark";
  className?: string;
  bodyClassName?: string;
  children: React.ReactNode;
}) {
  const [showTable, setShowTable] = React.useState(false);
  const headingId = React.useId();

  return (
    <section
      aria-labelledby={headingId}
      className={`panel panel-${tone}${className ? ` ${className}` : ""}`}
    >
      <div className="panel-face">
        <header className="panel-head">
          <div className="panel-title">
            {icon ? (
              <span className="panel-icon">
                <Icon name={icon} size={16} />
              </span>
            ) : null}
            <div>
              <h2 id={headingId}>{title}</h2>
              {subtitle ? <p>{subtitle}</p> : null}
            </div>
          </div>
          <div className="panel-tools">
            {action}
            {table ? (
              <button
                aria-label={`${tableLabel ?? title}：${showTable ? "返回图表" : "查看数据表"}`}
                aria-pressed={showTable}
                className="chip-button"
                type="button"
                onClick={() => setShowTable((current) => !current)}
              >
                <Icon name={showTable ? "chart" : "table"} size={14} />
                {showTable ? "图表" : "表格"}
              </button>
            ) : null}
          </div>
        </header>
        <div
          className={
            bodyClassName ? `panel-body ${bodyClassName}` : "panel-body"
          }
        >
          {showTable && table ? table : children}
        </div>
      </div>
    </section>
  );
}

export function PageHeader({
  eyebrow,
  title,
  description,
  actions,
}: {
  eyebrow: string;
  title: string;
  description: string;
  actions?: React.ReactNode;
}) {
  return (
    <div className="page-header">
      <div>
        <span className="eyebrow">{eyebrow}</span>
        <h1>{title}</h1>
        <p>{description}</p>
      </div>
      {actions ? <div className="page-actions">{actions}</div> : null}
    </div>
  );
}

export function EmptyState({
  icon,
  title,
  description,
  action,
}: {
  icon: IconName;
  title: string;
  description: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="empty-state">
      <span className="empty-icon">
        <Icon name={icon} size={22} />
      </span>
      <strong>{title}</strong>
      <span>{description}</span>
      {action}
    </div>
  );
}

export type ToastTone = "success" | "error" | "info";

export function Toast({ text, tone }: { text: string; tone: ToastTone }) {
  return (
    <div className={`toast toast-${tone}`} role="status">
      <span className="toast-icon">
        <Icon
          name={tone === "error" ? "alert" : tone === "info" ? "info" : "check"}
          size={15}
        />
      </span>
      {text}
    </div>
  );
}

export function AnimatedNumber({
  value,
  className,
}: {
  value: number;
  className?: string;
}) {
  const [display, setDisplay] = React.useState(value);
  const previous = React.useRef(0);

  React.useEffect(() => {
    const from = previous.current;

    previous.current = value;
    if (from === value) return;
    const reduced =
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;

    if (reduced) {
      setDisplay(value);

      return;
    }
    const duration = 650;
    const start = performance.now();
    let frame = 0;
    const tick = (now: number) => {
      const progress = Math.min((now - start) / duration, 1);
      const eased = 1 - (1 - progress) ** 3;

      setDisplay(Math.round(from + (value - from) * eased));
      if (progress < 1) frame = window.requestAnimationFrame(tick);
    };

    frame = window.requestAnimationFrame(tick);

    return () => window.cancelAnimationFrame(frame);
  }, [value]);

  return (
    <strong aria-label={String(value)} className={className}>
      <span aria-hidden="true">{display}</span>
    </strong>
  );
}

export function BrandMark({ size = "md" }: { size?: "sm" | "md" | "lg" }) {
  return <span className={`brand-mark brand-mark-${size}`}>i</span>;
}

export function LoadingScreen({ label }: { label: string }) {
  return (
    <div className="app-loading" role="status">
      <BrandMark size="lg" />
      <span>{label}</span>
    </div>
  );
}
