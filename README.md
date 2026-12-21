<div align="center">

![IdeaOps](docs/image/ideaops-hero.png)

# IdeaOps

项目看板、GitHub 式仓库、AI Agent、团队协作与企业微信通知。

[![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-16-111111?logo=next.js)](https://nextjs.org/)
[![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?logo=sqlite)](https://www.sqlite.org/)

</div>

## 简介

IdeaOps 是面向工程团队的自托管项目协作系统。Next.js 静态页面通过 `go:embed` 内嵌到 Go 服务，页面、API 和上传文件由同一进程提供。

主要能力：

- 总览指标、项目健康度、阶段分布、团队动态。
- 可拖拽编辑的三列总览布局，本地保存。
- 看板、横排、竖排、紧凑网格和工程表格。
- README、文件树、目录导航、文件与文件夹管理。
- `@AI` 评论回复、AnySearch 检索、项目文件操作。
- 评论修改、软删除、版本 Diff 和管理员审计。
- 用户多团队分配、角色保留和负责人保护。
- 系统/团队/项目三级文档 Cron 继承。
- 企业微信 `template_card + markdown_v2` 组合推送。

## 界面

以下截图均使用虚构测试数据。

### 总览驾驶舱

![总览驾驶舱](docs/image/overview-dashboard.png)

### 项目看板

![项目看板](docs/image/board-kanban.png)

### 项目仓库

![项目仓库](docs/image/project-repository.png)

## 架构

![系统架构](docs/image/architecture.svg)

| 层级 | 实现 |
| --- | --- |
| 前端 | Next.js 16、React、TypeScript |
| 后端 | Go 1.23、Gin、JWT、任务调度 |
| 数据库 | SQLite + WAL |
| AI | OpenAI 兼容 Chat Completions、工具调用 |
| 检索 | AnySearch Streamable HTTP MCP |
| 通知 | 企业微信 `template_card`、`markdown_v2` |
| 部署 | 单 Go 二进制或 Docker Compose |

## 功能说明

### 总览与看板

- 总览卡片可拖拽排序、跨列移动、取消和恢复默认。
- 项目全景支持分类、横排、紧凑和列表视图。
- 看板支持五种布局、标签筛选、阶段拖拽和布局记忆。
- 实时动态固定高度，消息在卡片内部滚动。

### 项目仓库

- 自动生成 `README.md`。
- 文件夹优先、层级辅助线、展开/收起图标。
- Markdown 预览、代码查看、文件编辑和递归删除。
- AI 文档写入 `docs/ARCHITECTURE.md`。
- 拒绝绝对路径、`..`、反斜杠和空字节。

### 评论与权限

- 作者可修改和删除自己的评论，管理员可管理全部评论。
- 修改保留逐版本 Diff，显示 ✏️ 已修改。
- 删除采用软删除，显示 🗑️ 已删除。
- 普通团队成员可查看修改历史。
- 已删除内容及其历史仅管理员可见。
- AI 不读取评论历史或已删除评论。

### AI Agent

![AI Agent 工作流](docs/image/agent-flow.svg)

支持工具：

| 工具 | 用途 |
| --- | --- |
| `anysearch_search` | 搜索网页与文档 |
| `anysearch_extract` | 读取网页正文 |
| `project_list_files` | 获取项目文件树 |
| `project_read_file` | 读取项目文件 |
| `project_write_file` | 新建或覆盖项目文件 |
| `project_create_folder` | 创建目录及上级目录 |
| `project_delete_path` | 删除文件或目录 |

Agent 仅在评论明确包含 `@AI` 时运行，最多执行 6 轮工具调用。文件操作限定在当前项目内，并记录触发用户与审计日志。AnySearch 密钥由管理员在后台配置，不回传浏览器。

### 自动文档 Cron

![Cron 继承](docs/image/cron-inheritance.svg)

```text
项目设置 > 团队设置 > 系统设置
```

项目留空继承团队，团队留空继承系统。每个项目独立计算执行时间。

### 企业微信

![企业微信组合卡片](docs/image/wecom-card.svg)

支持订阅：

- 新建项目、任意阶段变化、成员评论。
- AI 分析完成、评分变化、AI 回复。
- 文档版本更新、项目文件变更。

模板卡片展示摘要、评分、团队属性和详情入口；Markdown V2 展示表格、列表、引用、代码块和完整 AI 回复。全局与团队配置可分别设置。

## 快速开始

```bash
cp .env.example .env
# 配置管理员和 IDEAOPS_JWT_SECRET
make build
make run
```

访问：http://localhost:8080

本地测试账号：`test@test.com` / `testtest`。

## 测试

```bash
make test
cd ideaops-web && pnpm exec tsc --noEmit
cd ideaops-web && pnpm build:static
```

## 文档

- [开发与部署指南](docs/DEVELOPMENT.md)：环境配置、开发、测试、Docker、API 和项目结构。
- [错误与故障排查](docs/TROUBLESHOOTING.md)：启动、AI、AnySearch、企业微信和数据库问题。
