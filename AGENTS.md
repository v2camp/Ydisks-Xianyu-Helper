# AGENTS.md

> 本文件只写规则：一条规则一句话，每句不超过 50 字。
> 命令放最前；多步骤流程与命令细节放在文末指针指向的文档里。
> 加规则的时机是 agent 连续两次做错同一件事；它不再需要这条规则时就删掉。

## 命令（仓库根目录执行）

```bash
# 提交前默认门禁：fmt、架构、契约、vet、lint、单测、注释
make check

# 开工前核对本机环境
bash scripts/guard-local-dev-env.sh

# 只跑与被改包相关的子集
go test ./internal/<包> -run TestName -v -count=1
```

- 编译、测试、vet 与覆盖率一律在本机执行。
- 本机 Go 版本不得低于 go.mod 的 go 指令版本。
- 严格对齐容器版本时加 GOTOOLCHAIN=go1.26.4 前缀。
- 网络受限时设置 GOPROXY=https://goproxy.cn,direct。
- 本机禁止并发跑多个 go 命令，避免缓存竞态。
- 本机产物输出到 /tmp 或 dist，不进源码树。
- 容器只用于镜像、浏览器与 Web UI 冒烟。
- 合并到 main 以本机门禁为准。

```bash
# 日常 Web UI 冒烟：本机 Chromium + 本地编译 server，零镜像零残留
make e2e-local

# 容器门禁：仅发布前或需验证镜像时用，必须在 worktree 内执行
sh scripts/compose-functional.sh build seed-sqlite
sh scripts/compose-functional.sh build webui-e2e-test
sh scripts/compose-functional.sh run --rm webui-e2e-test
```

- functional 栈只能通过 scripts/compose-functional.sh 执行。
- 手工拼 docker compose 命令会命中生产项目名，见 §2.6。

## 技术栈

Go 1.26 · golangci-lint v2.12.2（与 ci.yml 一致）· React + Vite · SQLite 与 PostgreSQL 双方言 · Playwright Chromium。

## 项目结构

| 位置 | 职责 |
|---|---|
| `cmd/` | server、tray、init-admin、dbverify 等入口 |
| `internal/` | 应用服务、平台协议、引擎、存储与传输层 |
| `frontend/` | React + Vite 源码 |
| `internal/webui/static` | 前端嵌入产物，随源码入库 |
| `tools/` | architecturecheck、commentlint、apicheck |
| `docs/skills/` | skill 源码，随仓库入库 |
| `scripts/` | compose-functional.sh、guard-local-dev-env.sh、link-skills.sh |

- 改 skill 只改 `docs/skills/`，发行目录软链由 `scripts/link-skills.sh` 生成。

- 完整入口与目录清单以 README §Development 为准。

## 0. 开工前

### 0.1 构建环境

- 磁盘余量低于 10Gi 时禁止启动 compose；先用 make docker-gc 回收。
- 部署镜像必须走 Dockerfile.debian13 的容器构建，本机 macOS 产物不进镜像。
- 需要 PostgreSQL 实测时用本机已运行实例加 TEST_POSTGRES_URL。
- 禁止为门禁启动数据库容器。
- 本机与容器的版本差异要在提交说明登记。

### 0.2 编译

- 编译命令以 README §Run from source 与 §Development 为准。
- cmd/tray 依赖桌面图形库，只在 macOS 本机构建。
- 交叉编译统一设 CGO_ENABLED=0 并按目标指定 GOOS 与 GOARCH。
- 依赖缓存用命名卷 ydisks-gomod 挂载，复用免重下。

### 0.3 必读文档

- 改包边界、API、数据库、前端或 CI 前，必须读总计划。
- 必须同时读架构依赖规则与注释标准两份文档。
- 涉及凭证、登录、引擎、账号或服务端链路时，追加读冻结规范。

| 文档 | 路径 |
|---|---|
| 重构总计划 | docs/architecture/refactoring-master-plan.md |
| 架构依赖规则 | docs/architecture/dependency-rules.md |
| 注释标准 | docs/architecture/comment-standard.md |
| 核心链路覆盖率 | docs/architecture/core-chain-coverage.md |
| 验证码冻结规范 | docs/slider-captcha-frozen-spec.md |

### 0.4 阶段制度

- 六阶段重构已全部完成，后续不再开启新阶段入口。
- 新工作按 §0.6 走 worktree，不再拆阶段或里程碑。

### 0.5 门禁

- 全部已启用门禁永久有效，前序阶段门禁不会回关。
- 禁止用白名单、基线或忽略路径绕过门禁。
- 禁止把门禁降级为仅告警。

### 0.6 任务工作流（worktree）

- 任务开始前必须新建 worktree，禁止在主工作区直接开发。
- 主工作区保持为部署工作区，用于构建镜像与 compose。
- worktree 放在 .worktree 目录下，该目录已被忽略。
- 同一任务期间不要跨 worktree 改同一个文件。
- 并行任务要先确认改动文件清单不重叠。
- 任务合并后用 git worktree remove 清理。

```bash
git worktree add ".worktree/<任务名>" -b "<分支名>"
cd ".worktree/<任务名>"
```

---

## 1. 编码中

### 1.1 架构与依赖

- 包依赖方向由 tools/architecturecheck 强制，规则源码即文档。
- 禁止新增架构违规，工具报错即失败，不加例外。
- cmd 只做配置、依赖装配、信号与生命周期，不写业务。
- 新用例必须走应用服务，处理器不加业务逻辑。
- 接口由使用方定义并保持最小。
- 禁止服务定位器与万能仓储接口。
- 必需依赖由构造函数注入并在 Start 前校验。
- 可变 setter 只用于可选运行时配置或隔离测试。
- internal/capability 是能力目录与访问策略的唯一实现点。
- 消费方必须先取 capability 放行决策，再执行用例。
- 禁止在传输层或 Agent 层复制权限判断。
- 跨消费方共用的用例契约放 internal/capability，单消费方专用的放包内。
- 跨仓库原子操作放在应用级工作单元之后。
- 新处理器禁止直接调用 BeginTx。

### 1.2 中文注释

- 新增或修改的声明都要中文语义注释，覆盖参数、字段与返回值。
- 注释写业务含义、单位、生命周期、归属、并发与敏感性约束。
- 禁止翻译标识符或复述语法，禁止占位注释。
- 行为或归属变化时，同一改动内更新注释。
- 生成代码、第三方代码与 webui 静态产物不做补录。

```bash
go run ./tools/commentlint -mode check -root .
npm --prefix frontend run comments:check
```

- 门禁只能证明注释存在并含中文，语义准确性由评审人与 agent 负责。
- 基线只覆盖历史存量，新建或语义已改的声明不得豁免。
- 注释禁止出现真实 Cookie、Token 或生产密钥。

### 1.3 HTTP API

- 新接口用 /api/v1 前缀，除非本次是兼容性修复。
- 新请求与响应使用具名 DTO，禁止匿名结构体与 map 契约。
- 禁止把数据库模型直接序列化为响应。
- 新失败使用统一错误信封与正确状态码。
- 禁止 HTTP 200 搭配 success 为假，禁止新增 detail、msg 或 error 别名。
- api/openapi.yaml 是版本化接口与健康检查的唯一契约源。

```bash
# 改接口三步：先改规范、重生成类型、跑契约检查
npm run api:generate --prefix frontend && make api-check
```

- 生成类型只读，特性适配器转成 UI 模型。

### 1.4 前端（React）

- 依赖方向固定为 app 到 features 到 shared，由 featureArchitecture.test.ts 强制。
- 特性禁止引用另一个特性的内部文件，shared 禁止引用 features。
- 组件禁止直接调用 fetch 或 axios，只有共享契约运行时可调用。
- 禁止把可推导的值放进 state。
- 用户触发的副作用放在事件处理器里，依赖不同的 effect 必须拆分。
- 新值依赖旧值时必须用函数式更新。
- 异步 effect 或请求要有取消与最新代次保护，防过期响应。
- 服务端数据、表单状态与瞬态 UI 状态必须分开。
- 重页面与重可选依赖按路由或特性懒加载。
- 新用户流程要有成功、失败、取消、切换与过期响应测试。
- 没有昂贵计算或稳定子属性理由就不要加 memo。
- 语义色只在 shared/ui/tokens.ts 定义，由 colorTokens.test.ts 强制。

### 1.5 数据库与多方言

- 不得向高层暴露新的裸 *sql.DB，改用窄仓储方法或显式工作单元。
- SQL 行结构、持久化模型、领域模型与 DTO 不得合并。
- 敏感度或归属不同的类型尤其禁止合并。
- 每次迁移保持两种方言的编号与最终 schema 一致。
- 数据库行为变更要有 SQLite 聚焦测试，有环境时补 PostgreSQL 回归。
- 禁止用全局变量或反射隐藏包循环。

### 1.6 并发与生命周期

- 后台协程必须有文档化的归属、Context 来源、取消路径与等待路径。
- Start 不得让半构造对象对外可见。
- 契约允许重复关停时 Stop 与 Close 必须幂等。
- 除文档化的归属规则外，由发送方关闭通道。
- 禁止持锁做不受控的网络、浏览器或用户等待 I/O。
- 并发类型要写明哪个锁保护哪些字段，以及允许的加锁顺序。

### 1.7 敏感数据

- 归属校验禁止读取或解密 Cookie、Token 与密码。
- 平台凭证与密码登录密钥用独立模型与专用仓储方法。
- 敏感持久化模型禁止序列化为 HTTP 响应，也禁止进入前端状态。
- 日志、通知、API 错误与测试输出禁止含明文凭证。
- 非协议强制时禁止跨慢外部 I/O 持凭证锁。

### 1.8 冻结项（滑块验证码）

行为契约以 docs/slider-captcha-frozen-spec.md 为准，此处只留受保护文件清单。

| 受保护文件 |
|---|
| `internal/browser/slider.go` |
| `internal/browser/slider_test.go` |
| `internal/browser/token_captcha.go` |
| `internal/browser/token_captcha_test.go` |
| `internal/browser/token_captcha_fallback.go` |
| `internal/browser/token_captcha_fallback_integration_test.go` |
| `internal/browser/token_captcha_orchestrator_test.go` |

- 未经本次任务明确授权，禁止改动其实现与测试。
- 禁止以格式化、去重、抽公共函数或升级 Playwright 之名绕过冻结。
- 禁止改其他文件以间接改变冻结行为。
- 授权时要同步更新实现、测试与冻结规范，并跑完其验证。
- 一次授权不构成后续任务的许可。

---

## 2. 验证

### 2.1 测试与覆盖率

- 新增或修改的确定性函数、分支与错误路径都要有聚焦测试。
- 优先用注入依赖、本地 httptest、内存数据库与本地 Playwright 页面。
- 覆盖率报告是验证产物，禁止提交。
- 禁止为提升百分比排除业务文件、降低阈值或弱化断言。
- 纯 React UI 组件不在业务覆盖率目标内，其行为留在被测的 Hook 与服务层。
- 未覆盖的业务代码要在清单登记并分类为确定性、仅环境或外部平台。
- 只有真实账号或不可用外部服务才允许跳过测试。

```bash
go test -coverprofile=/tmp/cover.out ./... \
  && go tool cover -func=/tmp/cover.out | tail -1
npm --prefix frontend run test:coverage
```

- 覆盖率声明要写清执行命令、是否启用浏览器集成开关与前后端百分比。

### 2.2 门禁命令

- make check 是默认门禁，等价于 fmt、架构、契约、vet、lint、单测、注释。
- 本机 golangci-lint 版本须与 ci.yml 指定值一致，禁止用更高版本替代。
- 本机未装 golangci-lint 时，在 worktree 目录补跑容器 go-lint。
- go fmt 会就地改写文件，提交前必须核对 git status。
- 格式收口不在 CI 校验内，须单开任务避免夹带。
- 单测命令加 -run TestName -v -count=1。
- 端到端验证用仓库脚本，不要手工拼命令。
- scripts 目录提供 full、functional 与 persistence 三套脚本。

### 2.3 边界与禁止事项

- 改冻结项文件、CI 工作流、compose 文件或 Dockerfile 前先问。
- 升级依赖、改公开 API 契约、删除测试前先问。
- 禁止用大阶段变更掩盖未完成分支或未验证行为。
- 禁止弱化、跳过或删除测试。
- 禁止重排或重命名无关代码，禁止升级无关依赖。
- 禁止删除覆盖率，禁止扩大兼容性白名单。
- 保留工作区中无关的改动。

### 2.4 核心链路回归门槛

- 任何改动提交前必须回归受影响包的单元测试并出具覆盖率。
- 核心链路清单、逐包基线与例外登记在 core-chain-coverage.md。
- 核心链路文件改动后，该文件语句覆盖率必须回到 100%。
- 核心链路新增代码必须与测试同批提交，禁止先提交后补测。
- 修缺陷必须先写一条能复现该缺陷的失败测试，并永久保留。
- 核心链路覆盖率回落即视为门禁失败，禁止合并。
- 例外只允许可证明不可达、仅外部环境、真实平台账号三类。
- 禁止用 t.Skip、build tag 或缩小断言来满足门槛。

```bash
# 必须显式列出全部链路包，否则跨包覆盖不会被统计
go test -count=1 -covermode=set -coverprofile=/tmp/cover-core.out \
  ./internal/automation ./internal/engine ./internal/adapter ./internal/db ./internal/xianyu/ws
```

### 2.5 UI 动线门禁

- 断言 React 挂载、路由停留且无控制台错误，不能只校验 HTTP 状态。
- 涉及前端路由、页面渲染或触发类型删改时必须跑，按场景二选一。
- 日常用 make e2e-local：本机 Chromium 加本地编译 server，零镜像零残留。
- 发布前用 make e2e-webui：验证基镜像内的服务端与界面。
- e2e-local 复用仓库产物，REBUILD=1 才重建；两者断言完全相同。
- 只有 e2e-webui 覆盖「镜像可构建」与「镜像内二进制」，它必须重建基镜像。
- 容器镜像用 make docker-gc 回收，rollback 只留最近 2 个。
- Chromium 缓存在 PLAYWRIGHT_BROWSERS_PATH，跨项目与 worktree 共享。
- 禁止把 BROWSER_CACHE 指向仓库内部，会污染工作区。
- 旧构建版本用 make browser-prune 回收；已装时安装幂等跳过。

### 2.6 Docker 项目名安全

- 部署根目录的 .env 设置了 COMPOSE_PROJECT_NAME=ydisks-xianyu-helper。
- 项目名优先级是 `-p` 高于 .env 环境变量，环境变量又高于文件顶层 name。
- 在部署根目录跑 functional 文件会命中生产项目名并重建生产容器。
- 2026-10-10 即因此删除生产 postgres，业务下线约 31 分钟。
- 只能通过 scripts/compose-functional.sh 执行 functional 栈，禁止手工拼命令。
- 该脚本用独立项目名 ydisks-xianyu-helper-functional 并拒绝部署根目录。
- 执行前用 `docker compose ls` 确认项目名，执行后核对生产容器未被改动。
- 看到 orphan 容器告警立即停止并排查项目名后再继续。
- 禁止对 functional 项目使用 --remove-orphans，会删掉生产容器。
- 止损要用同一项目名的 stop 或 down，终止外层 shell 不会停掉子进程。
- 生产容器被替换即为事故，先恢复再排查，不要继续跑门禁。

---

## 3. 提交与评审

### 3.1 提交颗粒度

- 一个任务含多个可独立验证的子任务时，必须拆成多条提交。
- 一条提交只做一件事，且该提交点自身可编译。
- 提交信息用中文，首行是类型加子任务简述。
- 正文写清改动点、为什么这样改、怎么验证。
- 新增测试与它测的改动放在同一条提交。

### 3.2 合并与适配器

- 任务完成后按 commit、merge、push 三步走。
- merge 使用 --no-ff，保留任务的整体边界。
- push 前先核实 remote 指向与推送权限。
- 兼容适配器保留到调用方迁移完且契约测试证明可删。

```bash
git merge --no-ff "<分支名>"
git push origin main
```

### 3.3 打 tag

- 改变对外行为契约、自动化执行语义或跨多包结构改动视为大的改进。
- 修复已在线上真实发生过的故障同样视为大的改进。
- 大的改进在合并后必须打 tag，tag 名带 -local 后缀。
- 打 tag 前确认已通过完整验证并记录回滚方式。

```bash
git tag -a "<版本>-local-<日期>" -m "<中文说明：解决了什么问题>"
```

---

## 4. 构建与发布

### 4.1 镜像与生产发布

- 构建、桌面打包与 CI 的完整步骤以 README 与 .github/workflows 为准。
- 替换本地镜像前先给旧镜像打 rollback 备份 tag。
- 备份 tag 必须在构建前打，构建会覆盖 local 指向。
- 本地构建必须传 APP_VERSION，否则 version 显示 dev。
- 重新发布前必须在账号管理停用全部已启用账号，避免触发平台风控。
- 部署完成并核对健康后，恢复原账号启用状态。
- 重启 compose 必须同时带主文件与 override 文件。

```bash
docker tag ydisks-xianyu-helper:local ydisks-xianyu-helper:rollback-<日期>
docker build -f Dockerfile.debian13 --build-arg APP_VERSION=<版本> -t ydisks-xianyu-helper:local .
docker compose -f compose.yml -f compose.override.yml up -d app
curl -s http://127.0.0.1:59188/health
```

### 4.2 桌面打包

- 桌面打包规则与各平台产物表以 README §Desktop packages 为准。
- 桌面包必须含匹配的 driver、Chromium 与 headless shell。
- 禁止在安装时添加系统 Chromium 包或下载第二个浏览器。
- 托盘退出前先停止服务，重启后等待健康检查通过。
- 桌面首次初始化在 127.0.0.1:59188 的 Web UI 完成。
- -init-admin 是运维与无头环境的兜底。

### 4.3 macOS 打包

- macOS 安装包必须用 packaging/macos/build-pkg.sh 构建。
- 禁止手工复制 Chromium 或 driver 到 dist。
- 打包前必须确认包内 runtime 能启动并通过健康检查。
- 无签名身份可出未签名 pkg，但必须告知未签名状态。

### 4.4 CI 与发布

- 禁止在 CI 中手工组装桌面包，一律走平台打包脚本。
- Linux 与 Docker 各架构必须用原生 runner，禁止 QEMU 或跨架构模拟。
- 全部架构的测试、Chromium 启动与健康检查通过前禁止发镜像清单。
- 正式构建通过审批后发版本标签、latest 与 sha 标签。

---

## 5. 仓库与文档

- 目录职责与运行时接线以 README 与 docs/architecture 为准。
- internal/webui/static 是入库产物，改前端源码后必须重建并单独提交。
- /mcp 是非业务协议端点，不进 OpenAPI 登记。
- MCP 管理接口用 /api/v1/mcp 前缀并登记进 OpenAPI。
- 生产账号恢复先走协议级续期，再要求扫码登录。
- 账号恢复禁止调用浏览器密码登录。
- 改动源码后要重建前端，保证嵌入产物最新。
- Vite 把后端路由代理到本地 59188，改路由前缀要同步 vite 配置。

### 5.1 唯一待办真相源（SDD）

- 未完成待办只登记在 docs/SDD.md，其它文档只写方案与证据。
- 开工前先读 SDD 取当前活跃档位与顺序。
- 状态变更与判定依据同一次改动内更新 SDD。
- SDD 四态：未开始、在树、已发布、已生效。
- 在树不等于已修好，必须在依据列写还差什么。
- 声称完成前确认 SDD 该项已发布或已生效。

---

## MCP 工具兜底顺序

- MCP 工具搞不定就改走后台 HTTP API，不让任务卡在工具上。
- 写入前先建一条并回读验证，再批量执行。
- 兜底交付后必须回头修工具契约，补契约测试。

---

## 砍价免拼与自动发货顺序（不可变业务规则）

所有自动化交易流程以 WebSocket 系统消息驱动；按订单状态扫描的调度器只作丢消息后的兜底，不得抢跑。

| 阶段 | 允许的动作 |
|---|---|
| 收到「我已小刀，待刀成」 | 只读账号的「自动免拼」开关，开启才调免拼；禁发卡、禁发货模板、禁确认发货 |
| 收到「我已成功小刀，待发货」 | 进入付款后发货规则，执行发卡或发货模板；免拼开关关闭不阻止本阶段 |
| 发卡或模板成功后 | 按「自动确认发货」开关调用普通确认发货接口 |

- 免拼不是确认发货的替代分支，砍价订单的确认发货仍走普通接口。
- 兜底任务只能按已持久化的阶段事实补齐未完成动作，不得调用免拼接口。
- 兜底重放前必须重新核对来源合法、订单仍为 `pending_ship`、归属账号与自动发货开关未变。
- 订单已取消、完成或已发货时取消旧运行。
- 订单事实缺失或外部结果不确定时停止重放并发送需人工处理通知。

---

## 沟通与进度

- 进度首句写结果与发现，过程放其后，多步任务标注当前步骤如 (3/7)。
- 声明完成须附证据：命令输出、文件路径或 URL；未运行的测试不得声称通过。
- 无法验证时写「已尝试但无法验证」并说明原因。
- 阻塞单独成条：阻塞点、影响、可选方案、需谁决定。
- 收尾给改了什么、怎么验证、证据、风险四项，不用填充词。

---

## 维护本文件

- 一条规则一句话，每句不超过 50 字，命令只放代码块。
- 规则只描述本项目自身的约束与流程，不写环境信息或外部项目引用。
- agent 连续两次做错同一件事才加规则，做对了就删掉那条。
- 模型升级后删掉对应规则重测，仍做对即视为死重。
- 能写成门禁、钩子或 linter 的规则优先交给自动化。
- 已被 README、docs/architecture 或门禁覆盖的规则只留指针。
- 改动规则要同步更新本文件，不留过期条目。
