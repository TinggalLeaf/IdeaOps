"use client";

import * as React from "react";

import { Icon } from "./ideaops-ui";

import { api } from "@/lib/api";
import { diffLines } from "@/lib/diff";

export function CommentHistoryModal({
  projectId,
  commentId,
  onClose,
}: {
  projectId: string;
  commentId: string;
  onClose: () => void;
}) {
  const ref = React.useRef<HTMLDialogElement>(null);
  const [data, setData] = React.useState<Awaited<
    ReturnType<typeof api.getCommentHistory>
  > | null>(null);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    const dialog = ref.current;
    if (dialog && !dialog.open) dialog.showModal();
    api
      .getCommentHistory(projectId, commentId)
      .then(setData)
      .catch((loadError) =>
        setError(
          loadError instanceof Error ? loadError.message : "历史记录加载失败",
        ),
      );
  }, [projectId, commentId]);

  return (
    // 点击 dialog 自身即点击遮罩背景（::backdrop），用于点击背景关闭。
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions
    <dialog
      ref={ref}
      className="comment-history-dialog"
      onClose={onClose}
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) ref.current?.close();
      }}
    >
      <div className="dialog-inner">
        <header className="comment-history-head">
          <div>
            <span className="section-kicker">
              <Icon name="history" size={14} />
              评论版本历史
            </span>
            <h2>修改记录与 Diff</h2>
            <p>历史仅供项目团队成员查看，不会提供给 AI。</p>
          </div>
          <button
            aria-label="关闭历史记录"
            className="icon-btn"
            type="button"
            onClick={() => ref.current?.close()}
          >
            <Icon name="close" />
          </button>
        </header>
        {error ? <p className="field-error">{error}</p> : null}
        {!data && !error ? <p className="repository-empty">正在读取历史…</p> : null}
        <div className="comment-history-list">
          {data?.history.map((entry, index) => {
            const nextBody = data.history[index + 1]?.body ?? data.comment.body;
            const changes = diffLines(entry.body, nextBody);
            return (
              <section className="comment-history-version" key={entry.id}>
                <header>
                  <strong>✏️ 第 {index + 1} 次修改</strong>
                  <span>{entry.editedBy} · {entry.editedAt}</span>
                </header>
                <div className="diff-view" role="table">
                  {changes.map((line, lineIndex) => (
                    <div
                      className={`diff-line diff-${line.type}`}
                      key={`${lineIndex}-${line.type}`}
                      role="row"
                    >
                      <span className="diff-line-number" role="cell">
                        {line.oldLine ?? ""}
                      </span>
                      <span className="diff-line-number" role="cell">
                        {line.newLine ?? ""}
                      </span>
                      <span className="diff-marker" role="cell">
                        {line.type === "added" ? "+" : line.type === "removed" ? "−" : ""}
                      </span>
                      <span className="diff-line-text" role="cell">
                        {line.text || " "}
                      </span>
                    </div>
                  ))}
                </div>
              </section>
            );
          })}
          {data && data.history.length === 0 ? (
            <p className="repository-empty">这条评论还没有修改记录。</p>
          ) : null}
        </div>
      </div>
    </dialog>
  );
}
