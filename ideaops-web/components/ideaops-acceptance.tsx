"use client";

import type { AcceptanceItem } from "./ideaops-types";

import * as React from "react";

import { ThemeToggle } from "./ideaops-shell";
import { BrandMark, Icon, LoadingScreen } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

import { APIError, api } from "@/lib/api";
import { clearSession, getSession } from "@/lib/session";

const STATUS: Record<string, { label: string; className: string }> = {
  delivered: { label: "待验收", className: "status-pending" },
  rejected: { label: "已驳回 · 待重新交付", className: "status-rejected" },
};

export function AcceptancePage() {
  const [items, setItems] = React.useState<AcceptanceItem[] | null>(null);
  const [error, setError] = React.useState("");
  const [notice, setNotice] = React.useState("");
  const [busy, setBusy] = React.useState("");
  const [open, setOpen] = React.useState("");
  const [note, setNote] = React.useState("");

  const leave = React.useCallback(() => {
    clearSession();
    window.location.href = "/login";
  }, []);

  const refresh = React.useCallback(async () => {
    try {
      setItems(await api.acceptanceQueue());
      setError("");
    } catch (loadError) {
      if (loadError instanceof APIError && loadError.status === 401) {
        leave();

        return;
      }
      setError(loadError instanceof Error ? loadError.message : "加载失败");
    }
  }, [leave]);

  React.useEffect(() => {
    if (!getSession()) {
      leave();

      return;
    }
    void refresh();
  }, [leave, refresh]);

  const review = (item: AcceptanceItem, action: "accept" | "reject") => {
    if (busy) return;
    setBusy(item.id + action);
    setNotice("");
    setError("");
    void api
      .reviewDelivery(item.projectId, item.id, action, note.trim())
      .then(() => {
        setNote("");
        setNotice(
          action === "accept"
            ? `${item.version} 验收已通过`
            : `${item.version} 已驳回，开发方将收到整改要求`,
        );

        return refresh();
      })
      .catch((cause) =>
        setError(cause instanceof Error ? cause.message : "操作失败"),
      )
      .finally(() => setBusy(""));
  };

  if (!items && !error) return <LoadingScreen label="正在加载验收工作台…" />;

  return (
    <div className="issue-page">
      <header className="issue-topbar">
        <div className="issue-topbar-inner">
          <button
            className="issue-brand"
            type="button"
            onClick={() => {
              window.location.href = "/";
            }}
          >
            <BrandMark />
            <strong>客户验收工作台</strong>
          </button>
          <div className="issue-account">
            <ThemeToggle />
            <button
              aria-label="退出登录"
              className="icon-btn"
              title="退出登录"
              type="button"
              onClick={leave}
            >
              <Icon name="logout" size={16} />
            </button>
          </div>
        </div>
      </header>

      <main className="issue-container">
        <section className="issue-hero">
          <div>
            <span className="eyebrow">ACCEPTANCE · 客户验收</span>
            <h1>待验收的交付包</h1>
            <p>
              在线预览交付快照，填写验收意见后通过或驳回；驳回会驱动需求变更与再次交付流程。
            </p>
          </div>
          <button
            className="btn btn-outline"
            type="button"
            onClick={() => void refresh()}
          >
            <Icon name="history" size={15} />
            刷新
          </button>
        </section>

        {notice ? (
          <p className="issue-notice" role="status">
            <Icon name="info" size={15} />
            {notice}
          </p>
        ) : null}
        {error ? (
          <p className="field-error" role="alert">
            <Icon name="alert" size={14} />
            {error}
          </p>
        ) : null}

        <ul className="delivery-list acceptance-list">
          {(items ?? []).map((item) => (
            <li key={item.id} className="acceptance-card">
              <div className="delivery-row">
                <div className="delivery-row-main">
                  <strong>
                    {item.projectTitle} · {item.version} · {item.title}
                  </strong>
                  <small>
                    {item.deliveredBy} 于 {item.deliveredAt} 交付 ·{" "}
                    {item.snapshot.length} 个文件
                    {item.feedback ? ` · 上次意见：${item.feedback}` : ""}
                  </small>
                  {item.description ? (
                    <MarkdownView content={item.description} />
                  ) : null}
                </div>
                <span
                  className={`delivery-status ${STATUS[item.status]?.className ?? "status-draft"}`}
                >
                  {STATUS[item.status]?.label ?? item.status}
                </span>
              </div>
              <details
                open={open === item.id}
                onToggle={(event) =>
                  setOpen(event.currentTarget.open ? item.id : "")
                }
              >
                <summary>在线预览交付文件（{item.snapshot.length}）</summary>
                <div className="acceptance-preview">
                  {item.snapshot.map((file) => (
                    <details key={file.path}>
                      <summary>{file.path}</summary>
                      <MarkdownView content={file.content} />
                    </details>
                  ))}
                </div>
              </details>
              <div className="accept-strip">
                <input
                  placeholder="验收意见（驳回时必填）"
                  value={note}
                  onChange={(event) => setNote(event.target.value)}
                />
                <button
                  className="btn btn-primary btn-sm"
                  disabled={Boolean(busy)}
                  type="button"
                  onClick={() => review(item, "accept")}
                >
                  <Icon name="check" size={14} />
                  {busy === item.id + "accept" ? "提交中…" : "验收通过"}
                </button>
                <button
                  className="btn btn-danger btn-sm"
                  disabled={!note.trim() || Boolean(busy)}
                  type="button"
                  onClick={() => review(item, "reject")}
                >
                  {busy === item.id + "reject" ? "提交中…" : "驳回"}
                </button>
              </div>
            </li>
          ))}
          {items && items.length === 0 ? (
            <li className="issue-empty">
              <Icon name="checkCircle" size={22} />
              <strong>没有待验收的交付包</strong>
              <span>开发方生成交付包后，会第一时间出现在这里。</span>
            </li>
          ) : null}
        </ul>
      </main>
    </div>
  );
}
