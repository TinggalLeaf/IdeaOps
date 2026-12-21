<div align="center">

![IdeaOps](docs/image/ideaops-hero.png)

# IdeaOps

项目看板、GitHub 式仓库、设计文档流程、外包交付主流程、AI Agent、团队协作与企业微信通知。

[![Go](https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Next.js](https://img.shields.io/badge/Next.js-16-111111?logo=next.js)](https://nextjs.org/)
[![SQLite](https://img.shields.io/badge/SQLite-WAL-003B57?logo=sqlite)](https://www.sqlite.org/)

</div>

## 简介

IdeaOps 是面向工程团队的自托管项目协作系统。Next.js 静态页面通过 `go:embed` 内嵌到 Go 服务，页面、API 和上传文件由同一进程提供。

### 核心能力矩阵

| 模块 | 已实现能力 | 工程价值 |
| --- | --- | --- |
| 📊 总览驾驶舱 | 指标、流水线、健康度、动态、标签、团队参与度 | 快速发现项目风险与协作堵点 |
| 🧩 自定义布局 | 三列默认布局、拖拽排序、跨列移动、本地保存 | 不同角色可组织自己的工作台 |
| 📋 项目看板 | 看板、横排、竖排、紧凑网格、工程表格 | 项目多少都有合适的浏览密度 |
| 🎨 设计阶段流程 | 设计文档独立版本、评审模板评论、AI 自动更新、一键转入正式开发 | 设计评审与正式开发分离，定稿可追踪 |
| 🚚 外包交付主流程 | 需求基线、里程碑、交付快照、客户验收、变更单、测试证据 | 从需求到验收的全链路可验证、可追责 |
| 🗂️ 项目仓库 | README、文件树、目录导航、文件编辑、空文件夹 | 工程资料按熟悉的方式维护 |
| 🤖 AI Agent | AnySearch 检索、网页读取、项目文件操作、6 轮工具循环 | AI 能查资料，也能完成实际文件任务 |
| 🛡️ AI 执行审批 | 需求拆解与测试用例默认草稿，人工批准后生效 | 人是决策核心，AI 结果可控 |
| 💬 评论治理 | 作者修改/删除、管理员全权、软删除、版本 Diff | 讨论可追踪、可审计、可回顾 |
| 👥 多团队 | 用户多团队分配、角色保留、负责人保护 | 适应跨团队工程组织 |
| ⏱️ 文档调度 | 系统/团队/项目三级 Cron 继承 | 统一管理与项目个性化兼顾 |
| 💼 企业微信 | 15 类事件、模板卡片、Markdown V2、团队覆盖 | 推送更丰富、更易读、更及时 |
| 🔐 安全审计 | JWT、bcrypt、权限校验、图形验证码、登录限流、操作日志、密码变更撤会话 | 关键操作可验证、可追责 |

## 界面

以下截图均使用虚构测试数据。

<details>
<summary>总览驾驶舱</summary>

![总览驾驶舱](docs/image/overview-dashboard.png)

</details>

<details>
<summary>项目看板</summary>

![项目看板](docs/image/board-kanban.png)

</details>

<details>
<summary>设计文档</summary>

![设计文档](docs/image/design-document.png)

</details>

<details>
<summary>交付管理</summary>

![交付管理](docs/image/delivery-panel.png)

</details>

<details>
<summary>客户验收工作台</summary>

![客户验收工作台](docs/image/acceptance-workbench.png)

</details>

<details>
<summary>项目仓库</summary>

![项目仓库](docs/image/project-repository.png)

</details>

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

### 设计阶段流程

- 项目默认进入**设计阶段**，维护独立的设计文档（版本 `d0.x`），与正式项目文档完全分开。
- 设计阶段评论区提供评审模板：新增功能 / 修改功能 / 移除功能 / 可行性分析 / @AI 询问。
- AI 根据讨论自动更新设计文档（独立 Prompt，可在设置中配置）。
- 「转入正式开发」需负责人确认：设计文档锁定，定稿自动迁移为首个正式项目文档（`v0.1`）。
- 创建项目时也可选择跳过设计流程，直接创建为正式项目。

### 外包交付主流程

```text
需求录入 → AI 拆解 → 人工确认 → 开发执行 → 测试验证 → 生成交付包
→ 客户验收/驳回 → 需求变更 → 再次交付 → 项目归档
```

阶段随关键动作自动流转，项目页交付管理面板实时展示进度。

- **需求与验收标准**：需求条目含 P0–P4 五级优先级与可验证的验收条件；修改自动生成新版本并支持行级 Diff，确认后成为需求基线。

  | 等级 | 含义 |
  | --- | --- |
  | P0 | 致命 · 立即处理 |
  | P1 | 严重 · 尽快处理 |
  | P2 | 中等 · 按计划优先处理（默认） |
  | P3/P4 | 较低或可排期 |

- **里程碑与交付物**：阶段计划含截止日期与逾期标记；交付包对整个仓库做不可变文件快照，自动版本号 `v1.0`、`v1.1`…
- **客户验收工作台**：独立 `/acceptance` 页面。项目按邮箱添加客户后，客户可在线预览交付快照、通过或驳回（驳回必填意见）、跟踪整改进度；驳回自动驱动需求变更阶段。
- **需求变更单**：记录变更原因、工作量、费用与工期影响，双方确认后生效（发起人不能批准自己的变更单）；有驳回或变更历史后，下一次交付自动记为"再次交付"。
- **测试与验收证据**：用例可手工添加或由 AI 生成；记录通过/失败、日志与截图，失败可登记修复；存在未修复失败测试时前后端双重禁止生成交付包。
- **AI 执行审批**：AI 拆解需求与生成测试用例的结果默认是草稿，工作区可开启人工审批，批准后一次性写入需求、任务与用例。

### 评论与权限

| 操作 | 评论作者 | 团队成员 | 团队负责人 | 全局管理员 |
| --- | --- | --- | --- | --- |
| 发布评论 | ✅ | ✅ | ✅ | ✅ |
| 修改自己的评论 | ✅ | ❌ | ❌ | ✅ 全部 |
| 删除自己的评论 | ✅ 软删除 | ❌ | ❌ | ✅ 全部 |
| 删除 AI 回复 | ❌ | ❌ | ✅ | ✅ |
| 查看修改历史 | ✅ | ✅ | ✅ | ✅ |
| 查看已删除内容 | ❌ | ❌ | ❌ | ✅ |
| 查看已删除历史 | ❌ | ❌ | ❌ | ✅ |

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
- 文档版本更新、设计文档更新、转入正式开发、项目删除。
- 需求录入与交付包生成、客户验收通过/驳回、需求变更单、AI 草稿待审批。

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

- [开发与部署指南](docs/DEVELOPMENT.md)：环境配置、开发、测试、Docker、API、发布流程和项目结构。
- [错误与故障排查](docs/TROUBLESHOOTING.md)：启动、AI、AnySearch、企业微信和数据库问题。
