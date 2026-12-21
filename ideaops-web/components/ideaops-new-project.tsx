"use client";

import type { AppState, TeamDetail } from "./ideaops-types";

import * as React from "react";

import { ThemeToggle } from "./ideaops-shell";
import { Avatar, BrandMark, Icon, LoadingScreen } from "./ideaops-ui";
import { MarkdownComposer } from "./markdown-composer";

import { APIError, api } from "@/lib/api";
import { clearSession, getSession } from "@/lib/session";

export function NewProjectPage() {
  const [state, setState] = React.useState<AppState | null>(null);
  const [team, setTeam] = React.useState<TeamDetail | null>(null);
  const [teamID, setTeamID] = React.useState("");
  const [title, setTitle] = React.useState("");
  const [summary, setSummary] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [tags, setTags] = React.useState("");
  const [members, setMembers] = React.useState<string[]>([]);
  const [phase, setPhase] = React.useState<"design" | "development">("design");
  const [loading, setLoading] = React.useState(true);
  const [submitting, setSubmitting] = React.useState(false);
  const [error, setError] = React.useState("");
  const titleInputRef = React.useRef<HTMLInputElement>(null);

  const leave = React.useCallback(() => {
    clearSession();
    window.location.href = "/login";
  }, []);

  React.useEffect(() => {
    if (!getSession()) {
      leave();

      return;
    }
    api
      .bootstrap()
      .then((snapshot) => {
        setState(snapshot);
        const requested = new URLSearchParams(window.location.search).get(
          "team",
        );
        const initialTeam =
          snapshot.teams.find((item) => item.id === requested) ??
          snapshot.teams[0];

        if (initialTeam) setTeamID(initialTeam.id);
      })
      .catch((loadError) => {
        if (loadError instanceof APIError && loadError.status === 401) leave();
        else
          setError(loadError instanceof Error ? loadError.message : "加载失败");
      })
      .finally(() => setLoading(false));
  }, [leave]);

  React.useEffect(() => {
    if (!loading && state && state.teams.length > 0)
      titleInputRef.current?.focus();
  }, [loading, state]);

  React.useEffect(() => {
    if (!teamID) {
      setTeam(null);

      return;
    }
    setMembers([]);
    api
      .getTeam(teamID)
      .then(setTeam)
      .catch((loadError) => {
        setError(
          loadError instanceof Error ? loadError.message : "团队加载失败",
        );
      });
  }, [teamID]);

  const toggleMember = (name: string) => {
    setMembers((current) =>
      current.includes(name)
        ? current.filter((item) => item !== name)
        : [...current, name],
    );
  };

  const submit = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!teamID || !title.trim() || !summary.trim()) {
      setError("请选择团队，并填写标题与简短陈述");

      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const created = await api.createProject({
        teamId: teamID,
        title: title.trim(),
        summary: summary.trim(),
        description: description.trim(),
        tags: tags
          .split(",")
          .map((tag) => tag.trim())
          .filter(Boolean),
        members,
        phase,
      });

      window.location.href = `/project?id=${encodeURIComponent(created.id)}`;
    } catch (submitError) {
      if (submitError instanceof APIError && submitError.status === 401) {
        leave();

        return;
      }
      setError(
        submitError instanceof Error ? submitError.message : "项目创建失败",
      );
      setSubmitting(false);
    }
  };

  if (loading) return <LoadingScreen label="正在准备项目编辑器…" />;
  if (!state) {
    return (
      <main className="app-loading">
        <BrandMark size="lg" />
        <span>{error || "无法加载工作区"}</span>
        <button
          className="btn btn-primary"
          type="button"
          onClick={() => {
            window.location.href = "/";
          }}
        >
          返回工作台
        </button>
      </main>
    );
  }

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
            <strong>{state.workspace.name}</strong>
          </button>
          <button
            className="btn btn-ghost btn-sm"
            type="button"
            onClick={() => {
              window.location.href = "/board";
            }}
          >
            <Icon name="close" size={15} />
            取消创建
          </button>
          <div className="issue-account">
            <ThemeToggle />
            <Avatar
              initials={state.currentUser.initials}
              name={state.currentUser.name}
            />
          </div>
        </div>
      </header>
      <main className="article-create-container">
        <div className="article-create-heading">
          <span className="eyebrow">NEW PROJECT · 新项目</span>
          <h1>把想法写成可执行的项目。</h1>
          <p>
            可以先只写一句话，也可以用 Markdown
            完整描述问题、用户、流程和技术设想。
          </p>
        </div>
        {state.teams.length === 0 ? (
          <section className="article-no-team">
            <span className="empty-icon">
              <Icon name="users" size={24} />
            </span>
            <h2>先创建一个团队</h2>
            <p>项目必须属于团队。你可以创建多个团队，也可以等待管理员分配。</p>
            <button
              className="btn btn-primary"
              type="button"
              onClick={() => {
                window.location.href = "/teams?create=1";
              }}
            >
              <Icon name="plus" size={15} />
              创建我的团队
            </button>
          </section>
        ) : (
          <form className="article-create-form" onSubmit={submit}>
            <div className="article-write-main">
              <label className="article-title-field">
                <span>项目标题</span>
                <input
                  ref={titleInputRef}
                  className="article-title-input"
                  maxLength={100}
                  placeholder="记录一个值得推进的想法…"
                  value={title}
                  onChange={(event) => setTitle(event.target.value)}
                />
              </label>
              <div className="article-editor-field">
                <span>项目正文</span>
                <MarkdownComposer
                  defaultMode="split"
                  label="项目正文"
                  placeholder={
                    "# 我想解决什么问题？\n\n用简单陈述开始，或补充用户、流程、风险和验收标准…"
                  }
                  rows={20}
                  value={description}
                  onChange={setDescription}
                />
                <small>
                  不会自动请求 AI。只有正文明确包含 @AI
                  且自动分析开启时，创建后才会运行分析。
                </small>
              </div>
            </div>
            <aside className="article-create-aside">
              <section>
                <label htmlFor="project-team">所属团队</label>
                <select
                  required
                  id="project-team"
                  value={teamID}
                  onChange={(event) => setTeamID(event.target.value)}
                >
                  {state.teams.map((item) => (
                    <option key={item.id} value={item.id}>
                      {item.name}
                    </option>
                  ))}
                </select>
                <small>项目、通知和 Webhook 仅属于所选团队。</small>
              </section>
              <section>
                <label htmlFor="project-summary">简单陈述</label>
                <textarea
                  required
                  id="project-summary"
                  maxLength={500}
                  placeholder="用一两句话说明要解决的问题…"
                  rows={4}
                  value={summary}
                  onChange={(event) => setSummary(event.target.value)}
                />
              </section>
              <section>
                <label htmlFor="project-phase">项目阶段</label>
                <select
                  id="project-phase"
                  value={phase}
                  onChange={(event) =>
                    setPhase(event.target.value as "design" | "development")
                  }
                >
                  <option value="design">设计阶段（先评审设计文档）</option>
                  <option value="development">正式项目（跳过设计流程）</option>
                </select>
                <small>
                  设计阶段产出独立的设计文档，定稿后一键转入正式开发。
                </small>
              </section>
              <section>
                <label htmlFor="project-tags">标签</label>
                <input
                  id="project-tags"
                  placeholder="AI, 效率, 内部工具"
                  value={tags}
                  onChange={(event) => setTags(event.target.value)}
                />
                <small>使用逗号分隔，可留空。</small>
              </section>
              {team && team.members.length > 1 ? (
                <section>
                  <span className="article-aside-label">项目成员</span>
                  <div className="article-member-list">
                    {team.members.map((member) => (
                      <label key={member.id}>
                        <input
                          checked={members.includes(member.name)}
                          type="checkbox"
                          onChange={() => toggleMember(member.name)}
                        />
                        <Avatar
                          initials={member.initials}
                          name={member.name}
                          size="sm"
                        />
                        <span>{member.name}</span>
                      </label>
                    ))}
                  </div>
                </section>
              ) : null}
              {error ? (
                <p className="field-error" role="alert">
                  <Icon name="alert" size={14} />
                  {error}
                </p>
              ) : null}
              <section className="article-publish-section">
                <button
                  className="btn btn-primary"
                  disabled={
                    submitting || !teamID || !title.trim() || !summary.trim()
                  }
                  type="submit"
                >
                  <Icon name="arrow" size={16} />
                  {submitting ? "正在创建…" : "创建并打开项目"}
                </button>
                <small>
                  创建后进入 Issue 风格项目页，可继续讨论或手动运行 AI。
                </small>
              </section>
            </aside>
          </form>
        )}
      </main>
    </div>
  );
}
