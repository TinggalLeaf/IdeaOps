export type ProjectStatus = "idea" | "analysis" | "doing" | "done" | "paused";
export type UserRole = "admin" | "member";

export type User = {
  id: string;
  name: string;
  email: string;
  role: UserRole;
  initials: string;
  active: boolean;
  lastSeen: string;
};

export type Comment = {
  id: string;
  author: string;
  initials: string;
  body: string;
  createdAt: string;
  isAI?: boolean;
};

export type DocumentVersion = {
  id: string;
  label: string;
  createdAt: string;
  author: string;
  content: string;
  changeSummary: string;
};

export type Project = {
  id: string;
  title: string;
  summary: string;
  description: string;
  status: ProjectStatus;
  tags: string[];
  owner: string;
  ownerId: string;
  ownerInitials: string;
  updatedAt: string;
  aiScore: number;
  aiLabel: string;
  members: string[];
  comments: Comment[];
  documentVersions: DocumentVersion[];
};

export type Notification = {
  id: string;
  projectId?: string;
  title: string;
  detail: string;
  time: string;
  read: boolean;
  type: "comment" | "document" | "status" | "mention";
};

export type AuditLog = {
  id: string;
  actor: string;
  action: string;
  target: string;
  detail: string;
  createdAt: string;
};

export type WorkspaceSettings = {
  name: string;
  description: string;
  documentIntervalMinutes: number;
  uploadMaxMB: number;
  sessionHours: number;
  allowMemberProjectCreate: boolean;
};

export type AISettings = {
  enabled: boolean;
  baseUrl: string;
  apiKeyConfigured: boolean;
  model: string;
  temperature: number;
  maxTokens: number;
  timeoutSeconds: number;
  systemPrompt: string;
  analysisPrompt: string;
  documentPrompt: string;
  autoAnalyze: boolean;
  autoDocument: boolean;
  commentReply: boolean;
};

export type AISettingsInput = Omit<AISettings, "apiKeyConfigured"> & {
  apiKey: string;
  clearApiKey: boolean;
};

export type AIJob = {
  id: string;
  projectId: string;
  projectTitle: string;
  kind: "analysis" | "document";
  status: "queued" | "running" | "succeeded" | "failed";
  error: string;
  createdAt: string;
  completedAt: string;
};

export type AppState = {
  currentUser: User;
  users: User[];
  projects: Project[];
  notifications: Notification[];
  workspace: WorkspaceSettings;
  aiEnabled: boolean;
  ai: AISettings;
  aiJobs: AIJob[];
  webhookUrl: string;
  webhookEnabled: boolean;
  webhookEvents: string[];
};
