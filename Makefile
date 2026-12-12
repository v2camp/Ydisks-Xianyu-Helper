# Ydisks-Xianyu-Helper 常用命令入口。详见各 target 注释。

GO ?= go
GOLANGCI_LINT ?= golangci-lint
# BROWSER_CACHE 是 Playwright 浏览器二进制目录；安装与测试都经
# PLAYWRIGHT_BROWSERS_PATH 指向它，两端必须同值，否则装了也找不到。
# 默认沿用 shell 里的 PLAYWRIGHT_BROWSERS_PATH（由 ~/.zshenv 机器级指定），
# 本仓库于是与其它前端项目、其它 worktree 共用同一份缓存，不重复下载。
# 未设置时回落到 Playwright 的 macOS 默认缓存目录。
# 可用 make ... BROWSER_CACHE=/path 覆盖；禁止指向仓库内部，见 browser-cache 的校验。
BROWSER_CACHE ?= $(if $(strip $(PLAYWRIGHT_BROWSERS_PATH)),$(PLAYWRIGHT_BROWSERS_PATH),$(HOME)/Library/Caches/ms-playwright)

.PHONY: build build-int build-browser-install build-tray test test-server test-server-race test-multidb test-int vet lint architecture api-generate api-check cover cover-browser cover-frontend tidy frontend frontend-build fmt comments browser-cache browser-prune e2e-local e2e-webui docker-gc check

## build: 编译 server（默认，跳过 integration build tag）
build:
	$(GO) build ./cmd/server

## build-browser-install: 编译独立的 Chromium 安装辅助程序
build-browser-install:
	$(GO) build ./cmd/browser-install

## build-tray: 编译 Windows/macOS 菜单栏控制器（需在目标桌面系统上编译）
build-tray:
	$(GO) build ./cmd/tray

## build-int: 带 integration tag 编译（含 browser 包，需要 Chromium 环境）
build-int:
	$(GO) build -tags integration ./...

## test: 跑全部单元测试（默认跳过 browser 集成包）
test:
	$(GO) test ./...

## test-server: 跑 HTTP server 全量单元测试
test-server:
	$(GO) test ./internal/server

## test-server-race: 跑已验证的 server 生命周期与凭证并发 race 子集
test-server-race:
	$(GO) test -race ./internal/server -run 'TestRun_|TestPublishWorkerTrackingWaitsForCompletion|TestPublishRecoveryLifecycleStopsBeforeWorkerWait|TestUpdateRunningCookieWakesCredentialBlockedAutomationWithoutManager|TestSetCookieStatusWaitsForCredentialTransition|TestDeleteCookieRechecksOwnershipInsideCredentialLock'

## test-multidb: 严格执行 SQLite、PostgreSQL 双方言回归；缺少外部 URL 时明确失败
test-multidb:
	@test -n "$${TEST_POSTGRES_URL:-}" || (echo '缺少 TEST_POSTGRES_URL，无法执行 PostgreSQL 实测' >&2; exit 2)
	REQUIRE_MULTIDB=1 $(GO) test ./internal/db -run '^TestMultiDB_' -v -count=1

## test-int: 带 integration tag 跑测试（含 browser，需 Chromium）
test-int:
	$(GO) test -tags integration ./...

## vet: go vet
vet:
	$(GO) vet ./...

## lint: golangci-lint（需先安装：brew install golangci-lint 或见 README）
lint:
	$(GOLANGCI_LINT) run ./...

## architecture: 按总计划当前阶段启用完整架构规则目录中的对应门禁
architecture:
	$(GO) run ./tools/architecturecheck

## api-generate: 从 OpenAPI 唯一契约源生成只读 TypeScript transport 类型
api-generate:
	npm run api:generate --prefix frontend

## api-check: 校验 OpenAPI 规范、版本化路由登记和生成 TypeScript 产物漂移
api-check:
	npm run api:check --prefix frontend
	$(GO) run ./tools/apicheck
	$(GO) test ./internal/server -run '^TestOpenAPIRoutesMatchRouter$$' -count=1
	$(GO) test ./internal/server -run '^TestOpenAPIOperationsHaveContractScenarios$$' -count=1
	$(GO) test ./internal/server -run '^TestOpenAPISuccessContractCoverage$$' -count=1
	$(GO) test ./internal/server -run '^(TestOpenAPIPasswordLoginDisabledOperations|TestDownloadItemPublishBatchResultExportsRows|TestChatEventDTOUsesFrontendContract|TestChatWebSocketStreamsOnlyAuthenticatedAccountEvents)$$' -count=1

## cover: 生成覆盖率报告
cover:
	$(GO) test -coverprofile=cover.out ./... && $(GO) tool cover -func=cover.out | tail -1

## cover-browser: 在本地 Chromium 可用时补齐浏览器页面与 CDP 集成覆盖率
cover-browser:
	RUN_BROWSER_INTEGRATION=1 $(GO) test -coverprofile=cover-browser.out ./internal/browser && $(GO) tool cover -func=cover-browser.out | tail -1

## cover-frontend: 生成前端 V8 覆盖率报告（文本、JSON 摘要和 HTML）
cover-frontend:
	npm run test:coverage --prefix frontend

## fmt: 格式化所有 Go 源码
fmt:
	$(GO) fmt ./...

## tidy: 整理 go.mod
tidy:
	$(GO) mod tidy

## frontend: 安装依赖并构建前端到 internal/webui/static/
frontend:
	cd frontend && npm ci && npm run build

## frontend-build: 只重建前端产物，不重装依赖（日常循环用；依赖缺失时先跑 make frontend）
frontend-build:
	npm --prefix frontend run build

## comments: 严格检查 Go 与 TypeScript/TSX 声明的中文语义注释和模板债务
comments:
	$(GO) run ./tools/commentlint -mode check -root .
	node frontend/scripts/check-comments.mjs --mode check --root frontend

## e2e-webui: 发布前门禁：容器内真实 Chromium 冒烟，验证基镜像里的服务端与界面能跑通
## 基镜像 ydisks-xianyu-helper:functional 提供被测服务端与界面，不重建就会拿旧快照跑。
## 必须在 worktree 目录下执行：compose-functional.sh 会拒绝在部署根目录运行功能栈。
## 一次约新增 5.5GB 镜像与缓存；日常开发改用 make e2e-local，测完用 make docker-gc 回收。
e2e-webui:
	sh scripts/compose-functional.sh build seed-sqlite
	sh scripts/compose-functional.sh build webui-e2e-test
	sh scripts/compose-functional.sh run --rm webui-e2e-test
	@echo "[提示] 本次已占用约 5.5GB 镜像与缓存；回收请执行 make docker-gc"

## browser-cache: 显示 Chromium 缓存位置、当前 driver 需要的构建号与就绪状态
## 路径取自 BROWSER_CACHE，默认等于 PLAYWRIGHT_BROWSERS_PATH，跨项目与 worktree 共享。
## 已装时安装是幂等的；会触发重新下载的只有：升级 playwright-go、删掉该目录、改指向。
browser-cache:
	@sh scripts/browser-cache.sh describe "$(BROWSER_CACHE)" "$(CURDIR)"

## browser-prune: 列出缓存内每个构建版本与占用；DROP=<构建号,...> 时删除指定版本
## 不带 DROP 严格只读。其它前端项目可能仍在用旧构建号，删除前先用 make browser-cache 对照。
## 先加 DRY_RUN=1 看将删清单，例如 make browser-prune DROP=1181 DRY_RUN=1。
browser-prune:
	@DROP="$(DROP)" DRY_RUN="$(DRY_RUN)" sh scripts/browser-cache.sh prune "$(BROWSER_CACHE)" "$(CURDIR)"

## e2e-local: 日常开发默认用：本机 Chromium + 本地编译 server，零镜像、零残留
## 断言与 e2e-webui 完全相同（登录、12 个路由、抽屉流转、权限门禁、控制台错误）。
## 唯一不覆盖的是「镜像可构建」与「镜像内二进制」，那两项归 e2e-webui 与 CI。
## 默认直接用仓库内的前端产物：Vite 构建会先清空 internal/webui/static，中断即留半删目录。
## 改过前端源码后用 REBUILD=1 重建，重建会改动入库产物，跑完自行决定提交或还原。
## 首次运行会下载 Playwright driver（约 128MB）与浏览器（约 539MB）；已装则幂等跳过。
## 安装必须前置：测试内初始化预算仅 45 秒，容纳不下首次下载。
e2e-local:
	@sh scripts/browser-cache.sh check "$(BROWSER_CACHE)" "$(CURDIR)"
	@if [ "$(REBUILD)" != "1" ]; then \
		git diff --quiet -- frontend/ || { echo "[FAIL] frontend/ 有未提交改动：产物可能过期，先提交或改用 REBUILD=1"; exit 1; }; \
	fi
	@if [ "$(REBUILD)" = "1" ]; then npm --prefix frontend run build; fi
	PLAYWRIGHT_BROWSERS_PATH="$(BROWSER_CACHE)" $(GO) run ./cmd/browser-install
	$(GO) build -o /tmp/xianyu-server-e2e ./cmd/server
	RUN_WEBUI_E2E=1 E2E_SERVER_BIN=/tmp/xianyu-server-e2e PLAYWRIGHT_BROWSERS_PATH="$(BROWSER_CACHE)" $(GO) test ./internal/browser -run TestWebUISmokeAdminFlow -v -count=1

## docker-gc: 回收本机 Docker 磁盘；只动 rollback 镜像与构建缓存，不碰运行中容器与生产镜像
## 默认保留最近 2 个 rollback 镜像；KEEP=N 调整保留数，DRY_RUN=1 只打印不删除。
docker-gc:
	KEEP="$(KEEP)" DRY_RUN="$(DRY_RUN)" sh scripts/docker-gc.sh

## check: 本地提交前全套检查（fmt + vet + lint + test）
## 真实浏览器 Web UI 冒烟默认走 make e2e-local；发布前或需验证镜像时走 make e2e-webui
check: fmt architecture api-check vet lint test comments
