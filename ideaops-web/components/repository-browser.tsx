"use client";

import type { Project, RepositoryFile } from "./ideaops-types";

import * as React from "react";

import { Icon } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

import { APIError, api } from "@/lib/api";

function parentPath(value: string) {
  const parts = value.split("/");
  parts.pop();
  return parts.join("/");
}

function formatBytes(size: number) {
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

export function RepositoryBrowser({
  project,
  canEdit,
  onChange,
}: {
  project: Project;
  canEdit: boolean;
  onChange?: () => void | Promise<void>;
}) {
  const [files, setFiles] = React.useState<RepositoryFile[]>([]);
  const [selectedPath, setSelectedPath] = React.useState("README.md");
  const [selectedFile, setSelectedFile] = React.useState<RepositoryFile | null>(
    null,
  );
  const [collapsed, setCollapsed] = React.useState<Set<string>>(new Set());
  const [loading, setLoading] = React.useState(true);
  const [fileLoading, setFileLoading] = React.useState(false);
  const [error, setError] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const [editing, setEditing] = React.useState(false);
  const [draft, setDraft] = React.useState("");
  const [createType, setCreateType] = React.useState<
    "file" | "directory" | null
  >(null);
  const [newPath, setNewPath] = React.useState("");
  const [confirmDelete, setConfirmDelete] = React.useState(false);

  const loadTree = React.useCallback(async () => {
    try {
      const items = await api.listProjectFiles(project.id);
      setFiles(items);
      setSelectedPath((current) =>
        current === "" || items.some((item) => item.path === current)
          ? current
          : items.some((item) => item.path === "README.md")
            ? "README.md"
            : items[0]?.path || "",
      );
      setError("");
    } catch (loadError) {
      setError(
        loadError instanceof Error ? loadError.message : "项目文件加载失败",
      );
    } finally {
      setLoading(false);
    }
  }, [project.id]);

  React.useEffect(() => {
    setLoading(true);
    void loadTree();
  }, [loadTree]);

  const selectedNode = files.find((item) => item.path === selectedPath);

  React.useEffect(() => {
    setEditing(false);
    setConfirmDelete(false);
    if (selectedNode?.type !== "file") {
      setSelectedFile(null);
      return;
    }
    let active = true;
    setFileLoading(true);
    api
      .getProjectFile(project.id, selectedNode.path)
      .then((item) => {
        if (!active) return;
        setSelectedFile(item);
        setDraft(item.content ?? "");
        setError("");
      })
      .catch((loadError) => {
        if (active)
          setError(
            loadError instanceof Error ? loadError.message : "文件读取失败",
          );
      })
      .finally(() => {
        if (active) setFileLoading(false);
      });
    return () => {
      active = false;
    };
  }, [project.id, selectedNode?.path, selectedNode?.type, selectedNode?.updatedAt]);

  const refresh = async () => {
    await loadTree();
    await onChange?.();
  };

  const save = async () => {
    if (!selectedFile) return;
    setBusy(true);
    try {
      await api.saveProjectFile(project.id, selectedFile.path, draft);
      setEditing(false);
      await refresh();
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : "保存失败");
    } finally {
      setBusy(false);
    }
  };

  const create = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!createType || !newPath.trim()) return;
    setBusy(true);
    try {
      const created = await api.createProjectPath(
        project.id,
        newPath.trim(),
        createType,
      );
      setCreateType(null);
      setNewPath("");
      if (created.type === "file") setSelectedPath(created.path);
      await refresh();
    } catch (createError) {
      setError(
        createError instanceof Error ? createError.message : "新建路径失败",
      );
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (!selectedPath) return;
    setBusy(true);
    try {
      await api.deleteProjectPath(project.id, selectedPath);
      setSelectedPath("README.md");
      setConfirmDelete(false);
      await refresh();
    } catch (deleteError) {
      if (deleteError instanceof APIError && deleteError.status === 404) {
        setSelectedPath("README.md");
        await refresh();
      } else {
        setError(
          deleteError instanceof Error ? deleteError.message : "删除失败",
        );
      }
    } finally {
      setBusy(false);
    }
  };

  const visibleFiles = files.filter((item) => {
    const parts = item.path.split("/").slice(0, -1);
    let current = "";
    return !parts.some((part) => {
      current = current ? `${current}/${part}` : part;
      return collapsed.has(current);
    });
  });
  const directoryPath = selectedNode?.type === "directory" ? selectedPath : "";
  const entries = files.filter(
    (item) => parentPath(item.path) === directoryPath,
  );
  const breadcrumbs = selectedPath ? selectedPath.split("/") : [];
  const basePath =
    selectedNode?.type === "directory"
      ? `${selectedPath}/`
      : selectedPath
        ? `${parentPath(selectedPath)}${parentPath(selectedPath) ? "/" : ""}`
        : "";
  const fileCount = files.filter((item) => item.type === "file").length;

  return (
    <section className="repository-shell" aria-label="项目仓库">
      <header className="repository-toolbar">
        <div className="repository-branch">
          <span className="repository-branch-name">
            <Icon name="branch" size={15} />
            main
          </span>
          <span>{fileCount} 个文件</span>
          <span className="repository-root-label">项目根目录</span>
        </div>
        {canEdit ? (
          <div className="repository-actions">
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => {
                setCreateType("directory");
                setNewPath(basePath);
              }}
            >
              <Icon name="folder" size={14} />
              新建文件夹
            </button>
            <button
              className="btn btn-outline btn-sm"
              type="button"
              onClick={() => {
                setCreateType("file");
                setNewPath(basePath);
              }}
            >
              <Icon name="plus" size={14} />
              新建文件
            </button>
          </div>
        ) : null}
      </header>

      {createType ? (
        <form className="repository-create" onSubmit={create}>
          <Icon name={createType === "file" ? "file" : "folder"} size={16} />
          <input
            ref={(node) => node?.focus()}
            aria-label={createType === "file" ? "新文件路径" : "新文件夹路径"}
            placeholder={
              createType === "file" ? "docs/DESIGN.md" : "docs/specs"
            }
            value={newPath}
            onChange={(event) => setNewPath(event.target.value)}
          />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy || !newPath.trim()}
            type="submit"
          >
            创建
          </button>
          <button
            className="btn btn-ghost btn-sm"
            type="button"
            onClick={() => setCreateType(null)}
          >
            取消
          </button>
        </form>
      ) : null}
      {error ? <p className="repository-error">{error}</p> : null}

      <div className="repository-workspace">
        <aside className="repository-tree">
          <div className="repository-tree-head">
            <strong>文件树</strong>
            <button
              aria-label="刷新文件树"
              className="icon-btn"
              type="button"
              onClick={() => void loadTree()}
            >
              <Icon name="refresh" size={13} />
            </button>
          </div>
          <button
            className={`repository-root ${selectedPath === "" ? "active" : ""}`}
            type="button"
            onClick={() => setSelectedPath("")}
          >
            <Icon name="code" size={14} />
            {project.title}
          </button>
          <div className="repository-tree-list">
            {visibleFiles.map((item) => {
              const depth = item.path.split("/").length - 1;
              const isCollapsed = collapsed.has(item.path);
              const isAncestor =
                item.type === "directory" &&
                selectedPath.startsWith(`${item.path}/`);
              const currentDirectory =
                selectedNode?.type === "directory"
                  ? selectedPath
                  : parentPath(selectedPath);
              const inCurrentBranch =
                currentDirectory !== "" &&
                item.path.startsWith(`${currentDirectory}/`);
              return (
                <div
                  key={item.path}
                  className={`repository-tree-row ${selectedPath === item.path ? "active" : ""} ${isAncestor ? "current-ancestor" : ""} ${inCurrentBranch ? "current-branch" : ""}`}
                  style={
                    {
                      paddingLeft: `${6 + depth * 14}px`,
                      "--tree-indent": `${depth * 14}px`,
                    } as React.CSSProperties
                  }
                  title={item.path}
                >
                  {item.type === "directory" ? (
                    <button
                      aria-expanded={!isCollapsed}
                      aria-label={`${isCollapsed ? "展开" : "收起"} ${item.path}`}
                      className="repository-tree-toggle"
                      type="button"
                      onClick={() =>
                        setCollapsed((current) => {
                          const next = new Set(current);
                          if (next.has(item.path)) next.delete(item.path);
                          else next.add(item.path);
                          return next;
                        })
                      }
                    >
                      <Icon
                        className={isCollapsed ? "collapsed" : "expanded"}
                        name="chevron"
                        size={12}
                      />
                    </button>
                  ) : (
                    <span className="repository-tree-spacer" />
                  )}
                  <button
                    className="repository-tree-label"
                    type="button"
                    onClick={() => setSelectedPath(item.path)}
                  >
                    <Icon
                      name={item.type === "directory" ? "folder" : "file"}
                      size={14}
                    />
                    <span>{item.name}</span>
                  </button>
                </div>
              );
            })}
          </div>
        </aside>

        <div className="repository-content">
          <nav className="repository-breadcrumb" aria-label="文件路径">
            <button type="button" onClick={() => setSelectedPath("")}>
              <Icon name="code" size={14} />
              {project.title}
            </button>
            {breadcrumbs.map((part, index) => (
              <React.Fragment key={`${index}-${part}`}>
                <span>/</span>
                <button
                  type="button"
                  onClick={() =>
                    setSelectedPath(breadcrumbs.slice(0, index + 1).join("/"))
                  }
                >
                  {part}
                </button>
              </React.Fragment>
            ))}
          </nav>

          {loading ? (
            <div className="repository-empty">正在读取项目文件…</div>
          ) : selectedNode?.type === "file" ? (
            <article className="repository-file-view">
              <header className="repository-file-head">
                <div>
                  <Icon name="file" size={15} />
                  <strong>{selectedNode.name}</strong>
                  <span>{formatBytes(selectedNode.size)}</span>
                </div>
                <div className="repository-file-actions">
                  {canEdit && !editing ? (
                    <button
                      className="btn btn-ghost btn-sm"
                      type="button"
                      onClick={() => setEditing(true)}
                    >
                      <Icon name="edit" size={13} />
                      编辑
                    </button>
                  ) : null}
                  {canEdit ? (
                    <button
                      aria-label={`删除 ${selectedNode.path}`}
                      className="icon-btn danger-action"
                      type="button"
                      onClick={() => setConfirmDelete(true)}
                    >
                      <Icon name="trash" size={14} />
                    </button>
                  ) : null}
                </div>
              </header>
              <div className="repository-file-meta">
                <span>{selectedNode.updatedBy}</span>
                <span>{selectedNode.updatedAt}</span>
              </div>
              {confirmDelete ? (
                <div className="repository-confirm" role="alert">
                  <span>确认删除 {selectedNode.path}？此操作会写入审计。</span>
                  <button
                    className="btn btn-danger btn-sm"
                    disabled={busy}
                    type="button"
                    onClick={() => void remove()}
                  >
                    确认删除
                  </button>
                </div>
              ) : null}
              {fileLoading ? (
                <div className="repository-empty">正在读取文件…</div>
              ) : editing ? (
                <div className="repository-editor">
                  <textarea
                    aria-label={`编辑 ${selectedNode.path}`}
                    spellCheck={false}
                    value={draft}
                    onChange={(event) => setDraft(event.target.value)}
                  />
                  <div className="repository-editor-actions">
                    <button
                      className="btn btn-ghost btn-sm"
                      type="button"
                      onClick={() => {
                        setDraft(selectedFile?.content ?? "");
                        setEditing(false);
                      }}
                    >
                      取消
                    </button>
                    <button
                      className="btn btn-primary btn-sm"
                      disabled={busy}
                      type="button"
                      onClick={() => void save()}
                    >
                      <Icon name="check" size={14} />
                      {busy ? "保存中…" : "保存文件"}
                    </button>
                  </div>
                </div>
              ) : selectedNode.name.toLowerCase().endsWith(".md") ? (
                <div className="repository-markdown">
                  <MarkdownView content={selectedFile?.content ?? ""} />
                </div>
              ) : (
                <pre className="repository-code">
                  <code>{selectedFile?.content ?? ""}</code>
                </pre>
              )}
            </article>
          ) : (
            <div className="repository-directory">
              <div className="repository-directory-head">
                <span>名称</span>
                <span>最近修改</span>
                <span>修改者</span>
              </div>
              {entries.map((item) => (
                <div className="repository-entry" key={item.path}>
                  <button
                    type="button"
                    onClick={() => setSelectedPath(item.path)}
                  >
                    <Icon
                      name={item.type === "directory" ? "folder" : "file"}
                      size={15}
                    />
                    <strong>{item.name}</strong>
                    {item.type === "file" ? (
                      <small>{formatBytes(item.size)}</small>
                    ) : null}
                  </button>
                  <time>{item.updatedAt}</time>
                  <span>{item.updatedBy}</span>
                  {canEdit ? (
                    <button
                      aria-label={`删除 ${item.path}`}
                      className="icon-btn danger-action"
                      type="button"
                      onClick={() => {
                        setSelectedPath(item.path);
                        setConfirmDelete(true);
                      }}
                    >
                      <Icon name="trash" size={13} />
                    </button>
                  ) : null}
                </div>
              ))}
              {entries.length === 0 ? (
                <div className="repository-empty">
                  这个文件夹为空，可以新建文件或通过 @AI 生成工程文档。
                </div>
              ) : null}
              {confirmDelete && selectedNode?.type === "directory" ? (
                <div className="repository-confirm" role="alert">
                  <span>
                    确认删除文件夹 {selectedNode.path} 及其全部子路径？
                  </span>
                  <button
                    className="btn btn-danger btn-sm"
                    disabled={busy}
                    type="button"
                    onClick={() => void remove()}
                  >
                    确认删除
                  </button>
                </div>
              ) : null}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
