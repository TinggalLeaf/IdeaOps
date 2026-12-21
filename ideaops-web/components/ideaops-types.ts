export type ProjectStatus = "idea" | "analysis" | "doing" | "done" | "paused";
export type ProjectPhase = "design" | "development";
export type UserRole = "admin" | "member" | "guest";
export type TeamRole = "owner" | "member" | "admin";

export type Team = {
  id: string;
  name: string;
  description: string;
  ownerId: string;
  ownerName: string;
  role: TeamRole;
  memberCount: number;
  projectCount: number;
  createdAt: string;
  webhookUrl: string;
  webhookAppUrl: string;
  webhookEnabled: boolean;
  webhookEvents: string[];
  documentIntervalMinutes?: number | null;
};

export type TeamMember = User & {
  teamRole: "owner" | "member";
  joinedAt: string;
};

export type TeamDetail = Team & {
  members: TeamMember[];
  projects: Project[];
};

export type User = {
  id: string;
  name: string;
  email: string;
  role: UserRole;
  initials: string;
  active: boolean;
  lastSeen: string;
  teamNames?: string[];
  teamIds?: string[];
};

export type Comment = {
  id: string;
  author: string;
  authorId?: string;
  initials: string;
  body: string;
  createdAt: string;
  updatedAt?: string;
  deletedAt?: string;
  deletedBy?: string;
  isAI?: boolean;
};

export type CommentHistory = {
  id: string;
  commentId: string;
  body: string;
  editedAt: string;
  editedBy: string;
};

export type DocumentVersion = {
  id: string;
  label: string;
  createdAt: string;
  author: string;
  content: string;
  changeSummary: string;
};

export type RepositoryFile = {
  path: string;
  name: string;
  type: "file" | "directory";
  size: number;
  content?: string;
  updatedAt: string;
  updatedBy: string;
};

export type Project = {
  id: string;
  teamId: string;
  teamName: string;
  title: string;
  summary: string;
  description: string;
  status: ProjectStatus;
  phase: ProjectPhase;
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
  designVersions: DocumentVersion[];
  documentIntervalMinutes?: number | null;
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
  designDocumentPrompt: string;
  autoAnalyze: boolean;
  autoDocument: boolean;
  commentReply: boolean;
  searchEnabled: boolean;
  searchApiKeyConfigured: boolean;
};

export type AISettingsInput = Omit<
  AISettings,
  "apiKeyConfigured" | "searchApiKeyConfigured"
> & {
  apiKey: string;
  clearApiKey: boolean;
  searchApiKey: string;
  clearSearchApiKey: boolean;
};

export type AIJob = {
  id: string;
  projectId: string;
  projectTitle: string;
  kind: "analysis" | "comment" | "document";
  status: "queued" | "running" | "succeeded" | "failed";
  error: string;
  createdAt: string;
  completedAt: string;
};

export type AppState = {
  currentUser: User;
  users: User[];
  projects: Project[];
  teams: Team[];
  notifications: Notification[];
  workspace: WorkspaceSettings;
  aiEnabled: boolean;
  ai: AISettings;
  aiJobs: AIJob[];
  webhookUrl: string;
  webhookAppUrl: string;
  webhookEnabled: boolean;
  webhookEvents: string[];
};
