# 安装与接入指南：把闲鱼助手开放为 MCP 服务

本指南面向接入方管理员，覆盖从服务启动到客户端连通的完整动线。按 1→6 顺序执行；排错看第 7 节。

术语消歧：本文的「MCP 服务」指**入站**服务——让外部 AI 客户端（Harness）调用本系统。AI 设置页的「外部 MCP 工具」（设置键 `mcp.servers`）是**出站**客户端配置，让本系统去连别人的 MCP 服务器，两者方向相反、互不影响，不要混淆。

## 1. 启动服务并确认健康

三种部署形态任选其一，端口统一为 `59188`。

容器部署（推荐，含 PostgreSQL 与健康检查）：

~~~bash
cd Ydisks-Xianyu-Helper
# 在 .env 设置 XIANYU_ADMIN_PASSWORD 后
docker compose up -d
docker compose ps
curl -fsS http://127.0.0.1:59188/health
~~~

源码运行（需 Go 1.26.4、Node.js 24、Chromium 系统依赖）：

~~~bash
git clone https://github.com/Christ9038/Ydisks-Xianyu-Helper.git
cd Ydisks-Xianyu-Helper
npm --prefix frontend ci
npm --prefix frontend run build
go run ./cmd/server -db data/xianyu_data.db -addr 127.0.0.1:59188
~~~

首次启动无管理员时用无头初始化：`go run ./cmd/server -init-admin -db data/xianyu_data.db -admin-password '<强密码>'`。

桌面包（Windows 服务 / macOS LaunchAgent / Linux systemd）自带后端与浏览器，装后直接访问 `http://127.0.0.1:59188`。`/health` 返回 status、database、version、commit、build_time。

关键事实：前端在构建期用 `go:embed` 嵌入，改前端后必须重新 `npm run build` 并重启 Go 服务；先构建再启动。

## 2. 在页面启用 MCP 服务

登录 Web UI（管理员密码即第 1 步配置的 `XIANYU_ADMIN_PASSWORD`），进入「Agent 中心」页的「对外 MCP 服务（入站）」卡片：

1. 打开「启用 MCP 服务」。
2. 确认「工具开放档位」：默认只开核心档（66 个）与发布档（8 个），按需档（25 个）与受限档（31 个）默认关闭。关闭的工具在 `tools/list` 中不存在，也无法被调用；切换后立即生效。
3. 点击「生成令牌」，**立即复制**弹出的一次性明文——刷新或关闭页面后无法再次查看，服务端只保存 SHA-256 哈希。
4. 复制页面给出的 Harness 配置示例。

启用状态、网络策略与档位开关在下一次请求立即生效，无需重启服务。服务端档位是能力上限，客户端工具开关是在上限内进一步收敛；被服务端关闭的工具不会出现在客户端列表里。生成令牌走 `POST /api/v1/mcp/token`，吊销走 `DELETE /api/v1/mcp/token`；轮换新令牌后旧令牌保留 24 小时宽限，吊销立即生效。

无头 / 容器环境可用环境变量引导令牌 `XIANYU_MCP_TOKEN` 跳过页面生成：该令牌仅从进程环境读取，不落库、不写日志；删除后需改回页面生成的持久化令牌。两种令牌都受 Bearer 常量时间比对与来源 IP 失败限流保护（5 分钟窗口内 20 次失败后短暂封禁）。

## 3. 确认端点可达

端点固定为 `http://<host>:59188/mcp`，与 Web 界面共用同一端口，**不新开监听端口**。未启用或无有效令牌时 `/mcp` 对外返回 404，不暴露端点存在性——这是设计行为，不是故障。

Bearer 鉴权最小验证（把 `<令牌>` 换成第 2 步复制的明文）：

~~~bash
curl --noproxy '*' -sS http://127.0.0.1:59188/mcp \
  -H 'Authorization: Bearer <令牌>' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
~~~

连通标志：返回 JSON-RPC 结果且 `result.tools` 非空；先看 `system_ping` 与 `auth_whoami` 自检。若客户端在本机且配置了 HTTP 代理，`curl` 必须加 `--noproxy '*'`，否则代理会拦截本机请求造成假失败。

## 4. 配置 AI 客户端连接

不同客户端的配置入口不同，但协议参数一致。核心三要素：URL `http://127.0.0.1:59188/mcp`、请求头 `Authorization: Bearer <令牌>`、传输类型 Streamable HTTP。

通用配置片段（多数基于 MCP 的客户端接受 `mcpServers` 结构）：

~~~json
{
  "mcpServers": {
    "ydisks-xianyu-helper": {
      "url": "http://127.0.0.1:59188/mcp",
      "headers": { "Authorization": "Bearer <生成的令牌>" }
    }
  }
}
~~~

在客户端中：

1. 填入上述配置，令牌用第 2 步复制的明文，不要写进会被提交的文件。
2. 重启客户端让其重读配置。
3. 在会话中执行一次 `tools/list`，应看到 130 个工具；随后可用内置提示 `daily_inspection` 做首次冒烟。
4. 令牌明文只用于客户端配置；服务端审计接口 `mcp_audit_list` 永不回显令牌。

## 5. Docker 与跨机访问

容器默认通过回环地址暴露；跨机访问需同时满足两点：

1. 把容器 `59188` 端口映射到宿主机可达地址（compose 已配置；自行部署时用 `-p 59188:59188`）。
2. 在「Agent 中心」打开「允许非本机访问」，并把客户端 URL 的 `127.0.0.1` 换成宿主机的可达 IP。

安全边界：默认只放行回环地址；打开「允许非本机访问」后，局域网内任何持有令牌的调用方都能执行全部管理能力。建议只在可信内网使用，或经反向代理附加一层鉴权；不要把 `/mcp` 直接映射到公网。

## 6. 能力边界（接入前必读）

以固定管理员身份执行，等价于管理员在 Web 端操作，不区分调用方用户。以下能力在 MCP 中**永不提供**：Cookie/Token/密码/加密 metadata 的读写、二维码与密码登录、会话登录登出、管理员初始化与改密、明文卡密与完整卡密数据读取、滑块验证码与浏览器参数设置、商品/订单导入的停用兼容入口。

所有工具遵从管理员全局配置的不变规则；破坏性工具（发送、发货、删除、整表覆盖、中止等）必须显式传 `confirm=true` 才执行；结果不确定（`needs_review`）的动作禁止自动重试，必须先人工核对。详见 `safety-and-conventions.md`。

## 7. 排错对照

| 现象 | 原因与处置 |
| --- | --- |
| `/mcp` 返回 404 | 服务未启用，或无有效令牌；回页面确认开关与令牌状态。 |
| 401 | 令牌错误、缺失或已吊销；重新生成并更新客户端配置。注意令牌明文只在生成响应出现一次。 |
| 429 | 同一来源鉴权失败次数超阈值被短暂封禁；等待窗口结束，核对令牌后重试。 |
| 403 | 非本机来源且未打开「允许非本机访问」；开启开关或改用回环地址。 |
| 客户端报「工具不存在」 | 该工具未在危险等级表登记，注册阶段被跳过；核对服务端版本与客户端缓存。 |
| 本机 `curl` 不通但服务在听 | HTTP 代理拦截；`curl` 加 `--noproxy '*'`。 |
| 配置改了不生效 | 启用状态即时生效无需重启；但若改了前端资源需重新构建并重启服务。 |
| 调用成功但结果不确定 | 检查返回是否标记 `needs_review`；禁止自动重放，转人工核对。 |
| 每次调用都被要求 confirm | 工具为破坏性，属预期；确认影响后显式传 `confirm=true`。 |
