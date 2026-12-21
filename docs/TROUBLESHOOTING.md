# IdeaOps 错误与故障排查

## 🛠️ 故障排查

### 首次启动提示需要管理员配置

```text
首次启动需要设置 IDEAOPS_ADMIN_EMAIL 和 IDEAOPS_ADMIN_PASSWORD
```

在 `.env` 中补齐管理员邮箱、至少 8 位密码和 JWT 密钥，然后重启。

### 页面提示无法连接 API

1. 检查后端是否在 `8080` 端口运行。
2. 分别开发时检查 `API_PROXY_URL`。
3. 检查登录会话是否过期，重新登录。
4. 查看浏览器 Network 中 `/api/bootstrap` 响应。

### AI 工具调用返回 schema 错误

确保后端为最新构建。无参数工具的 `required` 必须输出为 `[]`，不能是 `null`。

### AI 回复没有针对当前评论

当前实现已使用独立评论任务和完整项目上下文。检查模型是否支持工具调用，以及管理员是否开启 `@AI 评论回复`。

### AnySearch 无法使用

- 检查管理员后台 AnySearch API Key。
- 检查模型是否支持 OpenAI tools/function calling。
- 检查服务是否能访问 `https://api.anysearch.com/mcp`。
- 在 AI 任务记录中查看真实错误，不生成回退结果。

### 企业微信表格显示为纯文本

请使用最新企业微信客户端。Markdown V2 在旧版本客户端会降级为纯文本；模板卡片仍可用于快速浏览摘要与评分。

### 数据库需要备份

停止服务后备份以下路径：

```text
data/ideaops.db
data/ideaops.db-shm
data/ideaops.db-wal
data/uploads/
```
