"use client";

import type { AppState, TeamDetail, TeamMember } from "./ideaops-types";

import * as React from "react";

import { Modal } from "./ideaops-project-detail";
import {
  Avatar,
  EmptyState,
  Icon,
  PageHeader,
  Panel,
  StageBadge,
} from "./ideaops-ui";

import { api } from "@/lib/api";

export function TeamCenter({
  state,
  onRefresh,
  onToast,
}: {
  state: AppState;
  onRefresh: () => Promise<void>;
  onToast: (message: string, tone?: "success" | "error" | "info") => void;
}) {
  const [selectedID, setSelectedID] = React.useState(state.teams[0]?.id ?? "");
  const [detail, setDetail] = React.useState<TeamDetail | null>(null);
  const [tab, setTab] = React.useState<"overview" | "members" | "settings">(
    "overview",
  );
  const [createOpen, setCreateOpen] = React.useState(false);
  const [name, setName] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [memberEmail, setMemberEmail] = React.useState("");
  const [memberRole, setMemberRole] = React.useState<"member" | "owner">(
    "member",
  );
  const [removeTarget, setRemoveTarget] = React.useState<TeamMember | null>(
    null,
  );
  const [deleteOpen, setDeleteOpen] = React.useState(false);
  const [busy, setBusy] = React.useState("");
  const [formName, setFormName] = React.useState("");
  const [formDescription, setFormDescription] = React.useState("");
  const [webhookURL, setWebhookURL] = React.useState("");
  const [appURL, setAppURL] = React.useState("");
  const [webhookEnabled, setWebhookEnabled] = React.useState(false);
  const [webhookEvents, setWebhookEvents] = React.useState<string[]>([]);
  const [documentInterval, setDocumentInterval] = React.useState("");
  const createNameRef = React.useRef<HTMLInputElement>(null);

  const loadTeam = React.useCallback(async () => {
    if (!selectedID) {
      setDetail(null);

      return;
    }
    try {
      setDetail(await api.getTeam(selectedID));
    } catch (error) {
      onToast(error instanceof Error ? error.message : "团队加载失败", "error");
    }
  }, [onToast, selectedID]);

  React.useEffect(() => {
    if (selectedID && !state.teams.some((team) => team.id === selectedID)) {
      setSelectedID(state.teams[0]?.id ?? "");
    } else if (!selectedID && state.teams.length > 0) {
      setSelectedID(state.teams[0].id);
    }
  }, [selectedID, state.teams]);

  React.useEffect(() => {
    void loadTeam();
  }, [loadTeam]);

  React.useEffect(() => {
    const params = new URLSearchParams(window.location.search);

    if (params.get("create") === "1") setCreateOpen(true);
    const requested = params.get("team");

    if (requested && state.teams.some((team) => team.id === requested))
      setSelectedID(requested);
  }, []);

  React.useEffect(() => {
    if (createOpen) createNameRef.current?.focus();
  }, [createOpen]);

  React.useEffect(() => {
    if (!detail) return;
    setFormName(detail.name);
    setFormDescription(detail.description);
    setWebhookURL(detail.webhookUrl);
    setAppURL(detail.webhookAppUrl);
    setWebhookEnabled(detail.webhookEnabled);
    setWebhookEvents(detail.webhookEvents);
    setDocumentInterval(
      detail.documentIntervalMinutes
        ? String(detail.documentIntervalMinutes)
        : "",
    );
  }, [detail]);

  const run = async (key: string, task: () => Promise<void>) => {
    setBusy(key);
    try {
      await task();
    } catch (error) {
      onToast(error instanceof Error ? error.message : "操作失败", "error");
    } finally {
      setBusy("");
    }
  };

  const createTeam = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void run("create", async () => {
      const team = await api.createTeam(name, description);

      await onRefresh();
      setSelectedID(team.id);
      setCreateOpen(false);
      setName("");
      setDescription("");
      onToast("团队已创建，你是团队负责人");
    });
  };

  const addMember = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void run("member", async () => {
      await api.addTeamMember(selectedID, memberEmail, memberRole);
      setMemberEmail("");
      await loadTeam();
      await onRefresh();
      onToast("成员已加入团队");
    });
  };

  const saveSettings = () =>
    run("settings", async () => {
      await api.updateTeam(selectedID, {
        name: formName,
        description: formDescription,
        webhookUrl: webhookURL,
        webhookAppUrl: appURL,
        webhookEnabled,
        webhookEvents,
        documentIntervalMinutes: documentInterval.trim()
          ? Number(documentInterval)
          : null,
      });
      await loadTeam();
      await onRefresh();
      onToast("团队资料与 Webhook 已保存");
    });

  const canManage = detail?.role === "owner" || detail?.role === "admin";
  const eventOptions = [
    ["new_idea", "新建项目"],
    ["status_change", "全部状态变更"],
    ["comment_create", "新评论"],
    ["ai_analysis", "智能分析完成"],
    ["ai_score", "AI 评分变更"],
    ["ai_reply", "AI 评论回复"],
    ["document_update", "文档版本更新"],
    ["design_update", "设计文档更新"],
    ["project_graduate", "转入正式开发"],
    ["project_delete", "项目删除"],
    ["repo_update", "项目文件变更"],
  ];

  return (
    <div className="screen team-center">
      <PageHeader
        actions={
          <button
            className="btn btn-primary"
            type="button"
            onClick={() => setCreateOpen(true)}
          >
            <Icon name="plus" size={16} />
            创建团队
          </button>
        }
        description="团队是项目、成员、通知与 Webhook 的独立边界。你可以创建或加入多个团队。"
        eyebrow="协作空间"
        title="我的团队"
      />
      {state.teams.length === 0 ? (
        <Panel icon="users" title="从团队开始协作">
          <EmptyState
            action={
              <button
                className="btn btn-primary"
                type="button"
                onClick={() => setCreateOpen(true)}
              >
                <Icon name="plus" size={15} />
                创建第一个团队
              </button>
            }
            description="你目前属于游客分组，看不到任何团队项目。创建团队后即可邀请已注册用户，或等待管理员分配。"
            icon="users"
            title="还没有团队空间"
          />
        </Panel>
      ) : (
        <div className="team-workspace">
          <aside className="team-list-panel">
            <div className="team-list-head">
              <strong>团队空间</strong>
              <span>{state.teams.length}</span>
            </div>
            <div className="team-list">
              {state.teams.map((team) => (
                <button
                  key={team.id}
                  className={
                    team.id === selectedID
                      ? "team-list-item active"
                      : "team-list-item"
                  }
                  type="button"
                  onClick={() => {
                    setSelectedID(team.id);
                    setTab("overview");
                  }}
                >
                  <span className="team-avatar">{team.name.slice(0, 1)}</span>
                  <span>
                    <strong>{team.name}</strong>
                    <small>
                      {team.memberCount} 位成员 · {team.projectCount} 个项目
                    </small>
                  </span>
                  <Icon name="chevron" size={14} />
                </button>
              ))}
            </div>
            <button
              className="team-create-link"
              type="button"
              onClick={() => setCreateOpen(true)}
            >
              <Icon name="plus" size={14} />
              再创建一个团队
            </button>
          </aside>
          <div className="team-detail-panel">
            {detail ? (
              <>
                <header className="team-detail-head">
                  <div>
                    <div className="team-title-row">
                      <span className="team-avatar team-avatar-lg">
                        {detail.name.slice(0, 1)}
                      </span>
                      <div>
                        <h2>{detail.name}</h2>
                        <span>
                          {detail.role === "owner"
                            ? "团队负责人"
                            : detail.role === "admin"
                              ? "全局管理员视图"
                              : "团队成员"}
                        </span>
                      </div>
                    </div>
                    <p>{detail.description || "还没有团队描述。"}</p>
                  </div>
                  <button
                    className="btn btn-primary btn-sm"
                    type="button"
                    onClick={() => {
                      window.location.href = `/projects/new?team=${encodeURIComponent(detail.id)}`;
                    }}
                  >
                    <Icon name="plus" size={15} />
                    新建项目
                  </button>
                </header>
                <div aria-label="团队详情" className="team-tabs" role="tablist">
                  <button
                    aria-selected={tab === "overview"}
                    className={tab === "overview" ? "active" : ""}
                    role="tab"
                    type="button"
                    onClick={() => setTab("overview")}
                  >
                    项目总览 <b>{detail.projects.length}</b>
                  </button>
                  <button
                    aria-selected={tab === "members"}
                    className={tab === "members" ? "active" : ""}
                    role="tab"
                    type="button"
                    onClick={() => setTab("members")}
                  >
                    成员 <b>{detail.members.length}</b>
                  </button>
                  {canManage ? (
                    <button
                      aria-selected={tab === "settings"}
                      className={tab === "settings" ? "active" : ""}
                      role="tab"
                      type="button"
                      onClick={() => setTab("settings")}
                    >
                      团队设置
                    </button>
                  ) : null}
                </div>
                <div className="team-detail-body">
                  {tab === "overview" ? (
                    <>
                      <div className="team-stat-grid">
                        <div>
                          <span>项目</span>
                          <strong>{detail.projects.length}</strong>
                          <small>仅当前团队</small>
                        </div>
                        <div>
                          <span>成员</span>
                          <strong>{detail.members.length}</strong>
                          <small>
                            {
                              detail.members.filter(
                                (member) => member.teamRole === "owner",
                              ).length
                            }{" "}
                            位负责人
                          </small>
                        </div>
                        <div>
                          <span>进行中</span>
                          <strong>
                            {
                              detail.projects.filter(
                                (project) =>
                                  project.status === "doing" ||
                                  project.status === "analysis",
                              ).length
                            }
                          </strong>
                          <small>分析与开发</small>
                        </div>
                      </div>
                      {detail.projects.length === 0 ? (
                        <EmptyState
                          description="创建团队第一个项目，开始沉淀讨论和文档。"
                          icon="board"
                          title="还没有项目"
                        />
                      ) : (
                        <div className="team-project-list">
                          {detail.projects.map((project) => (
                            <button
                              key={project.id}
                              className="team-project-row"
                              type="button"
                              onClick={() => {
                                window.location.href = `/project?id=${encodeURIComponent(project.id)}`;
                              }}
                            >
                              <span className="team-project-icon">
                                <Icon name="board" size={16} />
                              </span>
                              <span>
                                <strong>{project.title}</strong>
                                <small>{project.summary}</small>
                              </span>
                              <StageBadge short status={project.status} />
                              <Icon name="chevron" size={15} />
                            </button>
                          ))}
                        </div>
                      )}
                    </>
                  ) : null}
                  {tab === "members" ? (
                    <>
                      {canManage ? (
                        <form className="team-member-add" onSubmit={addMember}>
                          <div className="field">
                            <label htmlFor="team-member-email">
                              已注册用户邮箱
                            </label>
                            <input
                              required
                              id="team-member-email"
                              placeholder="member@example.com"
                              type="email"
                              value={memberEmail}
                              onChange={(event) =>
                                setMemberEmail(event.target.value)
                              }
                            />
                          </div>
                          <div className="field">
                            <label htmlFor="team-member-role">团队角色</label>
                            <select
                              id="team-member-role"
                              value={memberRole}
                              onChange={(event) =>
                                setMemberRole(
                                  event.target.value as "member" | "owner",
                                )
                              }
                            >
                              <option value="member">成员</option>
                              <option value="owner">负责人</option>
                            </select>
                          </div>
                          <button
                            className="btn btn-primary"
                            disabled={busy === "member"}
                            type="submit"
                          >
                            <Icon name="plus" size={15} />
                            添加成员
                          </button>
                        </form>
                      ) : (
                        <p className="team-readonly-hint">
                          只有团队负责人可以调整成员。
                        </p>
                      )}
                      <div className="team-member-list">
                        {detail.members.map((member) => (
                          <div key={member.id} className="team-member-row">
                            <Avatar
                              initials={member.initials}
                              name={member.name}
                            />
                            <div>
                              <strong>{member.name}</strong>
                              <small>{member.email}</small>
                            </div>
                            <span className={`role-badge ${member.teamRole}`}>
                              {member.teamRole === "owner" ? "负责人" : "成员"}
                            </span>
                            <small>{member.active ? "正常" : "已禁用"}</small>
                            {canManage ? (
                              <button
                                aria-label={`移除 ${member.name}`}
                                className="icon-btn danger-action"
                                type="button"
                                onClick={() => setRemoveTarget(member)}
                              >
                                <Icon name="close" size={14} />
                              </button>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    </>
                  ) : null}
                  {tab === "settings" && canManage ? (
                    <div className="team-settings-form">
                      <section>
                        <div className="team-settings-heading">
                          <Icon name="settings" size={17} />
                          <div>
                            <h3>团队资料</h3>
                            <p>仅影响当前团队，不会修改其他团队。</p>
                          </div>
                        </div>
                        <div className="form-grid two">
                          <div className="field">
                            <label htmlFor="team-name">团队名称</label>
                            <input
                              id="team-name"
                              maxLength={60}
                              value={formName}
                              onChange={(event) =>
                                setFormName(event.target.value)
                              }
                            />
                          </div>
                          <div className="field span-2">
                            <label htmlFor="team-description">团队描述</label>
                            <textarea
                              id="team-description"
                              maxLength={300}
                              rows={3}
                              value={formDescription}
                              onChange={(event) =>
                                setFormDescription(event.target.value)
                              }
                            />
                          </div>
                          <div className="field span-2">
                            <label htmlFor="team-document-interval">
                              团队自动文档 Cron 间隔（分钟）
                            </label>
                            <input
                              id="team-document-interval"
                              max="43200"
                              min="1"
                              placeholder="留空继承系统统一设置"
                              type="number"
                              value={documentInterval}
                              onChange={(event) =>
                                setDocumentInterval(event.target.value)
                              }
                            />
                            <small>
                              团队内项目默认使用该间隔；项目可在自己的设置中覆盖。
                            </small>
                          </div>
                        </div>
                      </section>
                      <section>
                        <div className="team-settings-heading">
                          <Icon name="message" size={17} />
                          <div>
                            <h3>团队 Webhook</h3>
                            <p>
                              只推送当前团队的项目事件。留空时使用工作区默认地址。
                            </p>
                          </div>
                        </div>
                        <label className="team-webhook-toggle">
                          <input
                            checked={webhookEnabled}
                            type="checkbox"
                            onChange={(event) =>
                              setWebhookEnabled(event.target.checked)
                            }
                          />
                          启用当前团队推送
                        </label>
                        <div className="form-grid two">
                          <div className="field span-2">
                            <label htmlFor="team-webhook-url">
                              Webhook 地址
                            </label>
                            <input
                              id="team-webhook-url"
                              inputMode="url"
                              placeholder="https://qyapi.weixin.qq.com/..."
                              value={webhookURL}
                              onChange={(event) =>
                                setWebhookURL(event.target.value)
                              }
                            />
                          </div>
                          <div className="field span-2">
                            <label htmlFor="team-app-url">工作区访问地址</label>
                            <input
                              id="team-app-url"
                              inputMode="url"
                              placeholder="https://ideaops.example.com"
                              value={appURL}
                              onChange={(event) =>
                                setAppURL(event.target.value)
                              }
                            />
                            <small>用于 Markdown 卡片中的项目详情链接。</small>
                          </div>
                        </div>
                        <fieldset className="event-options">
                          <legend>推送事件</legend>
                          {eventOptions.map(([id, label]) => (
                            <label key={id} className="check-option">
                              <input
                                checked={webhookEvents.includes(id)}
                                type="checkbox"
                                onChange={() =>
                                  setWebhookEvents((current) =>
                                    current.includes(id)
                                      ? current.filter((item) => item !== id)
                                      : [...current, id],
                                  )
                                }
                              />
                              <span className="check-mark">
                                <Icon name="check" size={12} />
                              </span>
                              <span>
                                <strong>{label}</strong>
                              </span>
                            </label>
                          ))}
                        </fieldset>
                        <div className="form-actions">
                          <button
                            className="btn btn-outline"
                            disabled={Boolean(busy)}
                            type="button"
                            onClick={() =>
                              void run("test", async () => {
                                await api.testTeamWebhook(selectedID);
                                onToast("团队测试消息已发送");
                              })
                            }
                          >
                            <Icon name="send" size={14} />
                            {busy === "test" ? "发送中…" : "测试团队推送"}
                          </button>
                        </div>
                      </section>
                      <div className="team-settings-actions">
                        <button
                          className="btn btn-primary"
                          disabled={Boolean(busy) || !formName.trim()}
                          type="button"
                          onClick={() => void saveSettings()}
                        >
                          <Icon name="check" size={15} />
                          {busy === "settings" ? "保存中…" : "保存团队设置"}
                        </button>
                      </div>
                      <section className="team-danger-zone">
                        <div>
                          <strong>删除团队</strong>
                          <p>
                            同时删除当前团队的项目、评论、文档和任务，其他团队不受影响。
                          </p>
                        </div>
                        <button
                          className="btn btn-ghost danger-action"
                          type="button"
                          onClick={() => setDeleteOpen(true)}
                        >
                          <Icon name="trash" size={15} />
                          删除团队
                        </button>
                      </section>
                    </div>
                  ) : null}
                </div>
              </>
            ) : (
              <EmptyState
                description="从左侧选择一个团队。"
                icon="users"
                title="选择团队"
              />
            )}
          </div>
        </div>
      )}

      {createOpen ? (
        <Modal className="modal" onClose={() => setCreateOpen(false)}>
          <form className="modal-form" onSubmit={createTeam}>
            <div className="modal-head">
              <div>
                <span className="section-kicker">
                  <Icon name="users" size={14} />
                  新的协作空间
                </span>
                <h2>创建团队</h2>
                <p>你将成为负责人，可继续创建其他团队。</p>
              </div>
              <button
                aria-label="关闭"
                className="icon-btn"
                type="button"
                onClick={() => setCreateOpen(false)}
              >
                <Icon name="close" />
              </button>
            </div>
            <label className="field">
              <span>团队名称</span>
              <input
                ref={createNameRef}
                required
                maxLength={60}
                placeholder="例如：实验室产品研发"
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </label>
            <label className="field">
              <span>团队描述</span>
              <textarea
                maxLength={300}
                placeholder="团队正在解决的问题、方向或工作范围…"
                rows={4}
                value={description}
                onChange={(event) => setDescription(event.target.value)}
              />
            </label>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                type="button"
                onClick={() => setCreateOpen(false)}
              >
                取消
              </button>
              <button
                className="btn btn-primary"
                disabled={busy === "create" || !name.trim()}
                type="submit"
              >
                <Icon name="plus" size={15} />
                {busy === "create" ? "创建中…" : "创建团队"}
              </button>
            </div>
          </form>
        </Modal>
      ) : null}
      {removeTarget ? (
        <Modal className="modal" onClose={() => setRemoveTarget(null)}>
          <div className="modal-form">
            <div className="modal-head">
              <div>
                <h2>移除 {removeTarget.name}？</h2>
                <p>只会退出当前团队，不会删除账号或影响其他团队。</p>
              </div>
            </div>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                type="button"
                onClick={() => setRemoveTarget(null)}
              >
                取消
              </button>
              <button
                className="btn btn-danger"
                type="button"
                onClick={() =>
                  void run("remove", async () => {
                    await api.removeTeamMember(selectedID, removeTarget.id);
                    setRemoveTarget(null);
                    await loadTeam();
                    await onRefresh();
                    onToast("成员已移出当前团队");
                  })
                }
              >
                确认移除
              </button>
            </div>
          </div>
        </Modal>
      ) : null}
      {deleteOpen && detail ? (
        <Modal className="modal" onClose={() => setDeleteOpen(false)}>
          <div className="modal-form">
            <div className="modal-head">
              <div>
                <span className="section-kicker">危险操作</span>
                <h2>删除「{detail.name}」？</h2>
                <p>
                  {detail.projects.length}{" "}
                  个项目及其讨论、文档和任务将被永久删除。
                </p>
              </div>
            </div>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                type="button"
                onClick={() => setDeleteOpen(false)}
              >
                取消
              </button>
              <button
                className="btn btn-danger"
                type="button"
                onClick={() =>
                  void run("delete", async () => {
                    await api.deleteTeam(selectedID);
                    setDeleteOpen(false);
                    setDetail(null);
                    await onRefresh();
                    onToast("团队及关联数据已删除");
                  })
                }
              >
                确认删除团队
              </button>
            </div>
          </div>
        </Modal>
      ) : null}
    </div>
  );
}
