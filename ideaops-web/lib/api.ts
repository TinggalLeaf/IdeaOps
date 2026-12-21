import type {
  AISettings,
  AISettingsInput,
  AppState,
  AuditLog,
  Comment,
  CommentHistory,
  DocumentVersion,
  Project,
  ProjectStatus,
  RepositoryFile,
  Team,
  TeamDetail,
  User,
  UserRole,
  WorkspaceSettings,
} from "@/components/ideaops-types";

import { getSession, type Session } from "./session";

export class APIError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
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
    );
  }
  if (response.status === 204) return undefined as T;

  return (await response.json()) as T;
}

export const api = {
  async login(email: string, password: string) {
    return request<Session>("/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    });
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
