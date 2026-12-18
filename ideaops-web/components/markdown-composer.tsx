"use client";

import * as React from "react";

import { Icon } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

type EditorMode = "edit" | "preview" | "split";

export function MarkdownComposer({
  value,
  onChange,
  label,
  placeholder,
  rows = 6,
  name,
  id,
  disabled = false,
  defaultMode = "edit",
  onKeyDown,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
  placeholder: string;
  rows?: number;
  name?: string;
  id?: string;
  disabled?: boolean;
  defaultMode?: EditorMode;
  onKeyDown?: React.KeyboardEventHandler<HTMLTextAreaElement>;
}) {
  const [mode, setMode] = React.useState<EditorMode>(defaultMode);
  const generatedID = React.useId();
  const textareaID = id ?? `markdown-${generatedID}`;
  const modes = [
    { id: "edit" as const, label: "编辑", icon: "edit" as const },
    { id: "preview" as const, label: "预览", icon: "eye" as const },
    { id: "split" as const, label: "分栏", icon: "columns" as const },
  ];

  return (
    <div className={`md-composer md-mode-${mode}`}>
      {name ? <input name={name} type="hidden" value={value} /> : null}
      <div className="md-toolbar">
        <span>
          <Icon name="file" size={13} />
          Markdown
        </span>
        <div
          aria-label={`${label}显示模式`}
          className="md-mode-switch"
          role="group"
        >
          {modes.map((item) => (
            <button
              key={item.id}
              aria-pressed={mode === item.id}
              className={mode === item.id ? "active" : ""}
              type="button"
              onClick={() => setMode(item.id)}
            >
              <Icon name={item.icon} size={13} />
              {item.label}
            </button>
          ))}
        </div>
      </div>
      <div className="md-workspace">
        {mode !== "preview" ? (
          <textarea
            aria-label={label}
            disabled={disabled}
            id={textareaID}
            placeholder={placeholder}
            rows={rows}
            value={value}
            onChange={(event) => onChange(event.target.value)}
            onKeyDown={onKeyDown}
          />
        ) : null}
        {mode !== "edit" ? (
          <div aria-label={`${label} Markdown 预览`} className="md-preview">
            {value.trim() ? (
              <MarkdownView content={value} />
            ) : (
              <p className="md-placeholder">
                暂无内容，切换到编辑模式开始编写。
              </p>
            )}
          </div>
        ) : null}
      </div>
      <div className="md-footnote">
        支持 GFM：加粗、列表、任务、表格、链接和代码高亮
      </div>
    </div>
  );
}
