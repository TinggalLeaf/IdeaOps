# IdeaOps 开发与部署指南

## 🚀 快速开始

### 环境要求

- Go **1.23+**
- Node.js 与 pnpm
- 可选：Docker / Docker Compose

### 1. 配置环境

```bash
cp .env.example .env
```

首次启动且数据库没有用户时，至少设置：

```dotenv
IDEAOPS_ADMIN_NAME=管理员
IDEAOPS_ADMIN_EMAIL=admin@example.com
IDEAOPS_ADMIN_PASSWORD=替换为至少8位的强密码
IDEAOPS_JWT_SECRET=替换为长随机字符串
```

> 初始管理员只创建一次。后续修改这些变量不会重置已有账号。

### 2. 构建并启动

```bash
make build
make run
```

访问：**http://localhost:8080**

`make build` 会依次完成：

1. 安装前端依赖。
2. 生成 Next.js 静态页面。
3. 将页面复制到 `server/web/dist`。
4. 通过 `go:embed` 编译单个 Go 二进制。

### 3. 分别开发

```bash
# 终端一：前端，端口 3000
cd ideaops-web
pnpm install
pnpm dev

# 终端二：后端，端口 8080
go run ./server
```

Next.js 开发服务通过 `API_PROXY_URL` 代理 `/api` 和 `/uploads`。

### 当前测试实例

本仓库本地测试实例使用完全虚构数据：

```text
地址：http://localhost:8080
账号：test@test.com
密码：testtest
```

> 该账号仅用于本地演示，不可用于生产环境。

---

## ⚙️ 配置参考

所有配置统一位于根目录 `.env`。页面中保存的配置会写入 SQLite 并立即生效。

### 基础配置

| 变量 | 说明 | 默认值 |
| --- | --- | --- |
| `PORT` | API 与页面监听端口 | `8080` |
| `WEB_DEV_PORT` | 前端开发端口 | `3000` |
| `APP_PORT` | Docker 对外端口 | `80` |
| `IDEAOPS_DB` | SQLite 文件路径 | `data/ideaops.db` |
| `IDEAOPS_UPLOAD_DIR` | 上传目录 | `data/uploads` |
| `IDEAOPS_JWT_SECRET` | JWT 签名密钥 | 必填随机值 |
| `IDEAOPS_SESSION_HOURS` | 初始会话有效期 | `24` |
| `CORS_ORIGIN` | 跨域来源 | `*` |
| `GIN_MODE` | Gin 运行模式 | `release` |

### 工作区

| 变量 | 说明 |
| --- | --- |
| `IDEAOPS_WORKSPACE_NAME` | 工作区名称 |
| `IDEAOPS_WORKSPACE_DESCRIPTION` | 工作区描述 |
| `ALLOW_MEMBER_PROJECT_CREATE` | 是否允许成员创建项目 |
| `UPLOAD_MAX_MB` | 上传文件大小上限 |
| `DOC_JOB_INTERVAL` | 新数据库初始文档间隔 |
| `IDEAOPS_PUBLIC_URL` | 企业微信项目链接的基础地址 |

### AI 与检索

| 变量 | 说明 |
| --- | --- |
| `AI_API_URL` | OpenAI 兼容 API 地址 |
| `AI_API_KEY` | 模型 API Key |
| `AI_MODEL` | 模型名称 |
| `AI_TEMPERATURE` | Temperature |
| `AI_MAX_TOKENS` | 最大输出 Token |
| `AI_TIMEOUT_SECONDS` | 请求超时，5–180 秒 |
| `AI_AUTO_ANALYZE` | 新项目是否自动分析 |
| `AI_AUTO_DOCUMENT` | 是否启用定时增量文档 |
| `AI_COMMENT_REPLY` | 是否启用 `@AI` 评论回复 |
| `ANYSEARCH_ENABLED` | 是否启用 AnySearch Agent |
| `ANYSEARCH_API_KEY` | AnySearch API Key，仅服务端保存 |

> `.env` 仅作为新数据库的初始配置。管理员在页面保存后，以数据库中的设置为准。

---

## 🧪 测试与质量检查

```bash
# 后端全部测试
make test

# 前端类型检查
cd ideaops-web && pnpm exec tsc --noEmit

# 前端生产构建
cd ideaops-web && pnpm build:static

# 完整前后端构建
make build
```

覆盖场景包括：

- 多团队数据隔离与负责人保护。
- AI 评论触发、Agent 工具 schema 与工具循环。
- 文件路径穿越、目录递归操作与 AI 审计。
- 评论修改历史、软删除和管理员可见性。
- Cron 项目→团队→系统继承。
- 企业微信卡片结构、Markdown V2 表格与截断闭合。
- 登录、密码修改、旧会话失效与敏感配置防泄漏。

---

## 🐳 Docker 部署

```bash
cp .env.example .env
# 修改管理员与 JWT 配置
docker compose up --build
```

访问：`http://localhost:${APP_PORT}`，默认端口为 `80`。

SQLite 与上传文件保存在 `ideaops-data` 卷中。生产环境务必：

1. 使用强随机 `IDEAOPS_JWT_SECRET`。
2. 使用强管理员密码。
3. 配置正确的 `IDEAOPS_PUBLIC_URL`。
4. 定期备份 SQLite 数据库及上传目录。
5. 限制 `.env` 文件访问权限，不提交真实密钥。

---

## 🔌 API 索引

除健康检查、登录和注册外，API 使用：

```http
Authorization: Bearer <token>
Content-Type: application/json
```

### 认证与状态

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/auth/login` | 登录 |
| `POST` | `/api/auth/register` | 注册 |
| `POST` | `/api/auth/password` | 修改密码并撤销旧会话 |
| `GET` | `/api/bootstrap` | 当前用户可见工作区数据 |
| `POST` | `/api/notifications/read` | 全部通知已读 |

### 项目与讨论

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `POST` | `/api/projects` | 创建项目 |
| `GET/PATCH/DELETE` | `/api/projects/{id}` | 项目详情、更新、删除 |
| `POST` | `/api/projects/{id}/comments` | 发布评论，支持 `@AI` |
| `PATCH/DELETE` | `/api/projects/{id}/comments/{commentId}` | 修改/软删除评论 |
| `GET` | `/api/projects/{id}/comments/{commentId}/history` | 评论版本历史 |
| `POST` | `/api/projects/{id}/analyze` | AI 可行性分析 |

### 仓库与文档

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET/POST` | `/api/projects/{id}/files` | 文件树、新建文件或文件夹 |
| `GET/PUT/DELETE` | `/api/projects/{id}/files/content?path=...` | 读取、保存、删除路径 |
| `POST` | `/api/projects/{id}/documents` | 保存文档版本 |
| `POST` | `/api/projects/{id}/documents/generate` | AI 生成文档 |

### 团队与管理

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET/POST` | `/api/teams` | 团队列表与创建 |
| `GET/PATCH/DELETE` | `/api/teams/{id}` | 团队详情、更新、删除 |
| `POST/DELETE` | `/api/teams/{id}/members` | 添加/移除团队成员 |
| `POST` | `/api/teams/{id}/webhook/test` | 测试团队 Webhook |
| `GET/POST` | `/api/admin/users` | 用户列表与创建 |
| `PATCH/DELETE` | `/api/admin/users/{id}` | 用户、角色与多团队管理 |
| `GET` | `/api/admin/logs` | 全局审计日志 |
| `POST` | `/api/admin/jobs/documents` | 手动执行文档任务 |

### 系统设置与上传

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `PUT` | `/api/settings/workspace` | 工作区与系统 Cron |
| `PUT` | `/api/settings/ai` | AI 与 AnySearch 配置 |
| `POST` | `/api/settings/ai/test` | 测试模型连接 |
| `POST` | `/api/settings/ai/models` | 拉取模型列表 |
| `PUT` | `/api/settings/webhook` | 默认企业微信配置 |
| `POST` | `/api/settings/webhook/test` | 发送组合测试卡片 |
| `POST` | `/api/uploads` | 上传图片 |

---

## 📁 项目结构

```text
IdeaOps/
├── bin/ideaops                 # 编译后的单二进制
├── data/                       # SQLite 与上传文件（不提交）
├── docs/
│   └── image/                  # README 图片与架构图
├── ideaops-web/
│   ├── app/                    # Next.js 路由
│   ├── components/             # 总览、看板、仓库、评论、管理组件
│   ├── lib/                    # API、格式化、分析工具
│   ├── styles/                 # 全局响应式设计系统
│   └── public/
├── server/
│   ├── main.go                 # 服务入口与路由
│   ├── api.go                  # 项目、用户与设置 API
│   ├── ai.go                   # 模型调用与 Agent 工具循环
│   ├── anysearch.go            # AnySearch MCP 客户端
│   ├── repository.go           # 仓库路径、权限与审计
│   ├── comments.go             # 评论编辑、软删除与历史
│   ├── scheduler.go            # 项目独立 Cron 调度
│   ├── integrations.go         # 企业微信事件与发送
│   ├── wecom_card.go           # 模板卡片与 Markdown V2
│   ├── store.go                # SQLite、迁移与查询
│   └── main_test.go            # 回归测试
├── .env.example                # 环境配置模板
├── docker-compose.yml
├── Makefile
└── README.md
```

---

## 📦 自动发布

仓库使用两条 GitHub Actions 工作流：

1. `.github/workflows/release-please.yml` 在 `main` 分支更新时运行 `googleapis/release-please-action@v4`，根据 Conventional Commits 自动创建或更新发布 PR。
2. 发布 PR 合并后生成 Release，`.github/workflows/release.yml` 自动测试、构建并上传 ZIP。

提交格式示例：

```text
feat: 添加项目仓库
fix: 修正评论权限
docs: 更新部署文档
perf: 优化项目查询
```

发布矩阵记录已验证可构建的目标，新增平台需先通过本地编译验证再加入工作流。当前 20 个目标为：

- Android：ARM64。
- macOS：AMD64、ARM64。
- FreeBSD：386、AMD64、ARM、ARM64。
- Linux：386、AMD64、ARM、ARM64、Loong64、PPC64LE、RISC-V、S390x。
- OpenBSD：AMD64、ARM64。
- Windows：386、AMD64、ARM64。

AIX、DragonFly、Illumos、iOS、JS、NetBSD、Plan9、Solaris、WASIP1，以及 Android 其他架构、Linux MIPS/PPC64、OpenBSD 386/ARM/PPC64/RISC-V 因 `modernc.org/libc` 当前平台约束不纳入发布矩阵。

每个 ZIP 包含：

- 对应平台的 IdeaOps 可执行文件。
- `.env.example`。
- README、开发指南、故障排查和文档图片。

发布包不包含原始源码、前端工程、Go 模块或本地数据，仅保留运行程序与文档。需要重新构建时请使用仓库源码。

手动构建可在 Actions 的 **Build Release Assets** 工作流中点击 **Run workflow**，产物会保存在该次运行的 Artifacts 中。
