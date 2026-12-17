# IdeaOps

面向计算机专业小组的轻量级项目孵化与协作平台。前端为 Next.js 工作台，后端为 Go + Gin + SQLite。前端以静态导出的形式在编译期通过 `go:embed` 打进 Go 二进制，运行时只有一个进程、一个镜像，页面、API 与上传文件全部同源提供。

## 已完成能力

- 工作台总览：项目统计、健康度、团队动态和未读通知红点。
- 项目看板：创意构思、可行性分析、开发中、已完成、已搁置五种状态；支持标签筛选、状态下拉移动和拖放移动。
- 项目详情：负责人、成员、标签、Markdown 渲染与代码高亮、评论回复、AI 可行性分析。
- 智能中心：AI 异步分析、评论触发回复、定时/手动增量文档、版本历史、真实红绿 Diff、Markdown 编辑器和图片上传。
- 用户中心：真实 API 登录、标准 HS256 JWT、管理员路由 `/admin`、成员新建、禁用、密码重置和角色权限。
- 集成中心：企业微信 Webhook、事件开关、真实测试推送、通知去重与重试、AI Prompt 模板管理。
- 后端 API：SQLite 迁移/种子数据、项目/评论/AI/文档/成员/日志/上传/Webhook 接口，AI 可通过 OpenAI 兼容 API 接入。
- 站内通知：AI 回复、评论回复、@ 提及、文档更新和项目状态变化。

## 本地运行

所有环境配置统一放在项目根目录 `.env`。首次使用可复制模板并修改：

```bash
cp .env.example .env
```

### 前后端一体（推荐）

```bash
make build   # 前端静态导出 → 拷入 server/web/dist → go build
make run     # make build 后运行 bin/ideaops
```

产物是单个二进制 `bin/ideaops`，默认监听 `http://localhost:8080`，同时提供页面、`/api/*` 和 `/uploads/*`，数据库保存到 `data/ideaops.db`。`make test` 运行 Go 单测，`make clean` 清理构建产物。

> 直接 `go build ./server` 只会嵌入 `server/web/dist` 中已有的内容；没执行过 `make frontend` 时该目录只有占位文件，页面会提示先构建前端。

### 前后端分别开发

```bash
cd ideaops-web
pnpm install
pnpm dev
```

打开 `http://localhost:3000`。如果端口被占用，Next.js 会自动选择下一个端口。另一个终端启动 API：

```bash
go test ./...
go run ./server
```

默认监听 `http://localhost:8080`。可通过 `PORT`、`IDEAOPS_DB` 和 `IDEAOPS_JWT_SECRET` 环境变量覆盖配置。前端开发服务器会自动读取根目录 `.env`，并使用其中的 `WEB_DEV_PORT` 和 `API_PROXY_URL` 把 `/api`、`/uploads` 代理到 Go 服务；Go 服务启动时也会自动加载同一份 `.env`。

演示管理员账号：`linmo@ideaops.local` / `demo`。
普通成员账号：`zhouning@ideaops.local` / `demo`。

主要配置项：

- `PORT`：监听端口，默认 `8080`；一体化二进制同时用它提供页面和 API。
- `WEB_DEV_PORT`：本地前端开发端口，默认 `3000`。
- `IDEAOPS_DB`、`IDEAOPS_UPLOAD_DIR`：本地数据库与上传目录。
- `IDEAOPS_JWT_SECRET`：JWT 签名密钥，生产环境必须更换。
- `CORS_ORIGIN`、`GIN_MODE`：API 跨域来源与 Gin 运行模式；同源部署时无需配置 CORS。
- `AI_API_URL`、`AI_API_KEY`、`AI_MODEL`：OpenAI 兼容 Chat Completions 配置；留空时使用本地回退分析。
- `DOC_JOB_INTERVAL`：定时文档任务间隔，默认 `24h`。
- `API_PROXY_URL`：仅 `pnpm dev` 使用的 Next.js 开发代理地址。
- `APP_PORT`：Docker Compose 对外端口，映射到容器内 `8080`。
- `GOPROXY`：`docker compose build` 使用的 Go 模块代理，默认 `https://goproxy.cn,direct`。

## Docker Compose

```bash
docker compose up --build
```

只有一个 `ideaops` 服务：`server/Dockerfile` 先用 Node 生成前端静态产物并拷入 `server/web/dist`，再用 Go 把它编译进二进制，最终镜像只包含 `alpine` 和单个可执行文件。不再需要 Nginx，也不需要独立的 Node 前端容器。

Compose 会自动读取根目录 `.env`，并通过 `env_file` 注入。`IDEAOPS_DB_CONTAINER` 和 `IDEAOPS_UPLOAD_DIR_CONTAINER` 用于指定容器内路径。访问 `http://localhost:${APP_PORT}`，默认即 `http://localhost`。SQLite 数据库与上传图片保存在 `ideaops-data` 卷中。

首次构建需要访问容器镜像仓库、npm 与 Go 模块源。生产环境请设置强随机 `IDEAOPS_JWT_SECRET`，并按需配置 AI 相关环境变量。

## API 入口

- `POST /api/auth/login`
- `GET /api/bootstrap`
- `POST /api/projects/`
- `PATCH /api/projects/{id}`
- `POST /api/projects/{id}/comments`
- `POST /api/projects/{id}/analyze`
- `POST /api/projects/{id}/documents`
- `GET|POST /api/admin/users`
- `PATCH /api/admin/users/{id}`
- `PUT /api/settings/webhook`
- `POST /api/settings/webhook/test`
- `PUT /api/settings/ai`
- `POST /api/uploads`
- `GET /api/admin/logs`
- `POST /api/admin/jobs/documents`

除健康检查与登录接口外，API 使用 `Authorization: Bearer <token>` 鉴权。
