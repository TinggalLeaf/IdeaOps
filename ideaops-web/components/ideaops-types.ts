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

export type AppState = {
  currentUser: User;
  users: User[];
  projects: Project[];
  notifications: Notification[];
  webhookUrl: string;
  webhookEnabled: boolean;
  webhookEvents: string[];
  aiAnalysisPrompt: string;
  aiDocumentPrompt: string;
};
