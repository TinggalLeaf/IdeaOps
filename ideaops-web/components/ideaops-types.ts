export type ProjectStatus = "idea" | "analysis" | "doing" | "done" | "paused";
export type ProjectPhase = "design" | "development";
export type DeliveryStage =
  | "intake"
  | "breakdown"
  | "confirmation"
  | "development"
  | "testing"
  | "delivery"
  | "acceptance"
  | "change"
  | "redelivery"
  | "archived";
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
  deliveryStage: DeliveryStage;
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

export type Requirement = {
  id: string;
  projectId: string;
  title: string;
  body: string;
  acceptanceCriteria: string;
  priority: "P0" | "P1" | "P2" | "P3" | "P4";
  status: "draft" | "confirmed";
  source: "manual" | "ai";
  version: number;
  confirmedBy: string;
  confirmedAt: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
};

export type RequirementVersion = {
  id: string;
  requirementId: string;
  projectId: string;
  version: number;
  title: string;
  body: string;
  acceptanceCriteria: string;
  changeSummary: string;
  changedBy: string;
  createdAt: string;
};

export type ProjectTask = {
  id: string;
  projectId: string;
  requirementId: string;
  title: string;
  status: "todo" | "doing" | "done";
  assignee: string;
  createdBy: string;
  createdAt: string;
};

export type Milestone = {
  id: string;
  projectId: string;
  title: string;
  description: string;
  dueDate: string;
  done: boolean;
  overdue: boolean;
  createdAt: string;
};

export type DeliveryFile = {
  path: string;
  content: string;
};

export type Delivery = {
  id: string;
  projectId: string;
  milestoneId: string;
  version: string;
  title: string;
  description: string;
  snapshot: DeliveryFile[];
  status: "draft" | "delivered" | "accepted" | "rejected";
  deliveredBy: string;
  deliveredAt: string;
  feedback: string;
  createdAt: string;
};

export type AcceptanceLog = {
  id: string;
  deliveryId: string;
  projectId: string;
  action: "accepted" | "rejected";
  actor: string;
  note: string;
  createdAt: string;
};

export type ChangeOrder = {
  id: string;
  projectId: string;
  requirementId: string;
  title: string;
  reason: string;
  workload: string;
  costImpact: string;
  scheduleImpact: string;
  status: "pending" | "approved" | "rejected";
  proposedBy: string;
  decidedBy: string;
  decidedAt: string;
  createdAt: string;
};

export type TestCase = {
  id: string;
  projectId: string;
  requirementId: string;
  title: string;
  steps: string;
  expected: string;
  source: "manual" | "ai";
  status: "untested" | "pass" | "fail" | "fixed";
  createdAt: string;
};

export type TestResult = {
  id: string;
  caseId: string;
  projectId: string;
  runNo: number;
  outcome: "pass" | "fail";
  note: string;
  log: string;
  screenshotUrl: string;
  fixedBy: string;
  fixedAt: string;
  createdBy: string;
  createdAt: string;
};

export type Approval = {
  id: string;
  projectId: string;
  kind: "requirement_breakdown" | "test_generation";
  payload: {
    requirements?: Array<{
      title: string;
      body: string;
      acceptanceCriteria: string;
      priority: string;
    }>;
    tasks?: Array<{ requirementTitle: string; title: string }>;
    cases?: Array<{
      requirementTitle: string;
      title: string;
      steps: string;
      expected: string;
    }>;
  };
  status: "pending" | "approved" | "rejected";
  note: string;
  requestedBy: string;
  decidedBy: string;
  createdAt: string;
  decidedAt: string;
};

export type DeliveryBoard = {
  requirements: Requirement[];
  tasks: ProjectTask[];
  milestones: Milestone[];
  deliveries: Delivery[];
  changeOrders: ChangeOrder[];
  testCases: TestCase[];
  approvals: Approval[];
  clients: string[];
  stage: DeliveryStage;
  blockingFailures: string[];
};

export type AcceptanceItem = Delivery & { projectTitle: string };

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
  captchaEnabled: boolean;
  captchaLength: number;
  captchaWidth: number;
  captchaHeight: number;
  captchaNoise: number;
  captchaLines: number;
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
  breakdownPrompt: string;
  testGenPrompt: string;
  autoAnalyze: boolean;
  autoDocument: boolean;
  commentReply: boolean;
  searchEnabled: boolean;
  searchApiKeyConfigured: boolean;
  approvalRequired: boolean;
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
  kind: "analysis" | "comment" | "document" | "breakdown" | "testgen";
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
