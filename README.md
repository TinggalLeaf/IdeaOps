# IdeaOps

面向计算机专业小组的轻量级项目孵化与协作平台。前端为 Next.js，后端为 Go + Gin + SQLite。静态前端通过 `go:embed` 编译进 Go 二进制，页面、API 与上传文件由同一个进程同源提供。

## 功能

- 工作台总览：默认三列工程驾驶舱，集中展示核心指标、阶段分布、项目健康度、全景、团队参与度、标签和实时动态；编辑布局模式支持拖拽排序、跨列移动、取消、恢复默认及浏览器本地保存；项目全景另支持分类、横排、紧凑和列表布局切换。
- 独立项目看板 `/board`：五阶段拖拽、标签筛选、项目创建与详情；支持五列看板、阶段横排、单列竖排、紧凑网格和工程表格，布局选择自动记忆。
- 多团队隔离：同一用户可创建或加入多个团队；团队负责人管理本团队，管理员管理全局。
- 注册与游客：用户可自行注册，默认看不到任何团队内容；创建团队或经管理员分配后获得协作权限。
- 博客式项目创建：`/projects/new` 提供大标题、简单陈述和分栏 Markdown 编辑器；AI 仅在手动操作或明确 `@AI` 时运行。
- 独立管理中心 `/admin`：左右分栏、系统图表、团队详情、用户全生命周期、团队分配、全局审计和系统设置。
- 项目协作：资料编辑、成员分配、评论回复、`@AI` Agent 回复、Markdown 文档与版本 Diff。
- 评论治理：作者可修改和删除自己的评论，管理员可管理全部；修改保留逐版本 Diff 与 ✏️ 标识，团队成员可查看历史，软删除内容及其历史仅管理员可见，AI 不读取历史或已删除评论。
- Markdown 工作流：项目说明、用户评论、AI 回复和文档均支持 GFM 渲染；编辑器支持编辑、预览和左右分栏，手机自动切换为上下布局。
- GitHub 式项目仓库：README、可折叠文件树、路径导航、文件与文件夹管理、Markdown 预览和工程文件编辑；AI 生成文档同步到 `docs/ARCHITECTURE.md`。
- AI 仓库权限：`@AI` 可列出、读取、新建、修改和删除当前项目内的路径，不能越出项目根目录；所有写入记录 AI 触发人并进入全局审计。
- 独立项目页：`/project?id=...` 提供仓库首页、README、讨论时间线和项目侧栏，管理员可删除 AI 回复。
- 项目权限：项目成员可编辑，仅管理员和创建者可删除；删除会清理关联讨论、文档和 AI 任务。
- OpenAI 兼容 AI：自定义 API 地址、密钥、模型、Temperature、Token、超时和 Prompt，支持未保存配置测试。
- AI 工作流：可选的新项目自动分析、定时增量文档、`@AI` Agent 回复；评论回复使用完整项目资料，可通过 AnySearch MCP 自主搜索和读取来源；异步任务记录真实状态和错误，不生成回退评分。
- 用户与团队管理：首个管理员由环境变量创建；支持注册、管理员创建/编辑/删除用户、一次分配多个团队、保留团队角色、禁用和密码重置。
- 工作区设置：名称、描述、成员创建权限、上传大小和文档任务间隔均可在页面配置；自动文档 Cron 支持系统、团队、项目三级设置，项目覆盖团队，团队覆盖系统，留空自动继承。
- 界面体验：明暗主题跟随系统并记忆选择，支持移动端导航和应用内删除确认。
- 企业微信 Webhook：事件开关、测试推送、去重和重试。
- 安全与审计：HS256 JWT、可配置会话有效期、bcrypt 密码、自助改密、密码变更后撤销旧令牌、实时权限校验和操作日志。
- 通知与同步：通知按用户隔离并可点击直达项目；隐藏标签页暂停后台同步，恢复时立即刷新。

## 首次配置

所有环境配置统一位于根目录 `.env`：

```bash
cp .env.example .env
```

首次启动且数据库没有用户时，以下配置必填：

```dotenv
IDEAOPS_ADMIN_NAME=管理员
IDEAOPS_ADMIN_EMAIL=admin@example.com
IDEAOPS_ADMIN_PASSWORD=替换为至少8位的强密码
IDEAOPS_JWT_SECRET=替换为长随机字符串
```

初始管理员只创建一次。后续修改这些变量不会重置现有账号；其他成员由管理员在“成员管理”中创建，没有默认密码。系统不预置项目、标签、评论、文档或通知。升级旧演示数据库时，仅移除原版本明确写入的演示账号和 `p-1` 至 `p-3` 演示项目，普通业务数据保留。

## 本地运行

### 前后端一体（推荐）

```bash
make build
make run
```

访问 `http://localhost:8080`。`make build` 会完成前端静态导出、拷入 `server/web/dist` 并生成 `bin/ideaops`；数据库默认保存到 `data/ideaops.db`。

直接 `go build ./server` 只会嵌入 `server/web/dist` 已有内容。需要最新页面时先执行 `make frontend`。

### 分别开发

```bash
# 终端一
cd ideaops-web
pnpm install
pnpm dev

# 终端二
go run ./server
```

前端默认监听 `3000`，API 默认监听 `8080`。Next.js 开发服务使用 `API_PROXY_URL` 代理 `/api` 和 `/uploads`。

## AI 配置

在管理员账号的“系统设置 → AI 服务”中填写：

- API 地址：如 `https://api.openai.com/v1`，也支持完整的 `/chat/completions` 地址。
- API Key：保存后不会回传浏览器；留空表示保留原密钥，可勾选清除。
- 模型：如 `gpt-4o-mini`、`deepseek-chat` 或本地 OpenAI 兼容服务提供的模型名；可通过标准 `GET /models` 拉取列表后选择，也可手动输入。
- 请求参数：Temperature、最大输出 Token 和 5–180 秒超时。
- Prompt：系统、可行性分析和文档生成模板。
- AnySearch 搜索 Agent：在“系统设置 → AI 服务”中启用联网检索并配置 AnySearch API Key；`@AI` 回复会携带完整项目 JSON（含讨论和文档版本），模型可按需调用 `search` 与 `extract`，并在使用外部资料时附出来源链接。密钥只保存在服务端，不会回传浏览器。

“测试当前配置”直接测试表单中的内容，无需先保存。测试与正式调用均使用 OpenAI 兼容 Chat Completions。分析模型需返回包含 `score`、`label`、`comment` 的 JSON；文档模型需返回包含 `content`、`summary` 的 JSON。请求失败、响应格式错误和超时都会显示在通知及“AI 任务”中。

环境变量 `AI_API_URL`、`AI_API_KEY`、`AI_MODEL` 等仅作为新数据库的初始值。页面保存后的设置保存在 SQLite 中并立即生效。

## 企业微信 Markdown 卡片

在“系统设置 → 消息集成”中配置工作区默认机器人；团队负责人可在“团队空间 → 团队设置”覆盖当前团队的 Webhook、访问地址、启用状态和事件。所有推送只包含事件所属团队的信息，并使用独立去重键。可分别订阅新建项目、全部阶段变化、成员评论、智能分析完成、AI 评分变化、AI 回复、文档版本和项目文件变更。项目通知采用 `template_card` 与 `markdown_v2` 组合：模板卡片展示项目摘要、评分、团队属性和详情按钮，Markdown V2 展示完整 AI 内容，并原生保留表格、列表、标题、引用、分割线与代码块。长消息会按 Markdown 结构安全截断；“测试消息”会同时发送两类消息以验证客户端展示效果。

`IDEAOPS_PUBLIC_URL` 可设置新数据库的初始工作区地址，例如 `https://ideaops.example.com`。未配置地址时仍发送完整卡片，只是不添加项目链接。测试消息同样使用 Markdown，并检查企业微信返回的 `errcode`。

## 主要环境变量

- `PORT`、`WEB_DEV_PORT`、`APP_PORT`：API、前端开发和 Docker 对外端口。
- `IDEAOPS_DB`、`IDEAOPS_UPLOAD_DIR`：本地数据库和上传目录。
- `IDEAOPS_JWT_SECRET`：JWT 签名密钥，生产环境必须设置强随机值。
- `CORS_ORIGIN`、`GIN_MODE`：跨域来源和 Gin 模式。
- `IDEAOPS_WORKSPACE_NAME`、`IDEAOPS_WORKSPACE_DESCRIPTION`：新数据库的工作区品牌。
- `ALLOW_MEMBER_PROJECT_CREATE`、`UPLOAD_MAX_MB`、`DOC_JOB_INTERVAL`：新数据库的初始功能限制。
- `IDEAOPS_SESSION_HOURS`：新数据库的登录有效期，默认 24 小时，可在工作区设置中调整为 1–720 小时。
- `IDEAOPS_PUBLIC_URL`：新数据库的工作区公网地址，用于企业微信卡片中的项目链接。
- `AI_*`：新数据库的初始模型服务与自动化设置。
- `ANYSEARCH_ENABLED`、`ANYSEARCH_API_KEY`：新数据库的初始 AnySearch Agent 设置。
- `API_PROXY_URL`：仅前端开发代理使用。
- `GOPROXY`：Docker 构建的 Go 模块代理。

## Docker Compose

```bash
docker compose up --build
```

访问 `http://localhost:${APP_PORT}`，默认端口为 `80`。Compose 注入根目录 `.env`，SQLite 与上传文件保存在 `ideaops-data` 卷中。首次启动仍需在 `.env` 中配置初始管理员。

## 测试与检查

```bash
make test
cd ideaops-web && pnpm exec tsc --noEmit
cd ideaops-web && pnpm build:static
```

## API 入口

- `POST /api/auth/login`
- `POST /api/auth/register`
- `POST /api/auth/password`
- `GET /api/bootstrap`
- `POST /api/projects`
- `GET|PATCH|DELETE /api/projects/{id}`
- `POST /api/projects/{id}/comments`
- `PATCH|DELETE /api/projects/{id}/comments/{commentId}`（作者或管理员）
- `GET /api/projects/{id}/comments/{commentId}/history`（团队成员；删除后仅管理员）
- `GET|POST /api/projects/{id}/files`（文件树、新建文件或文件夹）
- `GET|PUT|DELETE /api/projects/{id}/files/content?path=...`（读取、保存、删除路径）
- `POST /api/projects/{id}/analyze`
- `POST /api/projects/{id}/documents`
- `POST /api/projects/{id}/documents/generate`
- `GET|POST /api/teams`
- `GET|PATCH|DELETE /api/teams/{id}`
- `POST|DELETE /api/teams/{id}/members`
- `POST /api/teams/{id}/webhook/test`
- `GET|POST /api/admin/users`
- `PATCH|DELETE /api/admin/users/{id}`
- `PUT /api/settings/workspace`
- `PUT /api/settings/ai`
- `POST /api/settings/ai/test`
- `POST /api/settings/ai/models`
- `PUT /api/settings/webhook`
- `POST /api/settings/webhook/test`
- `POST /api/uploads`
- `GET /api/admin/logs`
- `POST /api/admin/jobs/documents`

除健康检查与登录外，API 使用 `Authorization: Bearer <token>` 鉴权。
