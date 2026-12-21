"use client";

import type {
  Approval,
  Delivery,
  DeliveryBoard,
  Project,
  Requirement,
  RequirementVersion,
} from "./ideaops-types";

import * as React from "react";

import { PIPELINE_STAGES } from "./ideaops-data";
import { Modal } from "./ideaops-project-detail";
import { Icon } from "./ideaops-ui";
import { MarkdownView } from "./markdown-view";

import { api } from "@/lib/api";
import { diffLines } from "@/lib/diff";

type Tab =
  | "requirements"
  | "tasks"
  | "milestones"
  | "tests"
  | "deliveries"
  | "changes"
  | "approvals";

const TABS: { id: Tab; label: string }[] = [
  { id: "requirements", label: "需求" },
  { id: "tasks", label: "任务" },
  { id: "milestones", label: "里程碑" },
  { id: "tests", label: "测试" },
  { id: "deliveries", label: "交付" },
  { id: "changes", label: "变更" },
  { id: "approvals", label: "审批" },
];

const REQUIREMENT_STATUS: Record<string, { label: string; className: string }> =
  {
    draft: { label: "待确认", className: "status-draft" },
    confirmed: { label: "已确认", className: "status-confirmed" },
  };

const CASE_STATUS: Record<string, { label: string; className: string }> = {
  untested: { label: "未测试", className: "status-draft" },
  pass: { label: "通过", className: "status-confirmed" },
  fail: { label: "失败", className: "status-rejected" },
  fixed: { label: "已修复", className: "status-fixed" },
};

// 优先级等级：P0 致命 · P1 严重 · P2 中等 · P3/P4 较低
const PRIORITY_OPTIONS = [
  { value: "P0", label: "P0 致命 · 立即处理" },
  { value: "P1", label: "P1 严重 · 尽快处理" },
  { value: "P2", label: "P2 中等 · 按计划优先处理" },
  { value: "P3", label: "P3 较低 · 可排期" },
  { value: "P4", label: "P4 最低 · 可排期" },
];

const DELIVERY_STATUS: Record<string, { label: string; className: string }> = {
  draft: { label: "草稿", className: "status-draft" },
  delivered: { label: "待验收", className: "status-pending" },
  accepted: { label: "已通过", className: "status-confirmed" },
  rejected: { label: "已驳回", className: "status-rejected" },
};

function StatusBadge({ meta }: { meta: { label: string; className: string } }) {
  return (
    <span className={`delivery-status ${meta.className}`}>{meta.label}</span>
  );
}

export function DeliveryPanel({
  project,
  canEdit,
  aiEnabled,
  waitForJob,
  onProjectUpdate,
}: {
  project: Project;
  canEdit: boolean;
  aiEnabled: boolean;
  waitForJob: (jobId: string) => Promise<void>;
  onProjectUpdate: (project: Project) => void;
}) {
  const [board, setBoard] = React.useState<DeliveryBoard | null>(null);
  const [tab, setTab] = React.useState<Tab>("requirements");
  const [busy, setBusy] = React.useState("");
  const [notice, setNotice] = React.useState("");
  const [error, setError] = React.useState("");
  const [versionReq, setVersionReq] = React.useState<Requirement | null>(null);
  const [deliveryView, setDeliveryView] = React.useState<Delivery | null>(null);

  const reload = React.useCallback(async () => {
    setBoard(await api.deliveryBoard(project.id));
  }, [project.id]);

  React.useEffect(() => {
    void reload();
  }, [reload]);

  const run = async (key: string, task: () => Promise<void>) => {
    if (busy) return;
    setBusy(key);
    setError("");
    setNotice("");
    try {
      await task();
      await reload();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "操作失败");
    } finally {
      setBusy("");
    }
  };

  const runAI = (kind: "breakdown" | "testcases") =>
    run(`ai-${kind}`, async () => {
      const queued =
        kind === "breakdown"
          ? await api.runAIBreakdown(project.id)
          : await api.runAITestGen(project.id);

      await waitForJob(queued.jobId);
      setNotice(
        kind === "breakdown"
          ? "AI 拆解完成，结果已按审批设置处理"
          : "AI 测试用例生成完成",
      );
      setTab(kind === "breakdown" ? "approvals" : "tests");
    });

  const archive = () =>
    run("archive", async () => {
      const updated = await api.setPipelineStage(project.id, "archived");

      onProjectUpdate(updated);
      setNotice("项目已归档");
    });

  const stageIndex = Math.max(
    0,
    PIPELINE_STAGES.findIndex((item) => item.id === board?.stage),
  );

  return (
    <section className="delivery-panel">
      <div className="issue-section-head">
        <div>
          <h2>交付管理</h2>
          <p>需求基线 → 开发 → 测试证据 → 交付快照 → 客户验收的可追踪主流程</p>
        </div>
        {canEdit ? (
          <div className="panel-tools">
            <button
              className="btn btn-outline btn-sm"
              disabled={!aiEnabled || Boolean(busy)}
              type="button"
              onClick={() => void runAI("breakdown")}
            >
              <Icon name="spark" size={14} />
              {busy === "ai-breakdown" ? "拆解中…" : "AI 拆解需求"}
            </button>
            <button
              className="btn btn-outline btn-sm"
              disabled={!aiEnabled || Boolean(busy)}
              type="button"
              onClick={() => void runAI("testcases")}
            >
              <Icon name="spark" size={14} />
              {busy === "ai-testcases" ? "生成中…" : "AI 生成测试用例"}
            </button>
            {board?.stage !== "archived" ? (
              <button
                className="btn btn-ghost btn-sm"
                disabled={Boolean(busy)}
                type="button"
                onClick={() => void archive()}
              >
                <Icon name="check" size={14} />
                归档项目
              </button>
            ) : null}
          </div>
        ) : null}
      </div>

      <ol className="pipeline-stepper">
        {PIPELINE_STAGES.map((item, index) => (
          <li
            key={item.id}
            className={
              index < stageIndex
                ? "done"
                : index === stageIndex
                  ? board?.stage === "archived"
                    ? "done"
                    : "active"
                  : ""
            }
          >
            <span>{item.label}</span>
          </li>
        ))}
      </ol>

      {error ? (
        <p className="field-error" role="alert">
          <Icon name="alert" size={14} />
          {error}
        </p>
      ) : null}
      {notice ? (
        <p className="issue-notice" role="status">
          <Icon name="info" size={15} />
          {notice}
        </p>
      ) : null}
      {board && board.blockingFailures.length > 0 ? (
        <p className="delivery-blocking" role="alert">
          <Icon name="alert" size={14} />
          存在未修复的失败测试（{board.blockingFailures.join("、")}
          ），禁止生成交付包
        </p>
      ) : null}

      <div className="delivery-tabs" role="tablist">
        {TABS.map((item) => (
          <button
            key={item.id}
            aria-selected={tab === item.id}
            className={tab === item.id ? "tab active" : "tab"}
            role="tab"
            type="button"
            onClick={() => setTab(item.id)}
          >
            {item.label}
            {item.id === "approvals" && board
              ? board.approvals.filter((a) => a.status === "pending").length > 0
                ? `（${
                    board.approvals.filter((a) => a.status === "pending").length
                  }）`
                : ""
              : null}
          </button>
        ))}
      </div>

      {board && tab === "requirements" ? (
        <RequirementsTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
          setVersionReq={setVersionReq}
        />
      ) : null}
      {board && tab === "tasks" ? (
        <TasksTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
        />
      ) : null}
      {board && tab === "milestones" ? (
        <MilestonesTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
        />
      ) : null}
      {board && tab === "tests" ? (
        <TestsTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
        />
      ) : null}
      {board && tab === "deliveries" ? (
        <DeliveriesTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
          setDeliveryView={setDeliveryView}
        />
      ) : null}
      {board && tab === "changes" ? (
        <ChangesTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
        />
      ) : null}
      {board && tab === "approvals" ? (
        <ApprovalsTab
          board={board}
          busy={busy}
          canEdit={canEdit}
          projectId={project.id}
          run={run}
        />
      ) : null}

      {versionReq ? (
        <RequirementVersionsModal
          projectId={project.id}
          requirement={versionReq}
          onClose={() => setVersionReq(null)}
        />
      ) : null}
      {deliveryView ? (
        <DeliveryDetailModal
          delivery={deliveryView}
          onClose={() => setDeliveryView(null)}
        />
      ) : null}
    </section>
  );
}

type RunFn = (key: string, task: () => Promise<void>) => Promise<void>;

function RequirementsTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
  setVersionReq,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
  setVersionReq: (item: Requirement) => void;
}) {
  const [editing, setEditing] = React.useState("");
  const [draft, setDraft] = React.useState<Requirement | null>(null);

  return (
    <div className="delivery-tab">
      {canEdit ? (
        <form
          className="delivery-form"
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            const input = {
              title: String(form.get("title") ?? "").trim(),
              body: String(form.get("body") ?? "").trim(),
              acceptanceCriteria: String(
                form.get("acceptanceCriteria") ?? "",
              ).trim(),
              priority: String(form.get("priority") ?? "P1"),
            };

            if (!input.title) return;
            const formElement = event.currentTarget;
            void run("req-create", async () => {
              await api.createRequirement(projectId, input);
              formElement.reset();
            });
          }}
        >
          <input required name="title" placeholder="需求标题，例如：登录功能" />
          <select defaultValue="P2" name="priority">
            {PRIORITY_OPTIONS.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
          <textarea
            name="body"
            placeholder="需求描述与范围（Markdown）"
            rows={2}
          />
          <textarea
            name="acceptanceCriteria"
            placeholder="验收条件：可验证、可测试的标准"
            rows={2}
          />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy === "req-create"}
            type="submit"
          >
            <Icon name="plus" size={14} />
            录入需求
          </button>
        </form>
      ) : null}

      <ul className="delivery-list">
        {board.requirements.map((item) => (
          <li key={item.id}>
            {editing === item.id && draft ? (
              <form
                className="delivery-form"
                onSubmit={(event) => {
                  event.preventDefault();
                  void run(`req-edit-${item.id}`, async () => {
                    await api.updateRequirement(projectId, item.id, {
                      title: draft.title,
                      body: draft.body,
                      acceptanceCriteria: draft.acceptanceCriteria,
                      priority: draft.priority,
                      changeSummary: `修改为 v${item.version + 1}`,
                    });
                    setEditing("");
                  });
                }}
              >
                <input
                  value={draft.title}
                  onChange={(event) =>
                    setDraft({ ...draft, title: event.target.value })
                  }
                />
                <select
                  value={draft.priority}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      priority: event.target.value as Requirement["priority"],
                    })
                  }
                >
                  {PRIORITY_OPTIONS.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
                <textarea
                  rows={2}
                  value={draft.body}
                  onChange={(event) =>
                    setDraft({ ...draft, body: event.target.value })
                  }
                />
                <textarea
                  rows={2}
                  value={draft.acceptanceCriteria}
                  onChange={(event) =>
                    setDraft({
                      ...draft,
                      acceptanceCriteria: event.target.value,
                    })
                  }
                />
                <div className="comment-edit-actions">
                  <button
                    className="btn btn-ghost btn-sm"
                    type="button"
                    onClick={() => setEditing("")}
                  >
                    取消
                  </button>
                  <button
                    className="btn btn-primary btn-sm"
                    disabled={busy === `req-edit-${item.id}`}
                    type="submit"
                  >
                    保存为新版本 v{item.version + 1}
                  </button>
                </div>
              </form>
            ) : (
              <div className="delivery-row">
                <span className={`priority-badge priority-${item.priority}`}>
                  {item.priority}
                </span>
                <div className="delivery-row-main">
                  <strong>{item.title}</strong>
                  <small>
                    v{item.version} ·{" "}
                    {item.source === "ai" ? "AI 拆解" : "人工录入"} ·{" "}
                    {item.confirmedBy
                      ? `${item.confirmedBy} 于 ${item.confirmedAt} 确认`
                      : "未确认"}
                  </small>
                  {item.body ? <MarkdownView content={item.body} /> : null}
                  {item.acceptanceCriteria ? (
                    <details>
                      <summary>验收条件</summary>
                      <MarkdownView content={item.acceptanceCriteria} />
                    </details>
                  ) : null}
                </div>
                <StatusBadge meta={REQUIREMENT_STATUS[item.status]} />
                <div className="delivery-row-actions">
                  {canEdit && item.status === "draft" ? (
                    <button
                      className="btn btn-outline btn-sm"
                      disabled={Boolean(busy)}
                      type="button"
                      onClick={() =>
                        void run(`req-confirm-${item.id}`, async () => {
                          await api.confirmRequirement(projectId, item.id);
                        })
                      }
                    >
                      <Icon name="check" size={14} />
                      确认
                    </button>
                  ) : null}
                  {canEdit ? (
                    <button
                      className="btn btn-ghost btn-sm"
                      type="button"
                      onClick={() => {
                        setDraft({ ...item });
                        setEditing(item.id);
                      }}
                    >
                      修改
                    </button>
                  ) : null}
                  <button
                    className="btn btn-ghost btn-sm"
                    type="button"
                    onClick={() => setVersionReq(item)}
                  >
                    历史/Diff
                  </button>
                  {canEdit ? (
                    <button
                      className="btn btn-ghost btn-sm danger-action"
                      type="button"
                      onClick={() =>
                        void run(`req-del-${item.id}`, async () => {
                          await api.deleteRequirement(projectId, item.id);
                        })
                      }
                    >
                      删除
                    </button>
                  ) : null}
                </div>
              </div>
            )}
          </li>
        ))}
        {board.requirements.length === 0 ? (
          <li className="chart-empty">还没有需求，先录入或运行 AI 拆解。</li>
        ) : null}
      </ul>
    </div>
  );
}

function TasksTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
}) {
  return (
    <div className="delivery-tab">
      {canEdit ? (
        <form
          className="delivery-form inline"
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            const title = String(form.get("title") ?? "").trim();

            if (!title) return;
            const formElement = event.currentTarget;
            void run("task-create", async () => {
              await api.saveTask(projectId, {
                title,
                requirementId: String(form.get("requirementId") ?? ""),
                assignee: String(form.get("assignee") ?? "").trim(),
              });
              formElement.reset();
            });
          }}
        >
          <input required name="title" placeholder="任务描述" />
          <select defaultValue="" name="requirementId">
            <option value="">不关联需求</option>
            {board.requirements.map((item) => (
              <option key={item.id} value={item.id}>
                {item.title}
              </option>
            ))}
          </select>
          <input name="assignee" placeholder="负责人（可选）" />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy === "task-create"}
            type="submit"
          >
            <Icon name="plus" size={14} />
            添加任务
          </button>
        </form>
      ) : null}
      <ul className="delivery-list">
        {board.tasks.map((item) => {
          const requirement = board.requirements.find(
            (req) => req.id === item.requirementId,
          );

          return (
            <li key={item.id} className="delivery-row">
              <div className="delivery-row-main">
                <strong>{item.title}</strong>
                <small>
                  {requirement ? `关联需求：${requirement.title} · ` : ""}
                  {item.assignee ? `负责人：${item.assignee}` : "未指派"}
                </small>
              </div>
              {canEdit ? (
                <select
                  aria-label="任务状态"
                  value={item.status}
                  onChange={(event) =>
                    void run(`task-${item.id}`, async () => {
                      await api.saveTask(
                        projectId,
                        {
                          title: item.title,
                          status: event.target.value as never,
                        },
                        item.id,
                      );
                    })
                  }
                >
                  <option value="todo">待办</option>
                  <option value="doing">进行中</option>
                  <option value="done">已完成</option>
                </select>
              ) : (
                <StatusBadge
                  meta={{
                    label:
                      item.status === "done"
                        ? "已完成"
                        : item.status === "doing"
                          ? "进行中"
                          : "待办",
                    className:
                      item.status === "done"
                        ? "status-confirmed"
                        : "status-draft",
                  }}
                />
              )}
              {canEdit ? (
                <button
                  className="btn btn-ghost btn-sm danger-action"
                  type="button"
                  onClick={() =>
                    void run(`task-del-${item.id}`, async () => {
                      await api.deleteTask(projectId, item.id);
                    })
                  }
                >
                  删除
                </button>
              ) : null}
            </li>
          );
        })}
        {board.tasks.length === 0 ? (
          <li className="chart-empty">还没有任务。</li>
        ) : null}
      </ul>
    </div>
  );
}

function MilestonesTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
}) {
  return (
    <div className="delivery-tab">
      {canEdit ? (
        <form
          className="delivery-form inline"
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            const title = String(form.get("title") ?? "").trim();

            if (!title) return;
            const formElement = event.currentTarget;
            void run("ms-create", async () => {
              await api.saveMilestone(projectId, {
                title,
                dueDate: String(form.get("dueDate") ?? ""),
                description: String(form.get("description") ?? "").trim(),
              });
              formElement.reset();
            });
          }}
        >
          <input required name="title" placeholder="阶段名称，例如：首版交付" />
          <input name="dueDate" type="date" />
          <input name="description" placeholder="说明（可选）" />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy === "ms-create"}
            type="submit"
          >
            <Icon name="plus" size={14} />
            添加里程碑
          </button>
        </form>
      ) : null}
      <ul className="delivery-list">
        {board.milestones.map((item) => (
          <li key={item.id} className="delivery-row">
            <div className="delivery-row-main">
              <strong>{item.title}</strong>
              <small>
                {item.dueDate ? `截止：${item.dueDate} · ` : ""}
                {item.description}
              </small>
            </div>
            {item.done ? (
              <StatusBadge
                meta={{ label: "已完成", className: "status-confirmed" }}
              />
            ) : item.overdue ? (
              <StatusBadge
                meta={{ label: "已逾期", className: "status-rejected" }}
              />
            ) : (
              <StatusBadge
                meta={{ label: "进行中", className: "status-draft" }}
              />
            )}
            {canEdit ? (
              <label className="milestone-toggle">
                <input
                  checked={item.done}
                  type="checkbox"
                  onChange={(event) =>
                    void run(`ms-${item.id}`, async () => {
                      await api.saveMilestone(
                        projectId,
                        { title: item.title, done: event.target.checked },
                        item.id,
                      );
                    })
                  }
                />
                完成
              </label>
            ) : null}
          </li>
        ))}
        {board.milestones.length === 0 ? (
          <li className="chart-empty">还没有里程碑。</li>
        ) : null}
      </ul>
    </div>
  );
}

function TestsTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
}) {
  const [resultCase, setResultCase] = React.useState("");
  const [historyCase, setHistoryCase] = React.useState("");

  return (
    <div className="delivery-tab">
      {canEdit ? (
        <form
          className="delivery-form"
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            const title = String(form.get("title") ?? "").trim();

            if (!title) return;
            const formElement = event.currentTarget;
            void run("tc-create", async () => {
              await api.createTestCase(projectId, {
                title,
                requirementId: String(form.get("requirementId") ?? ""),
                steps: String(form.get("steps") ?? "").trim(),
                expected: String(form.get("expected") ?? "").trim(),
              });
              formElement.reset();
            });
          }}
        >
          <input required name="title" placeholder="用例标题" />
          <select defaultValue="" name="requirementId">
            <option value="">不关联需求</option>
            {board.requirements.map((item) => (
              <option key={item.id} value={item.id}>
                {item.title}
              </option>
            ))}
          </select>
          <textarea name="steps" placeholder="前置条件与操作步骤" rows={2} />
          <textarea name="expected" placeholder="预期结果" rows={2} />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy === "tc-create"}
            type="submit"
          >
            <Icon name="plus" size={14} />
            添加用例
          </button>
        </form>
      ) : null}
      <ul className="delivery-list">
        {board.testCases.map((item) => (
          <li key={item.id}>
            <div className="delivery-row">
              <div className="delivery-row-main">
                <strong>{item.title}</strong>
                <small>
                  {item.source === "ai" ? "AI 生成 · " : ""}
                  {item.steps ? `步骤：${item.steps} · ` : ""}
                  预期：{item.expected}
                </small>
              </div>
              <StatusBadge meta={CASE_STATUS[item.status]} />
              {canEdit ? (
                <div className="delivery-row-actions">
                  <button
                    className="btn btn-outline btn-sm"
                    type="button"
                    onClick={() =>
                      setResultCase(resultCase === item.id ? "" : item.id)
                    }
                  >
                    记录结果
                  </button>
                  {item.status === "fail" ? (
                    <button
                      className="btn btn-outline btn-sm"
                      disabled={Boolean(busy)}
                      type="button"
                      onClick={() =>
                        void run(`fix-${item.id}`, async () => {
                          await api.fixTestCase(projectId, item.id);
                        })
                      }
                    >
                      登记修复
                    </button>
                  ) : null}
                  <button
                    className="btn btn-ghost btn-sm"
                    type="button"
                    onClick={() =>
                      setHistoryCase(historyCase === item.id ? "" : item.id)
                    }
                  >
                    证据
                  </button>
                  <button
                    className="btn btn-ghost btn-sm danger-action"
                    type="button"
                    onClick={() =>
                      void run(`tc-del-${item.id}`, async () => {
                        await api.deleteTestCase(projectId, item.id);
                      })
                    }
                  >
                    删除
                  </button>
                </div>
              ) : null}
            </div>
            {resultCase === item.id ? (
              <TestResultForm
                busy={busy}
                onCancel={() => setResultCase("")}
                onSubmit={(input) =>
                  run(`result-${item.id}`, async () => {
                    await api.recordTestResult(projectId, item.id, input);
                    setResultCase("");
                  })
                }
              />
            ) : null}
            {historyCase === item.id ? (
              <TestHistory caseId={item.id} projectId={projectId} />
            ) : null}
          </li>
        ))}
        {board.testCases.length === 0 ? (
          <li className="chart-empty">
            还没有测试用例，可手动添加或让 AI 生成。
          </li>
        ) : null}
      </ul>
    </div>
  );
}

function TestResultForm({
  busy,
  onSubmit,
  onCancel,
}: {
  busy: string;
  onSubmit: (input: {
    outcome: "pass" | "fail";
    note: string;
    log: string;
    screenshotUrl: string;
  }) => Promise<void>;
  onCancel: () => void;
}) {
  const [outcome, setOutcome] = React.useState<"pass" | "fail">("pass");
  const [screenshotUrl, setScreenshotUrl] = React.useState("");

  return (
    <form
      className="delivery-form"
      onSubmit={(event) => {
        event.preventDefault();
        const form = new FormData(event.currentTarget);

        void onSubmit({
          outcome,
          note: String(form.get("note") ?? "").trim(),
          log: String(form.get("log") ?? "").trim(),
          screenshotUrl,
        });
      }}
    >
      <div className="result-outcome">
        <label>
          <input
            checked={outcome === "pass"}
            type="radio"
            onChange={() => setOutcome("pass")}
          />
          通过
        </label>
        <label>
          <input
            checked={outcome === "fail"}
            type="radio"
            onChange={() => setOutcome("fail")}
          />
          失败
        </label>
        <input
          accept="image/*"
          type="file"
          onChange={(event) => {
            const file = event.target.files?.[0];

            if (!file) return;
            void api.upload(file).then((uploaded) => {
              setScreenshotUrl(uploaded.url);
            });
          }}
        />
        {screenshotUrl ? <small>已附截图 {screenshotUrl}</small> : null}
      </div>
      <textarea
        name="note"
        placeholder="结果说明（失败时建议填写现象）"
        rows={2}
      />
      <textarea name="log" placeholder="日志摘录（可选）" rows={2} />
      <div className="comment-edit-actions">
        <button
          className="btn btn-ghost btn-sm"
          type="button"
          onClick={onCancel}
        >
          取消
        </button>
        <button
          className="btn btn-primary btn-sm"
          disabled={Boolean(busy)}
          type="submit"
        >
          保存结果
        </button>
      </div>
    </form>
  );
}

function TestHistory({
  caseId,
  projectId,
}: {
  caseId: string;
  projectId: string;
}) {
  const [results, setResults] = React.useState<
    import("./ideaops-types").TestResult[] | null
  >(null);

  React.useEffect(() => {
    void api.testResults(projectId, caseId).then(setResults);
  }, [caseId, projectId]);

  if (!results) return <p className="chart-empty">加载中…</p>;
  if (results.length === 0) return <p className="chart-empty">暂无执行记录</p>;

  return (
    <ul className="test-history">
      {results.map((item) => (
        <li key={item.id}>
          <span
            className={`delivery-status ${item.outcome === "pass" ? "status-confirmed" : "status-rejected"}`}
          >
            第 {item.runNo} 次 · {item.outcome === "pass" ? "通过" : "失败"}
          </span>
          <small>
            {item.createdBy} · {item.createdAt}
            {item.fixedBy ? ` · ${item.fixedBy} 于 ${item.fixedAt} 修复` : ""}
          </small>
          {item.note ? <p>{item.note}</p> : null}
          {item.log ? <pre>{item.log}</pre> : null}
          {item.screenshotUrl ? (
            <a href={item.screenshotUrl} rel="noreferrer" target="_blank">
              查看截图
            </a>
          ) : null}
        </li>
      ))}
    </ul>
  );
}

function DeliveriesTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
  setDeliveryView,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
  setDeliveryView: (item: Delivery) => void;
}) {
  const [note, setNote] = React.useState("");
  const target = board.deliveries.find(
    (item) => item.status === "delivered" || item.status === "rejected",
  );

  return (
    <div className="delivery-tab">
      {canEdit ? (
        <form
          className="delivery-form inline"
          onSubmit={(event) => {
            event.preventDefault();
            const form = new FormData(event.currentTarget);
            const title = String(form.get("title") ?? "").trim();

            if (!title) return;
            const formElement = event.currentTarget;
            void run("dl-create", async () => {
              await api.createDelivery(projectId, {
                title,
                description: String(form.get("description") ?? "").trim(),
                milestoneId: String(form.get("milestoneId") ?? ""),
              });
              formElement.reset();
            });
          }}
        >
          <input required name="title" placeholder="交付说明标题" />
          <select defaultValue="" name="milestoneId">
            <option value="">不关联里程碑</option>
            {board.milestones
              .filter((item) => !item.done)
              .map((item) => (
                <option key={item.id} value={item.id}>
                  {item.title}
                </option>
              ))}
          </select>
          <input name="description" placeholder="交付说明（可选）" />
          <button
            className="btn btn-primary btn-sm"
            disabled={busy === "dl-create" || board.blockingFailures.length > 0}
            title={
              board.blockingFailures.length > 0
                ? "存在未修复的失败测试，禁止交付"
                : undefined
            }
            type="submit"
          >
            <Icon name="plus" size={14} />
            生成交付包
          </button>
        </form>
      ) : null}
      <ul className="delivery-list">
        {board.deliveries.map((item) => (
          <li key={item.id} className="delivery-row">
            <div className="delivery-row-main">
              <strong>
                {item.version} · {item.title}
              </strong>
              <small>
                {item.deliveredBy} 于 {item.deliveredAt} 交付 ·{" "}
                {item.snapshot.length} 个文件快照
              </small>
              {item.feedback ? <p>最近验收意见：{item.feedback}</p> : null}
            </div>
            <StatusBadge meta={DELIVERY_STATUS[item.status]} />
            <button
              className="btn btn-ghost btn-sm"
              type="button"
              onClick={() => setDeliveryView(item)}
            >
              预览/验收记录
            </button>
          </li>
        ))}
        {board.deliveries.length === 0 ? (
          <li className="chart-empty">还没有交付包。</li>
        ) : null}
      </ul>
      {target ? (
        <div className="accept-strip">
          <strong>验收当前交付：{target.version}</strong>
          <input
            placeholder="验收意见（驳回时必填）"
            value={note}
            onChange={(event) => setNote(event.target.value)}
          />
          <button
            className="btn btn-primary btn-sm"
            disabled={Boolean(busy)}
            type="button"
            onClick={() =>
              void run("accept", async () => {
                await api.reviewDelivery(projectId, target.id, "accept", note);
                setNote("");
              })
            }
          >
            通过
          </button>
          <button
            className="btn btn-danger btn-sm"
            disabled={!note.trim() || Boolean(busy)}
            type="button"
            onClick={() =>
              void run("reject", async () => {
                await api.reviewDelivery(projectId, target.id, "reject", note);
                setNote("");
              })
            }
          >
            驳回
          </button>
        </div>
      ) : null}
    </div>
  );
}

function ChangesTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
}) {
  const STATUS: Record<string, { label: string; className: string }> = {
    pending: { label: "待双方确认", className: "status-pending" },
    approved: { label: "已生效", className: "status-confirmed" },
    rejected: { label: "已拒绝", className: "status-rejected" },
  };

  return (
    <div className="delivery-tab">
      <form
        className="delivery-form"
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const title = String(form.get("title") ?? "").trim();

          if (!title) return;
          const formElement = event.currentTarget;
          void run("co-create", async () => {
            await api.createChangeOrder(projectId, {
              title,
              requirementId: String(form.get("requirementId") ?? ""),
              reason: String(form.get("reason") ?? "").trim(),
              workload: String(form.get("workload") ?? "").trim(),
              costImpact: String(form.get("costImpact") ?? "").trim(),
              scheduleImpact: String(form.get("scheduleImpact") ?? "").trim(),
            });
            formElement.reset();
          });
        }}
      >
        <input required name="title" placeholder="变更标题" />
        <select defaultValue="" name="requirementId">
          <option value="">不关联需求</option>
          {board.requirements.map((item) => (
            <option key={item.id} value={item.id}>
              {item.title}
            </option>
          ))}
        </select>
        <textarea name="reason" placeholder="变更原因" rows={2} />
        <div className="change-impacts">
          <input name="workload" placeholder="工作量影响，例如 3人日" />
          <input name="costImpact" placeholder="费用影响，例如 +5000" />
          <input name="scheduleImpact" placeholder="工期影响，例如 +2天" />
        </div>
        <button
          className="btn btn-primary btn-sm"
          disabled={busy === "co-create"}
          type="submit"
        >
          <Icon name="plus" size={14} />
          发起变更单
        </button>
      </form>
      <ul className="delivery-list">
        {board.changeOrders.map((item) => (
          <li key={item.id} className="delivery-row">
            <div className="delivery-row-main">
              <strong>{item.title}</strong>
              <small>
                {item.proposedBy} 发起 ·{" "}
                {item.reason ? `原因：${item.reason} · ` : ""}
                工作量：{item.workload || "未评估"} · 费用：
                {item.costImpact || "未评估"} · 工期：
                {item.scheduleImpact || "未评估"}
                {item.decidedBy
                  ? ` · ${item.decidedBy} 于 ${item.decidedAt} ${item.status === "approved" ? "批准" : "拒绝"}`
                  : ""}
              </small>
            </div>
            <StatusBadge meta={STATUS[item.status]} />
            {item.status === "pending" && canEdit ? (
              <div className="delivery-row-actions">
                <button
                  className="btn btn-outline btn-sm"
                  disabled={Boolean(busy)}
                  type="button"
                  onClick={() =>
                    void run(`co-yes-${item.id}`, async () => {
                      await api.decideChangeOrder(projectId, item.id, true);
                    })
                  }
                >
                  批准
                </button>
                <button
                  className="btn btn-ghost btn-sm danger-action"
                  disabled={Boolean(busy)}
                  type="button"
                  onClick={() =>
                    void run(`co-no-${item.id}`, async () => {
                      await api.decideChangeOrder(projectId, item.id, false);
                    })
                  }
                >
                  拒绝
                </button>
              </div>
            ) : null}
          </li>
        ))}
        {board.changeOrders.length === 0 ? (
          <li className="chart-empty">暂无需求变更单。</li>
        ) : null}
      </ul>
    </div>
  );
}

function ApprovalsTab({
  board,
  canEdit,
  busy,
  projectId,
  run,
}: {
  board: DeliveryBoard;
  canEdit: boolean;
  busy: string;
  projectId: string;
  run: RunFn;
}) {
  const [note, setNote] = React.useState("");
  const pending = board.approvals.filter((item) => item.status === "pending");
  const decided = board.approvals.filter((item) => item.status !== "pending");

  const preview = (approval: Approval) => {
    if (approval.kind === "requirement_breakdown") {
      return (
        <ul>
          {(approval.payload.requirements ?? []).map((item, index) => (
            <li key={index}>
              <strong>
                [{item.priority}] {item.title}
              </strong>
              <small>验收条件：{item.acceptanceCriteria}</small>
            </li>
          ))}
          {(approval.payload.tasks ?? []).length > 0 ? (
            <li>
              <small>关联任务 {(approval.payload.tasks ?? []).length} 项</small>
            </li>
          ) : null}
        </ul>
      );
    }

    return (
      <ul>
        {(approval.payload.cases ?? []).map((item, index) => (
          <li key={index}>
            <strong>{item.title}</strong>
            <small>预期：{item.expected}</small>
          </li>
        ))}
      </ul>
    );
  };

  return (
    <div className="delivery-tab">
      <p className="chart-empty">
        AI 结果默认是草稿：拆解需求与生成测试用例在审批通过前不会写入正式数据。
      </p>
      <ul className="delivery-list">
        {pending.map((item) => (
          <li key={item.id}>
            <div className="delivery-row">
              <div className="delivery-row-main">
                <strong>
                  {item.kind === "requirement_breakdown"
                    ? "AI 需求拆解"
                    : "AI 测试用例"}
                </strong>
                <small>
                  {item.requestedBy} 提交于 {item.createdAt}
                </small>
                {preview(item)}
              </div>
              {canEdit ? (
                <div className="delivery-row-actions">
                  <input
                    placeholder="审批意见（可选）"
                    value={note}
                    onChange={(event) => setNote(event.target.value)}
                  />
                  <button
                    className="btn btn-primary btn-sm"
                    disabled={Boolean(busy)}
                    type="button"
                    onClick={() =>
                      void run(`ap-yes-${item.id}`, async () => {
                        await api.decideApproval(
                          projectId,
                          item.id,
                          true,
                          note,
                        );
                        setNote("");
                      })
                    }
                  >
                    批准生效
                  </button>
                  <button
                    className="btn btn-ghost btn-sm danger-action"
                    disabled={Boolean(busy)}
                    type="button"
                    onClick={() =>
                      void run(`ap-no-${item.id}`, async () => {
                        await api.decideApproval(
                          projectId,
                          item.id,
                          false,
                          note,
                        );
                        setNote("");
                      })
                    }
                  >
                    驳回
                  </button>
                </div>
              ) : null}
            </div>
          </li>
        ))}
        {pending.length === 0 ? (
          <li className="chart-empty">没有待审批的 AI 草稿。</li>
        ) : null}
      </ul>
      {decided.length > 0 ? (
        <details>
          <summary>已处理的审批（{decided.length}）</summary>
          <ul className="delivery-list">
            {decided.map((item) => (
              <li key={item.id} className="delivery-row">
                <div className="delivery-row-main">
                  <strong>
                    {item.kind === "requirement_breakdown"
                      ? "AI 需求拆解"
                      : "AI 测试用例"}
                  </strong>
                  <small>
                    {item.status === "approved" ? "已批准" : "已驳回"} ·{" "}
                    {item.decidedBy} · {item.decidedAt}
                    {item.note ? ` · ${item.note}` : ""}
                  </small>
                </div>
              </li>
            ))}
          </ul>
        </details>
      ) : null}
    </div>
  );
}

function RequirementVersionsModal({
  projectId,
  requirement,
  onClose,
}: {
  projectId: string;
  requirement: Requirement;
  onClose: () => void;
}) {
  const [versions, setVersions] = React.useState<RequirementVersion[] | null>(
    null,
  );
  const [compare, setCompare] = React.useState(0);

  React.useEffect(() => {
    void api.requirementVersions(projectId, requirement.id).then(setVersions);
  }, [projectId, requirement.id]);

  const list = versions ?? [];
  const current = list[Math.min(compare, list.length - 1)];
  const previous = list[Math.min(compare + 1, list.length - 1)];
  const diff =
    current && previous && current.version !== previous.version
      ? diffLines(
          `${previous.title}\n${previous.body}\n${previous.acceptanceCriteria}`,
          `${current.title}\n${current.body}\n${current.acceptanceCriteria}`,
        )
      : [];

  return (
    <Modal className="modal" onClose={onClose}>
      <div className="modal-head">
        <div>
          <span className="section-kicker">需求基线</span>
          <h2>{requirement.title} · 版本历史</h2>
          <p>每次修改自动生成新版本，可与上一版本对比 Diff。</p>
        </div>
        <button
          aria-label="关闭"
          className="icon-btn"
          type="button"
          onClick={onClose}
        >
          <Icon name="close" />
        </button>
      </div>
      {list.length > 1 ? (
        <select
          aria-label="选择版本"
          value={compare}
          onChange={(event) => setCompare(Number(event.target.value))}
        >
          {list.map((item, index) => (
            <option key={item.id} value={index}>
              v{item.version} · {item.changedBy} · {item.createdAt}
            </option>
          ))}
        </select>
      ) : null}
      {current ? (
        <p className="design-doc-meta">
          v{current.version} · {current.changedBy} · {current.createdAt} ·{" "}
          {current.changeSummary}
        </p>
      ) : null}
      {diff.length > 0 ? (
        <pre className="diff-view">
          {diff.map((line, index) => (
            <span
              key={index}
              className={
                line.type === "added"
                  ? "diff-added"
                  : line.type === "removed"
                    ? "diff-removed"
                    : "diff-same"
              }
            >
              {line.type === "added"
                ? "+ "
                : line.type === "removed"
                  ? "- "
                  : "  "}
              {line.text}
              {"\n"}
            </span>
          ))}
        </pre>
      ) : (
        <p className="chart-empty">只有一个版本，暂无可对比的 Diff。</p>
      )}
    </Modal>
  );
}

function DeliveryDetailModal({
  delivery,
  onClose,
}: {
  delivery: Delivery;
  onClose: () => void;
}) {
  const [file, setFile] = React.useState(0);
  const current =
    delivery.snapshot[Math.min(file, delivery.snapshot.length - 1)];

  return (
    <Modal className="modal" onClose={onClose}>
      <div className="modal-head">
        <div>
          <span className="section-kicker">交付快照</span>
          <h2>
            {delivery.version} · {delivery.title}
          </h2>
          <p>
            {delivery.deliveredBy} 于 {delivery.deliveredAt} 交付 ·{" "}
            {delivery.snapshot.length} 个文件 · 快照生成后不受仓库后续修改影响
          </p>
        </div>
        <button
          aria-label="关闭"
          className="icon-btn"
          type="button"
          onClick={onClose}
        >
          <Icon name="close" />
        </button>
      </div>
      {delivery.snapshot.length > 1 ? (
        <select
          aria-label="选择快照文件"
          value={file}
          onChange={(event) => setFile(Number(event.target.value))}
        >
          {delivery.snapshot.map((item, index) => (
            <option key={item.path} value={index}>
              {item.path}
            </option>
          ))}
        </select>
      ) : null}
      {current ? <MarkdownView content={current.content} /> : null}
      {delivery.feedback ? (
        <p className="design-doc-meta">最近验收意见：{delivery.feedback}</p>
      ) : null}
    </Modal>
  );
}

export function ClientPicker({
  project,
  canEdit,
  onChange,
}: {
  project: Project;
  canEdit: boolean;
  onChange: (clients: string[]) => void;
}) {
  const [clients, setClients] = React.useState<string[]>([]);
  const [email, setEmail] = React.useState("");
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    void api.deliveryBoard(project.id).then((board) => {
      setClients(board.clients);
      onChange(board.clients);
    });
  }, [project.id, onChange]);

  return (
    <div className="client-picker">
      <span className="field-label">验收客户</span>
      {clients.map((name) => (
        <span key={name} className="member-chip">
          {name}
        </span>
      ))}
      {canEdit ? (
        <form
          className="client-add"
          onSubmit={(event) => {
            event.preventDefault();
            setError("");
            void api
              .addProjectClient(project.id, email.trim())
              .then(() => {
                setEmail("");

                return api.deliveryBoard(project.id);
              })
              .then((board) => {
                setClients(board.clients);
                onChange(board.clients);
              })
              .catch((cause) =>
                setError(cause instanceof Error ? cause.message : "添加失败"),
              );
          }}
        >
          <input
            placeholder="客户邮箱（需已注册）"
            type="email"
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
          <button
            className="btn btn-outline btn-sm"
            disabled={!email.trim()}
            type="submit"
          >
            添加客户
          </button>
        </form>
      ) : null}
      {error ? (
        <p className="field-error" role="alert">
          {error}
        </p>
      ) : null}
    </div>
  );
}
