"use client";

import type { RankedItem } from "@/lib/analytics";

import * as React from "react";
import { createPortal } from "react-dom";

/* ---------- 悬停 / 聚焦提示 ---------- */

type TipState = { x: number; y: number; content: React.ReactNode } | null;

export function useTip() {
  const [tip, setTip] = React.useState<TipState>(null);

  const show = (
    event: React.MouseEvent<Element> | React.FocusEvent<Element>,
    content: React.ReactNode,
  ) => {
    if ("clientX" in event) {
      setTip({ x: event.clientX, y: event.clientY, content });

      return;
    }
    const rect = event.currentTarget.getBoundingClientRect();

    setTip({ x: rect.left + rect.width / 2, y: rect.top, content });
  };

  const move = (event: React.MouseEvent<Element>) =>
    setTip((current) =>
      current ? { ...current, x: event.clientX, y: event.clientY } : current,
    );

  const hide = () => setTip(null);

  return { tip, show, move, hide };
}

export function TipContent({
  title,
  value,
  unit,
  note,
}: {
  title: string;
  value: React.ReactNode;
  unit?: string;
  note?: string;
}) {
  return (
    <>
      <div className="tip-value">
        <strong>{value}</strong>
        {unit ? <span>{unit}</span> : null}
      </div>
      <div className="tip-label">{title}</div>
      {note ? <div className="tip-note">{note}</div> : null}
    </>
  );
}

export function TipLayer({ tip }: { tip: TipState }) {
  if (!tip || typeof document === "undefined") return null;
  const viewport = window.innerWidth;
  const x = Math.min(Math.max(tip.x, 150), viewport - 150);

  return createPortal(
    <div
      className="chart-tip"
      role="tooltip"
      style={{ left: x, top: Math.max(tip.y - 14, 8) }}
    >
      {tip.content}
    </div>,
    document.body,
  );
}

/* ---------- 表格视图 ---------- */

export function DataTable({
  caption,
  columns,
  rows,
}: {
  caption: string;
  columns: { key: string; label: string; numeric?: boolean }[];
  rows: Record<string, React.ReactNode>[];
}) {
  return (
    <div className="chart-table-wrap">
      <table className="chart-table">
        <caption className="sr-only">{caption}</caption>
        <thead>
          <tr>
            {columns.map((column) => (
              <th
                key={column.key}
                className={column.numeric ? "numeric" : undefined}
                scope="col"
              >
                {column.label}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => (
            <tr key={index}>
              {columns.map((column) => (
                <td
                  key={column.key}
                  className={column.numeric ? "numeric" : undefined}
                >
                  {row[column.key]}
                </td>
              ))}
            </tr>
          ))}
          {rows.length === 0 ? (
            <tr>
              <td className="chart-table-empty" colSpan={columns.length}>
                暂无数据
              </td>
            </tr>
          ) : null}
        </tbody>
      </table>
    </div>
  );
}

/* ---------- 整体占比：高分段条 ---------- */

function useWidth<T extends HTMLElement>() {
  const ref = React.useRef<T>(null);
  const [width, setWidth] = React.useState(0);

  React.useEffect(() => {
    const node = ref.current;

    if (!node) return;
    setWidth(node.getBoundingClientRect().width);
    const observer = new ResizeObserver((entries) => {
      const entry = entries[0];

      if (entry) setWidth(entry.contentRect.width);
    });

    observer.observe(node);

    return () => observer.disconnect();
  }, []);

  return [ref, width] as const;
}

function Segment({
  label,
  value,
  share,
  tone,
  onSelect,
  onShow,
  onMove,
  onHide,
}: {
  label: string;
  value: number;
  share: number;
  tone: string;
  onSelect?: () => void;
  onShow: (
    event: React.MouseEvent<Element> | React.FocusEvent<Element>,
  ) => void;
  onMove: (event: React.MouseEvent<Element>) => void;
  onHide: () => void;
}) {
  const [ref, width] = useWidth<HTMLButtonElement>();
  // 只有放得下数字时才在色块内打印，否则交给图例、提示和表格视图。
  const fits = width >= 34;

  return (
    <button
      ref={ref}
      aria-label={`${label}：${value} 个项目，占 ${share}%`}
      className={`seg-block stage-${tone}`}
      style={{ flexGrow: value }}
      type="button"
      onBlur={onHide}
      onClick={onSelect}
      onFocus={onShow}
      onMouseEnter={onShow}
      onMouseLeave={onHide}
      onMouseMove={onMove}
    >
      {fits ? <span className="seg-value">{value}</span> : null}
    </button>
  );
}

export function SegmentedBar({
  segments,
  total,
  unit = "个项目",
  onSelect,
}: {
  segments: { key: string; label: string; value: number; share: number }[];
  total: number;
  unit?: string;
  onSelect?: (key: string) => void;
}) {
  const { tip, show, move, hide } = useTip();

  if (total === 0) {
    return <p className="chart-empty">暂无项目</p>;
  }

  return (
    <>
      <div className="seg-bar">
        {segments
          .filter((segment) => segment.value > 0)
          .map((segment) => (
            <Segment
              key={segment.key}
              label={segment.label}
              share={segment.share}
              tone={segment.key}
              value={segment.value}
              onHide={hide}
              onMove={move}
              onSelect={onSelect ? () => onSelect(segment.key) : undefined}
              onShow={(event) =>
                show(
                  event,
                  <TipContent
                    note={`占全部 ${segment.share}%`}
                    title={segment.label}
                    unit={unit}
                    value={segment.value}
                  />,
                )
              }
            />
          ))}
      </div>
      <ul className="seg-legend">
        {segments.map((segment) => (
          <li key={segment.key}>
            <i className={`legend-swatch stage-${segment.key}`} />
            <span>{segment.label}</span>
            <b className={segment.value === 0 ? "is-zero" : undefined}>
              {segment.share}%
            </b>
          </li>
        ))}
      </ul>
      <TipLayer tip={tip} />
    </>
  );
}

/* ---------- 排序比较：横向条形 ---------- */

export function RankedBars({
  items,
  max,
  unit = "",
  track = false,
  onSelect,
  emptyLabel = "暂无数据",
  total,
}: {
  items: RankedItem[];
  /** 条形的满刻度；不传则取最大值。 */
  max?: number;
  unit?: string;
  /** 是否显示同色系底轨（用于有固定满分的指标，如 100 分制评分）。 */
  track?: boolean;
  onSelect?: (key: string) => void;
  emptyLabel?: string;
  /** 总量，用于在提示中显示占比。 */
  total?: number;
}) {
  const { tip, show, move, hide } = useTip();

  if (items.length === 0) {
    return <p className="chart-empty">{emptyLabel}</p>;
  }
  const scale = max ?? Math.max(...items.map((item) => item.value), 1);

  return (
    <>
      <ul className="bar-list">
        {items.map((item) => {
          const ratio = Math.min(Math.max(item.value / scale, 0), 1);
          const share =
            total && total > 0
              ? `占 ${Math.round((item.value / total) * 100)}%`
              : undefined;
          const note = [item.note, share].filter(Boolean).join(" · ");
          const tipContent = (
            <TipContent
              note={note || undefined}
              title={item.label}
              unit={unit}
              value={item.value}
            />
          );
          const body = (
            <>
              <span className="bar-head">
                <span className="bar-name">
                  {item.stage ? (
                    <i className={`legend-swatch stage-${item.stage}`} />
                  ) : null}
                  <span>{item.label}</span>
                </span>
                <b className="bar-value">{item.value}</b>
              </span>
              <span className={track ? "bar-track" : "bar-line"}>
                <span
                  className="bar-fill"
                  style={{ width: `${ratio * 100}%` }}
                />
              </span>
            </>
          );

          return (
            <li key={item.key}>
              {onSelect ? (
                <button
                  className="bar-row"
                  type="button"
                  onBlur={hide}
                  onClick={() => onSelect(item.key)}
                  onFocus={(event) => show(event, tipContent)}
                  onMouseEnter={(event) => show(event, tipContent)}
                  onMouseLeave={hide}
                  onMouseMove={move}
                >
                  {body}
                </button>
              ) : (
                // 不可点击的行只提供悬停提示；数值本身就在行内，键盘用户可读。
                <div
                  className="bar-row"
                  onMouseEnter={(event) => show(event, tipContent)}
                  onMouseLeave={hide}
                  onMouseMove={move}
                >
                  {body}
                </div>
              )}
            </li>
          );
        })}
      </ul>
      <TipLayer tip={tip} />
    </>
  );
}

/* ---------- 单个比例：仪表条 ---------- */

export function Meter({
  value,
  label,
  tone = "accent",
}: {
  value: number;
  label: string;
  tone?: "accent" | "good" | "warning" | "serious";
}) {
  const clamped = Math.min(Math.max(value, 0), 100);

  return (
    <div
      aria-label={label}
      aria-valuemax={100}
      aria-valuemin={0}
      aria-valuenow={Math.round(clamped)}
      className={`meter meter-${tone}`}
      role="meter"
    >
      <span style={{ width: `${clamped}%` }} />
    </div>
  );
}
