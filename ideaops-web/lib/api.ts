import type {
  AcceptanceItem,
  AcceptanceLog,
  AISettings,
  AISettingsInput,
  AppState,
  Approval,
  AuditLog,
  ChangeOrder,
  Comment,
  CommentHistory,
  Delivery,
  DeliveryBoard,
  DeliveryStage,
  DocumentVersion,
  Milestone,
  Project,
  ProjectStatus,
  ProjectTask,
  RepositoryFile,
  Requirement,
  RequirementVersion,
  Team,
  TeamDetail,
  TestCase,
  TestResult,
  User,
  UserRole,
  WorkspaceSettings,
} from "@/components/ideaops-types";

import { getSession, type Session } from "./session";

export class APIError extends Error {
  status: number;
  payload?: Record<string, unknown> | null;

  constructor(message: string, status: number, payload?: Record<string, unknown> | null) {
    super(message);
    this.status = status;
    this.payload = payload;
  }
}

async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const token = getSession()?.token;
  const headers = new Headers(options.headers);

  if (token) headers.set("Authorization", `Bearer ${token}`);
  if (options.body && !(options.body instanceof FormData)) {
    headers.set("Content-Type", "application/json");
  }
  const response = await fetch(
    path.startsWith("/api/") ? path : `/api${path}`,
    {
      ...options,
      headers,
    },
  );

  if (!response.ok) {
    const payload = (await response.json().catch(() => null)) as {
      error?: string;
    } | null;

    throw new APIError(
      payload?.error ?? `请求失败 (${response.status})`,
      response.status,
      payload as Record<string, unknown> | null,
    );
  }
  if (response.status === 204) return undefined as T;

  return (await response.json()) as T;
}

export type RequirementInput = {
  title?: string;
  body?: string;
  acceptanceCriteria?: string;
  priority?: string;
  changeSummary?: string;
};

export const api = {
  async login(
    email: string,
    password: string,
    captchaId?: string,
    captchaValue?: string,
  ) {
    return request<Session>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password, captchaId, captchaValue }),
    });
  },

  getCaptcha() {
    return request<{ captchaId: string; image: string }>("/auth/captcha");
  },

  register(name: string, email: string, password: string) {
    return request<Session>("/auth/register", {
      method: "POST",
      body: JSON.stringify({ name, email, password }),
    });
  },

  bootstrap() {
    return request<AppState>("/bootstrap");
  },

  changePassword(currentPassword: string, newPassword: string) {
    return request<Session>("/auth/password", {
      method: "POST",
      body: JSON.stringify({ currentPassword, newPassword }),
    });
  },

  getProject(id: string) {
    return request<Project>(`/projects/${id}`);
  },

  createProject(input: {
    teamId: string;
    title: string;
    summary: string;
    description?: string;
    tags: string[];
    members?: string[];
    phase?: "design" | "development";
  }) {
    return request<{ id: string; aiStatus: string; jobId?: string }>(
      "/projects",
      {
        method: "POST",
        body: JSON.stringify(input),
      },
    );
  },

  updateProject(
    id: string,
    input:
      | ProjectStatus
      | Partial<
          Pick<
            Project,
            | "title"
            | "summary"
            | "description"
            | "tags"
            | "status"
            | "members"
            | "documentIntervalMinutes"
          >
        >,
  ) {
    return request<Project>(`/projects/${id}`, {
      method: "PATCH",
      body: JSON.stringify(
        typeof input === "string" ? { status: input } : input,
      ),
    });
  },

  deleteProject(id: string) {
    return request<void>(`/projects/${id}`, { method: "DELETE" });
  },

  listProjectFiles(projectId: string) {
    return request<RepositoryFile[]>(`/projects/${projectId}/files`);
  },

  getProjectFile(projectId: string, path: string) {
    return request<RepositoryFile>(
      `/projects/${projectId}/files/content?path=${encodeURIComponent(path)}`,
    );
  },

  saveProjectFile(projectId: string, path: string, content: string) {
    return request<RepositoryFile>(`/projects/${projectId}/files/content`, {
      method: "PUT",
      body: JSON.stringify({ path, content }),
    });
  },

  createProjectPath(
    projectId: string,
    path: string,
    type: RepositoryFile["type"],
  ) {
    return request<RepositoryFile>(`/projects/${projectId}/files`, {
      method: "POST",
      body: JSON.stringify({ path, type, content: "" }),
    });
  },

  deleteProjectPath(projectId: string, path: string) {
    return request<void>(
      `/projects/${projectId}/files/content?path=${encodeURIComponent(path)}`,
      { method: "DELETE" },
    );
  },

  updateComment(projectId: string, commentId: string, body: string) {
    return request<Comment>(`/projects/${projectId}/comments/${commentId}`, {
      method: "PATCH",
      body: JSON.stringify({ body }),
    });
  },

  deleteComment(projectId: string, commentId: string) {
    return request<void>(`/projects/${projectId}/comments/${commentId}`, {
      method: "DELETE",
    });
  },

  getCommentHistory(projectId: string, commentId: string) {
    return request<{ comment: Comment; history: CommentHistory[] }>(
      `/projects/${projectId}/comments/${commentId}/history`,
    );
  },

  createComment(id: string, body: string, replyTo?: string) {
    return request<{ id: string; aiStatus: string; jobId?: string }>(
      `/projects/${id}/comments`,
      {
        method: "POST",
        body: JSON.stringify({ body, replyTo }),
      },
    );
  },

  analyzeProject(id: string) {
    return request<{ status: string; jobId: string }>(
      `/projects/${id}/analyze`,
      {
        method: "POST",
      },
    );
  },

  generateDocument(id: string) {
    return request<{ status: string; jobId: string }>(
      `/projects/${id}/documents/generate`,
      {
        method: "POST",
      },
    );
  },

  generateDesignDocument(id: string) {
    return request<{ status: string; jobId: string }>(
      `/projects/${id}/design/generate`,
      {
        method: "POST",
      },
    );
  },

  saveDesignDocument(id: string, content: string, changeSummary: string) {
    return request<DocumentVersion>(`/projects/${id}/design`, {
      method: "POST",
      body: JSON.stringify({ content, changeSummary }),
    });
  },

  graduateProject(id: string) {
    return request<Project>(`/projects/${id}/graduate`, {
      method: "POST",
    });
  },

  deliveryBoard(id: string) {
    return request<DeliveryBoard>(`/projects/${id}/delivery`);
  },

  createRequirement(id: string, input: RequirementInput) {
    return request<Requirement[]>(`/projects/${id}/delivery/requirements`, {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  updateRequirement(id: string, reqId: string, input: RequirementInput) {
    return request<Requirement>(
      `/projects/${id}/delivery/requirements/${reqId}`,
      {
        method: "PATCH",
        body: JSON.stringify(input),
      },
    );
  },

  deleteRequirement(id: string, reqId: string) {
    return request<void>(`/projects/${id}/delivery/requirements/${reqId}`, {
      method: "DELETE",
    });
  },

  confirmRequirement(id: string, reqId: string) {
    return request<Requirement>(
      `/projects/${id}/delivery/requirements/${reqId}/confirm`,
      { method: "POST" },
    );
  },

  requirementVersions(id: string, reqId: string) {
    return request<RequirementVersion[]>(
      `/projects/${id}/delivery/requirements/${reqId}/versions`,
    );
  },

  saveTask(
    id: string,
    input: Partial<ProjectTask> & { title: string },
    taskId?: string,
  ) {
    return request<ProjectTask[]>(
      `/projects/${id}/delivery/tasks${taskId ? `/${taskId}` : ""}`,
      { method: taskId ? "PATCH" : "POST", body: JSON.stringify(input) },
    );
  },

  deleteTask(id: string, taskId: string) {
    return request<void>(`/projects/${id}/delivery/tasks/${taskId}`, {
      method: "DELETE",
    });
  },

  saveMilestone(
    id: string,
    input: Partial<Milestone> & { title: string },
    milestoneId?: string,
  ) {
    return request<Milestone[]>(
      `/projects/${id}/delivery/milestones${milestoneId ? `/${milestoneId}` : ""}`,
      { method: milestoneId ? "PATCH" : "POST", body: JSON.stringify(input) },
    );
  },

  deleteMilestone(id: string, milestoneId: string) {
    return request<void>(`/projects/${id}/delivery/milestones/${milestoneId}`, {
      method: "DELETE",
    });
  },

  createDelivery(
    id: string,
    input: { milestoneId?: string; title: string; description?: string },
  ) {
    return request<Delivery>(`/projects/${id}/delivery/deliveries`, {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  deliveryDetail(id: string, deliveryId: string) {
    return request<{ delivery: Delivery; logs: AcceptanceLog[] }>(
      `/projects/${id}/delivery/deliveries/${deliveryId}`,
    );
  },

  reviewDelivery(
    id: string,
    deliveryId: string,
    action: "accept" | "reject",
    note: string,
  ) {
    return request<Delivery>(
      `/projects/${id}/delivery/deliveries/${deliveryId}/${action}`,
      { method: "POST", body: JSON.stringify({ note }) },
    );
  },

  createChangeOrder(id: string, input: Partial<ChangeOrder>) {
    return request<ChangeOrder[]>(`/projects/${id}/delivery/change-orders`, {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  decideChangeOrder(id: string, orderId: string, approve: boolean) {
    return request<ChangeOrder[]>(
      `/projects/${id}/delivery/change-orders/${orderId}`,
      { method: "POST", body: JSON.stringify({ approve }) },
    );
  },

  createTestCase(id: string, input: Partial<TestCase> & { title: string }) {
    return request<TestCase[]>(`/projects/${id}/delivery/test-cases`, {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  deleteTestCase(id: string, caseId: string) {
    return request<void>(`/projects/${id}/delivery/test-cases/${caseId}`, {
      method: "DELETE",
    });
  },

  recordTestResult(
    id: string,
    caseId: string,
    input: Partial<TestResult> & { outcome: "pass" | "fail" },
  ) {
    return request<TestResult[]>(
      `/projects/${id}/delivery/test-cases/${caseId}/results`,
      { method: "POST", body: JSON.stringify(input) },
    );
  },

  testResults(id: string, caseId: string) {
    return request<TestResult[]>(
      `/projects/${id}/delivery/test-cases/${caseId}/results`,
    );
  },

  fixTestCase(id: string, caseId: string) {
    return request<TestResult[]>(
      `/projects/${id}/delivery/test-cases/${caseId}/fix`,
      { method: "POST" },
    );
  },

  decideApproval(id: string, approvalId: string, approve: boolean, note = "") {
    return request<Approval[]>(
      `/projects/${id}/delivery/approvals/${approvalId}`,
      {
        method: "POST",
        body: JSON.stringify({ approve, note }),
      },
    );
  },

  addProjectClient(id: string, email: string) {
    return request<string[]>(`/projects/${id}/delivery/clients`, {
      method: "POST",
      body: JSON.stringify({ email }),
    });
  },

  setPipelineStage(id: string, stage: DeliveryStage) {
    return request<Project>(`/projects/${id}/delivery/pipeline`, {
      method: "POST",
      body: JSON.stringify({ stage }),
    });
  },

  runAIBreakdown(id: string) {
    return request<{ status: string; jobId: string }>(
      `/projects/${id}/delivery/ai/breakdown`,
      { method: "POST" },
    );
  },

  runAITestGen(id: string) {
    return request<{ status: string; jobId: string }>(
      `/projects/${id}/delivery/ai/testcases`,
      { method: "POST" },
    );
  },

  acceptanceQueue() {
    return request<AcceptanceItem[]>("/acceptance");
  },

  saveDocument(id: string, content: string, changeSummary: string) {
    return request<DocumentVersion>(`/projects/${id}/documents`, {
      method: "POST",
      body: JSON.stringify({ content, changeSummary }),
    });
  },

  updateWebhook(input: {
    url: string;
    appUrl: string;
    enabled: boolean;
    events: string[];
  }) {
    return request<{ updated: boolean }>("/settings/webhook", {
      method: "PUT",
      body: JSON.stringify(input),
    });
  },

  testWebhook() {
    return request<{ sent: boolean }>("/settings/webhook/test", {
      method: "POST",
    });
  },

  updateWorkspace(input: WorkspaceSettings) {
    return request<WorkspaceSettings>("/settings/workspace", {
      method: "PUT",
      body: JSON.stringify(input),
    });
  },

  updateAISettings(input: AISettingsInput) {
    return request<AISettings>("/settings/ai", {
      method: "PUT",
      body: JSON.stringify(input),
    });
  },

  testAISettings(input: AISettingsInput) {
    return request<{ connected: boolean; latencyMs: number; model: string }>(
      "/settings/ai/test",
      { method: "POST", body: JSON.stringify(input) },
    );
  },

  listAIModels(input: AISettingsInput) {
    return request<{ models: string[]; count: number }>("/settings/ai/models", {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  listTeams() {
    return request<Team[]>("/teams");
  },

  getTeam(id: string) {
    return request<TeamDetail>(`/teams/${id}`);
  },

  createTeam(name: string, description: string) {
    return request<Team>("/teams", {
      method: "POST",
      body: JSON.stringify({ name, description }),
    });
  },

  updateTeam(
    id: string,
    input: Partial<{
      name: string;
      description: string;
      webhookUrl: string;
      webhookAppUrl: string;
      webhookEnabled: boolean;
      webhookEvents: string[];
      documentIntervalMinutes: number | null;
    }>,
  ) {
    return request<Team>(`/teams/${id}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    });
  },

  deleteTeam(id: string) {
    return request<void>(`/teams/${id}`, { method: "DELETE" });
  },

  addTeamMember(id: string, email: string, role: "owner" | "member") {
    return request<{ id: string; role: string }>(`/teams/${id}/members`, {
      method: "POST",
      body: JSON.stringify({ email, role }),
    });
  },

  removeTeamMember(id: string, userId: string) {
    return request<{ removed: boolean }>(`/teams/${id}/members`, {
      method: "DELETE",
      body: JSON.stringify({ userId }),
    });
  },

  testTeamWebhook(id: string) {
    return request<{ sent: boolean }>(`/teams/${id}/webhook/test`, {
      method: "POST",
    });
  },

  createUser(input: {
    name: string;
    email: string;
    password: string;
    role: UserRole;
    teamIds?: string[];
  }) {
    return request<{ id: string }>("/admin/users", {
      method: "POST",
      body: JSON.stringify(input),
    });
  },

  updateUser(
    id: string,
    input: {
      active?: boolean;
      password?: string;
      role?: string;
      teamIds?: string[];
      teamRole?: "owner" | "member";
    },
  ) {
    return request<{ updated: boolean }>(`/admin/users/${id}`, {
      method: "PATCH",
      body: JSON.stringify(input),
    });
  },

  deleteUser(id: string) {
    return request<void>(`/admin/users/${id}`, { method: "DELETE" });
  },

  listUsers() {
    return request<User[]>("/admin/users");
  },

  listLogs() {
    return request<AuditLog[]>("/admin/logs");
  },

  markNotificationsRead() {
    return request<{ updated: boolean }>("/notifications/read", {
      method: "POST",
    });
  },

  async upload(file: File) {
    const body = new FormData();

    body.append("file", file);

    return request<{ url: string; name: string }>("/uploads", {
      method: "POST",
      body,
    });
  },
};
