package browser

// TestWebUISmokeAdminFlow 用真实 Chromium 打开 Web UI 并逐页冒烟，
// 覆盖初始化管理员、登录与关键页面渲染，捕获页面白屏与控制台错误类回归。

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"

	"xianyu-go/internal/db"
)

// e2eAdminPassword 是 e2e 冒烟流程初始化管理员时设置的密码。
const e2eAdminPassword = "e2e-admin-pw"

// e2eMemberUsername 是非管理员账号的用户名，用于验证普通用户动线与管理员门禁。
const e2eMemberUsername = "member"

// e2eMemberEmail 是非管理员账号的邮箱；用户表要求邮箱唯一且非空。
const e2eMemberEmail = "member@example.com"

// e2eMemberPassword 是非管理员账号的登录密码，写入数据库前由仓储层做 bcrypt 哈希。
const e2eMemberPassword = "e2e-member-pw"

// e2eDashboardPath 是仪表盘路由，既作为普通用户的落地页，也是管理员门禁改写后的目标地址。
const e2eDashboardPath = "/app/dashboard"

// e2eBaseURL 是 e2e 常驻 server 的进程内访问地址，测试浏览器与健康探测共用。
const e2eBaseURL = "http://127.0.0.1:59188"

// e2eHealthTimeout 是 server 就绪探测的最长等待时间，覆盖编译产物冷启动与数据库迁移。
const e2eHealthTimeout = 20 * time.Second

// e2eNavigateTimeout 是每个页面从导航到可断言状态的等待上限。
const e2eNavigateTimeout = 10 * time.Second

// runE2EServerOnce 用指定数据库执行一次 -init-admin 初始化后退出；输出保留以便失败诊断。
func runE2EServerOnce(t *testing.T, serverBin, dbPath string) {
	t.Helper()
	// initCmd 是一次性的管理员初始化子进程，初始化完成后立即退出、不监听端口。
	initCmd := exec.Command(serverBin, "-db", dbPath, "-init-admin", "-admin-password", e2eAdminPassword)
	// initOutput 捕获初始化子进程的标准输出与错误输出，失败时用于定位原因。
	var initOutput bytes.Buffer
	initCmd.Stdout = &initOutput
	initCmd.Stderr = &initOutput
	// initErr 保存初始化子进程的退出错误，任何非零退出都视为初始化失败。
	initErr := initCmd.Run()
	if initErr != nil {
		t.Fatalf("初始化管理员失败: %v\n输出:\n%s", initErr, initOutput.String())
	}
}

// seedE2EMemberUser 直接向 e2e 独立数据库写入一个普通用户，补齐产品没有注册/建用户接口的空缺。
// 调用时机必须是 -init-admin 完成建表之后、常驻 server 启动之前，此时库里只有管理员账号。
func seedE2EMemberUser(t *testing.T, dbPath string) {
	t.Helper()
	// ctx 限定本次建账号的数据库操作时长；目标库是 t.TempDir() 下的本地 SQLite，无需长超时。
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// conn、dialect、openErr 是连接池、方言与打开失败原因；db.Open 内部自带幂等迁移。
	conn, dialect, openErr := db.Open(ctx, "sqlite://"+dbPath)
	if openErr != nil {
		t.Fatalf("打开 e2e 数据库失败: %v", openErr)
	}
	defer func() { _ = conn.Close() }()
	// store 是仓储聚合，这里只用 Users，避免在测试里重复拼 SQL 与密码哈希。
	store := db.NewStore(conn, dialect)
	// createErr 是创建用户的最终失败原因，成功时为 nil。
	var createErr error
	// created 表示用户行是否真正写入；false 说明用户名或邮箱已被占用。
	var created bool
	// maxAttempts 是遇到 SQLite 写锁时的尝试次数上限（含首次），避免无限重试掩盖真实故障。
	const maxAttempts = 3
	// attempt 是当前第几次写入尝试，命中写锁后递增并按短间隔退避重来。
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		created, createErr = store.Users.Create(ctx, e2eMemberUsername, e2eMemberEmail, e2eMemberPassword)
		if createErr == nil {
			break
		}
		// 常驻 server 与本进程共用同一个 SQLite（WAL + busy_timeout），偶发写锁退避后重试即可继续。
		if !strings.Contains(strings.ToLower(createErr.Error()), "database is locked") {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if createErr != nil {
		t.Fatalf("创建非管理员账号失败: %v", createErr)
	}
	// 未写入行说明用户名或邮箱唯一约束冲突，member 账号缺失会让后续会员动线整体失去意义。
	if !created {
		t.Fatalf("非管理员账号 %q 未写入数据库（用户名或邮箱可能已存在）", e2eMemberUsername)
	}
}

// e2eServer 持有常驻 server 子进程及其清理函数，保证测试退出时进程一定被回收。
type e2eServer struct {
	// cmd 是绑定本测试生命周期的常驻 server 进程。
	cmd *exec.Cmd
	// stop 结束常驻进程并回收其退出状态，可安全重复调用。
	stop func()
}

// startE2EServer 启动无浏览器模式的常驻 server，并注册测试结束时的进程清理。
func startE2EServer(t *testing.T, serverBin, dbPath string) *e2eServer {
	t.Helper()
	// serverCmd 是常驻服务进程，禁用 Chromium 以最小化测试对外部浏览器运行时的依赖。
	serverCmd := exec.Command(serverBin, "-db", dbPath, "-addr", "127.0.0.1:59188", "-no-browser")
	// serverOutput 保存常驻进程日志，便于 e2e 失败时回溯服务端异常。
	var serverOutput bytes.Buffer
	serverCmd.Stdout = &serverOutput
	serverCmd.Stderr = &serverOutput
	// startErr 保存常驻进程启动结果，启动失败说明 server 二进制或数据目录不可用。
	startErr := serverCmd.Start()
	if startErr != nil {
		t.Fatalf("启动 server 失败: %v", startErr)
	}
	// stopped 保证 stop 幂等，避免重复向已退出进程发送终止信号。
	var stopped bool
	// server 是绑定本测试生命周期的常驻服务句柄，清理函数由测试框架统一回收。
	server := &e2eServer{cmd: serverCmd, stop: func() {
		if stopped {
			return
		}
		stopped = true
		// killErr 与 waitErr 保存进程终止与回收结果；主动 kill 属预期清理，不视为失败。
		_ = serverCmd.Process.Kill()
		_ = serverCmd.Wait()
	}}
	t.Cleanup(server.stop)
	return server
}

// waitE2EHealth 轮询 /health 直到 server 就绪或超过等待上限。
func waitE2EHealth(t *testing.T) {
	t.Helper()
	// deadline 是健康探测的截止时间，超时即判定服务未就绪。
	deadline := time.Now().Add(e2eHealthTimeout)
	for time.Now().Before(deadline) {
		// resp 是单次健康探测的响应；网络错误按未就绪继续重试。
		resp, err := http.Get(e2eBaseURL + "/health")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("server 在健康探测超时时间内未就绪")
}

// e2eConsoleErrors 汇总页面控制台错误与页面级运行时异常，任一出现即视为回归。
type e2eConsoleErrors struct {
	// mu 保护 errs 的并发追加，Playwright 事件回调与主测试协程异步执行。
	mu sync.Mutex
	// errs 保存已捕获的错误描述，按出现顺序追加。
	errs []string
}

// e2eExternalProbeSuffix 是页面自动发起的对外部 AI 服务连通性探测接口；e2e 容器通常无外网，其失败属环境差异。
const e2eExternalProbeSuffix = "/api/v1/settings/ai-models"

// recordConsoleError 将 Playwright 控制台消息的 error 级文本记入错误集合。
func (c *e2eConsoleErrors) recordConsoleError(message playwright.ConsoleMessage) {
	if message.Type() != "error" {
		return
	}
	// 外部 AI 模型探测失败时浏览器只给出 502 资源加载提示，与已豁免的探测接口配套，不作为回归。
	if strings.Contains(message.Text(), "502 (Bad Gateway)") {
		return
	}
	c.recordError(message.Text())
}

// recordError 追加一条错误描述；重复文本不去重，保留原始出现顺序。
func (c *e2eConsoleErrors) recordError(detail string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errs = append(c.errs, detail)
}

// isExternalProbeURL 判断请求是否指向对外部 AI 服务的连通性探测接口。
func isExternalProbeURL(requestURL string) bool {
	return strings.Contains(requestURL, e2eExternalProbeSuffix)
}

// collect 返回当前已捕获的全部错误；调用方用于断言失败的诊断输出。
func (c *e2eConsoleErrors) collect() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	// snapshot 是错误集合的副本，避免断言期间数据被并发修改。
	snapshot := make([]string, len(c.errs))
	copy(snapshot, c.errs)
	return snapshot
}

// attachE2EErrorCollection 挂接控制台错误、网络请求失败与页面异常监听，注入到指定页面。
func attachE2EErrorCollection(page playwright.Page, errors *e2eConsoleErrors) {
	page.OnConsole(func(message playwright.ConsoleMessage) {
		errors.recordConsoleError(message)
	})
	page.OnPageError(func(pageErr error) {
		errors.recordError("pageerror: " + pageErr.Error())
	})
	page.OnRequestFailed(func(request playwright.Request) {
		// requestURL 是网络层失败的请求地址，用于区分是静态资源还是业务接口异常。
		requestURL := request.URL()
		// failureDetail 是浏览器给失败请求的原因描述；整页切换时会中止进行中的请求。
		failureDetail := request.Failure()
		// 页面导航导致的 net::ERR_ABORTED 属浏览器正常取消，不视为用户动线回归。
		if failureDetail != nil && strings.Contains(failureDetail.Error(), "ERR_ABORTED") {
			return
		}
		errors.recordError(fmt.Sprintf("requestfailed: %s (%v)", requestURL, failureDetail))
	})
	// 响应级 5xx 属于服务端异常，记录 URL 与状态码用于定位失败的业务接口。
	page.OnResponse(func(response playwright.Response) {
		if response.Status() < 500 {
			return
		}
		// 外部 AI 模型探测接口在离线容器内的失败属环境差异，不作为回归上报。
		if isExternalProbeURL(response.URL()) {
			return
		}
		errors.recordError(fmt.Sprintf("httpstatus: %s (%d)", response.URL(), response.Status()))
	})
}

// assertNoE2EConsoleErrors 断言当前页面未产生控制台错误；有错误时截图并失败退出。
func assertNoE2EConsoleErrors(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	// current 是与本页面关联的错误快照，非空即代表用户动线出现运行时异常。
	current := errors.collect()
	if len(current) == 0 {
		return
	}
	failE2EWithScreenshot(t, page, fmt.Sprintf("页面出现控制台/运行时错误: %s", strings.Join(current, "; ")))
}

// failE2EWithScreenshot 把失败页面截图留存、打印原因并终止测试。
func failE2EWithScreenshot(t *testing.T, page playwright.Page, message string) {
	t.Helper()
	// pageSummary 是失败页面的可见文本摘要，便于直接定位登录或渲染错误。
	if pageSummary, evalErr := page.Evaluate(`() => document.body.innerText.slice(0, 500)`); evalErr == nil {
		message = fmt.Sprintf("%s\n页面可见文本: %v", message, pageSummary)
	}
	// shotPath 是失败现场截图的目标路径，随测试临时目录一起清理。
	shotPath := filepath.Join(t.TempDir(), fmt.Sprintf("webui-e2e-failure-%d.png", time.Now().UnixNano()))
	// shotErr 保存失败截图的结果；截图失败不阻断主失败信息输出。
	_, shotErr := page.Screenshot(playwright.PageScreenshotOptions{Path: playwright.String(shotPath)})
	if shotErr == nil {
		t.Logf("失败现场截图: %s", shotPath)
	} else {
		t.Logf("失败现场截图失败: %v", shotErr)
	}
	t.Fatal(message)
}

// waitE2EForSelector 等待页面上出现给定标签；props 为可选的等待选项。
func waitE2EForSelector(t *testing.T, page playwright.Page, selector string, timeout time.Duration) playwright.Locator {
	t.Helper()
	// locator 是待等待的目标元素定位器，复用同一实例完成可见性等待。
	locator := page.Locator(selector)
	// waitErr 保存元素可见性等待结果，超时说明目标元素未按预期出现在页面上。
	waitErr := locator.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateVisible, Timeout: playwright.Float(float64(timeout.Milliseconds()))})
	if waitErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("等待元素 %q 超时: %v", selector, waitErr))
	}
	return locator
}

// waitE2EForText 等待页面上出现给定可见文案，返回首个匹配的文本定位器；超时即截图并失败。
func waitE2EForText(t *testing.T, page playwright.Page, text string, timeout time.Duration) playwright.Locator {
	t.Helper()
	// locator 是按正文文案匹配的文本定位器，不依赖标签属性与层级结构，适合分区标题与按钮文案断言。
	locator := page.GetByText(text, playwright.PageGetByTextOptions{Exact: playwright.Bool(false)}).First()
	// waitErr 保存文案可见性等待结果，超时说明页面骨架或该分区未按预期渲染。
	waitErr := locator.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateVisible, Timeout: playwright.Float(float64(timeout.Milliseconds()))})
	if waitErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("等待文案 %q 超时: %v", text, waitErr))
	}
	return locator
}

// waitE2EForURLBriefly 等待页面地址包含预期路径片段并返回实际地址。
func waitE2EForURLBriefly(t *testing.T, page playwright.Page, pathPart string) {
	t.Helper()
	// deadline 是路由等待的截止时间。
	deadline := time.Now().Add(e2eNavigateTimeout)
	for time.Now().Before(deadline) {
		if strings.Contains(page.URL(), pathPart) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	failE2EWithScreenshot(t, page, fmt.Sprintf("页面地址未到达 %q，当前 %q", pathPart, page.URL()))
}

// e2EReactMounted 通过 DOM 结构判断 React 应用是否成功挂载并渲染内容。
func e2EReactMounted(t *testing.T, page playwright.Page) bool {
	t.Helper()
	// mountedFromDOM 是页面自身计算的挂载判定；返回布尔供 Go 侧断言。
	mountedFromDOM, evalErr := page.Evaluate(`() => {
		const root = document.querySelector('#root');
		return Boolean(root && root.children.length > 0 && document.body.innerText.trim().length > 0);
	}`)
	if evalErr != nil {
		t.Logf("评估 DOM 挂载状态失败: %v", evalErr)
		return false
	}
	return mountedFromDOM != nil && mountedFromDOM.(bool)
}

// executeE2ELogin 在登录表单填写给定账号密码并提交，等待会话进入默认仪表盘。
// username、password 由调用方提供，管理员与会员动线共用同一套登录操作。
func executeE2ELogin(t *testing.T, page playwright.Page, errors *e2eConsoleErrors, username, password string) {
	t.Helper()
	// formLocator 定位认证表单，作为账号与密码输入的唯一作用域。
	formLocator := waitE2EForSelector(t, page, "form", e2eNavigateTimeout)
	// inputs 是表单内的全部输入框，顺序与界面渲染顺序一致（账号、密码）。
	inputs := formLocator.Locator("input")
	inputs.Nth(0).Fill(username)
	inputs.Nth(1).Fill(password)
	// submit 是表单的提交按钮，点击后触发 SPA 登录请求。
	submit := formLocator.Locator("button[type=submit]")
	// fillErr 保存登录按钮点击错误；点击失败说明认证表单结构不符合预期。
	fillErr := submit.First().Click(playwright.LocatorClickOptions{Timeout: playwright.Float(5000)})
	if fillErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("点击登录按钮失败: %v", fillErr))
	}
	// 登录成功后认证表单卸载，SPA 不强制改写地址栏为规范路径，因此以表单消失与应用挂载判定会话建立。
	waitE2ELoggedIn(t, page)
	assertNoE2EConsoleErrors(t, page, errors)
}

// waitE2ELoggedIn 轮询直到登录表单卸载且 React 应用挂载，判定管理员会话已建立。
func waitE2ELoggedIn(t *testing.T, page playwright.Page) {
	t.Helper()
	// deadline 是会话建立的等待截止时间。
	deadline := time.Now().Add(e2eNavigateTimeout)
	for time.Now().Before(deadline) {
		// passwordCount 是认证表单中的密码输入框数量；登录成功后表单整体卸载。
		passwordCount, countErr := page.Locator("input[type=password]").Count()
		if countErr == nil && passwordCount == 0 && e2EReactMounted(t, page) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	failE2EWithScreenshot(t, page, "登录提交后未进入业务界面（认证表单未卸载）")
}

// assertE2EPageRendered 导航到指定页面并断言 React 挂载、路由到达与无控制台错误。
func assertE2EPageRendered(t *testing.T, page playwright.Page, errors *e2eConsoleErrors, path string) {
	t.Helper()
	// gotoErr 保存页面导航错误；导航失败说明路径或静态资源加载异常。
	_, gotoErr := page.Goto(e2eBaseURL+path, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded})
	if gotoErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("导航到 %s 失败: %v", path, gotoErr))
	}
	waitE2EForURLBriefly(t, page, path)
	// 等待异步业务请求落地，避免下一页导航中止进行中请求而产出导航噪声错误。
	time.Sleep(1 * time.Second)
	// 整页导航后 SPA 重新加载并异步校验会话，先轮询等待 React 挂载完成再断言。
	waitE2ERendered(t, page, path)
	assertNoE2EConsoleErrors(t, page, errors)
}

// e2eNumericText 匹配纯数字文本，用于校验统计卡确实渲染出数值而非空文本。
var e2eNumericText = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// assertDashboardCardValueIsNumeric 断言仪表盘指定标题的统计卡显示数字。
// 字段名不匹配时 React 会把 undefined 渲染为空文本，既不报错也不白屏，
// 普通挂载断言会放过；这里直接校验数值节点，堵住该盲区。
func assertDashboardCardValueIsNumeric(t *testing.T, page playwright.Page, errors *e2eConsoleErrors, title string) {
	t.Helper()
	// card 按标题文案定位统计卡容器；:has-text 是 Playwright 文本选择器，不依赖组件内部结构。
	card := page.Locator(fmt.Sprintf("div.ios-card:has-text('%s')", title)).First()
	// valueNode 是卡片内的数值节点。
	valueNode := card.Locator("h3").First()
	// waitErr 是等待数值节点挂载的失败原因；超时通常意味着卡片结构或标题文案已变。
	if waitErr := valueNode.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateAttached, Timeout: playwright.Float(float64(e2eNavigateTimeout.Milliseconds()))}); waitErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("等待统计卡 %q 失败: %v", title, waitErr))
	}
	// 数据异步加载，轮询到数值呈现数字为止；空文本说明字段未取到值。
	deadline := time.Now().Add(e2eNavigateTimeout)
	for time.Now().Before(deadline) {
		// text、textErr 是该轮读取到的数值文本与读取失败原因。
		text, textErr := valueNode.InnerText()
		if textErr == nil && e2eNumericText.MatchString(strings.TrimSpace(text)) {
			assertNoE2EConsoleErrors(t, page, errors)
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	// actual 是超时后最后一次读到的文本，用于失败截图时的定位信息。
	actual, _ := valueNode.InnerText()
	failE2EWithScreenshot(t, page, fmt.Sprintf("统计卡 %q 数值非数字: %q（疑似字段名不匹配渲染成空）", title, strings.TrimSpace(actual)))
}

// waitE2ERendered 轮询直到 React 应用真正挂载出内容，避免整页导航后的渲染竞态。
func waitE2ERendered(t *testing.T, page playwright.Page, path string) {
	t.Helper()
	// deadline 是页面可交互状态的等待截止时间。
	deadline := time.Now().Add(e2eNavigateTimeout)
	for time.Now().Before(deadline) {
		if e2EReactMounted(t, page) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	failE2EWithScreenshot(t, page, fmt.Sprintf("页面 %s 未渲染出内容（疑似白屏）", path))
}

// resolveE2EServerBin 解析被测 server 二进制路径：优先环境变量，其次系统 PATH。
func resolveE2EServerBin(t *testing.T) string {
	t.Helper()
	// fromEnv 是调用方显式指定的 server 二进制路径（容器内通常为 /app/xianyu-server）。
	if fromEnv := strings.TrimSpace(os.Getenv("E2E_SERVER_BIN")); fromEnv != "" {
		return fromEnv
	}
	// resolvedPath 是从 PATH 中解析出的 server 可执行文件；缺失时给出明确指引。
	resolvedPath, lookErr := exec.LookPath("xianyu-server")
	if lookErr != nil {
		t.Fatal("未找到被测 server 二进制，请通过 E2E_SERVER_BIN 指定（容器内为 /app/xianyu-server）")
	}
	return resolvedPath
}

// TestWebUISmokeAdminFlow 覆盖 Web UI 核心用户动线：初始化管理员、登录与关键页面渲染。
func TestWebUISmokeAdminFlow(t *testing.T) {
	if os.Getenv("RUN_WEBUI_E2E") != "1" {
		t.Skip("设置 RUN_WEBUI_E2E=1 以执行 Web UI 真实浏览器冒烟测试")
	}
	// serverBin 是本次 e2e 被测的 server 可执行文件。
	serverBin := resolveE2EServerBin(t)
	// dbPath 是本测试独立的 SQLite 数据库文件，避免污染现有数据。
	dbPath := filepath.Join(t.TempDir(), "e2e.db")
	runE2EServerOnce(t, serverBin, dbPath)
	// 会员账号必须在迁移完成后、常驻 server 启动前写入，避免与常驻进程争抢同一个 SQLite 写锁。
	seedE2EMemberUser(t, dbPath)
	// 启动函数内部已注册测试清理，测试退出时自动回收常驻 server 进程。
	startE2EServer(t, serverBin, dbPath)
	waitE2EHealth(t)

	// manager 是浏览器运行时管理器，负责 Chromium 的初始化与释放。
	manager := NewManager(nil)
	defer manager.Close()
	// initErr 保存浏览器运行时就绪结果；失败说明 runtime 目录或 driver 不可用。
	initErr := manager.init()
	if initErr != nil {
		t.Fatalf("浏览器运行时初始化失败: %v", initErr)
	}
	// chromium 是本次冒烟使用的真实 Chromium 实例。
	chromium, launchErr := manager.pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
		Args:     chromiumLaunchArgs(),
	})
	if launchErr != nil {
		t.Fatalf("启动 Chromium 失败: %v", launchErr)
	}
	defer func() { _ = chromium.Close() }()
	// context 是隔离的浏览器上下文，登录会话与其他站点数据互不干扰。
	context, contextErr := chromium.NewContext()
	if contextErr != nil {
		t.Fatalf("创建浏览器上下文失败: %v", contextErr)
	}
	defer func() { _ = context.Close() }()
	// page 是本次动线复用的一页，会话保持登录态贯穿全部用例。
	page, pageErr := context.NewPage()
	if pageErr != nil {
		t.Fatalf("创建页面失败: %v", pageErr)
	}
	// errors 收集整个过程所有页面的运行时错误。
	errors := &e2eConsoleErrors{}
	attachE2EErrorCollection(page, errors)

	// 未登录访问首页应先呈现登录表单，再完成管理员登录。
	if _, gotoErr := page.Goto(e2eBaseURL+"/", playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded}); gotoErr != nil {
		t.Fatalf("访问首页失败: %v", gotoErr)
	}
	waitE2EForSelector(t, page, "input[type=password]", e2eNavigateTimeout)
	executeE2ELogin(t, page, errors, "admin", e2eAdminPassword)

	// 关键页面逐页冒烟；每个页面断言 React 挂载、路由停留与无控制台错误。
	assertE2EPageRendered(t, page, errors, "/app/dashboard")
	// 仪表盘资源卡必须在场且显示数字：字段名不匹配时 undefined 渲染为空文本，挂载断言抓不到。
	assertDashboardCardValueIsNumeric(t, page, errors, "卡券数量")
	assertDashboardCardValueIsNumeric(t, page, errors, "模板数量")
	assertDashboardCardValueIsNumeric(t, page, errors, "规则数量")
	assertE2EPageRendered(t, page, errors, "/app/accounts")
	// 规则页是历史白屏回归的高风险页面，必须在页面级断言中保持无错误。
	assertE2EPageRendered(t, page, errors, "/app/rules")
	assertE2EPageRendered(t, page, errors, "/app/cards")
	assertE2EPageRendered(t, page, errors, "/app/orders")
	// 订单页只保留倒计时列，SLA 配置入口已迁到系统设置页。
	waitE2EForText(t, page, "发货倒计时", e2eNavigateTimeout)
	// saveButtonCount 统计订单页残留的 SLA 保存按钮，必须为零。
	saveButtonCount, countErr := page.GetByText("保存 SLA 配置", playwright.PageGetByTextOptions{Exact: playwright.Bool(false)}).Count()
	if countErr != nil || saveButtonCount != 0 {
		failE2EWithScreenshot(t, page, fmt.Sprintf("订单页不应残留 SLA 配置保存按钮，实际计数 %d，错误 %v", saveButtonCount, countErr))
	}
	// 会话、商品、发货模板与运维 Agent 四页补齐路由覆盖，避免整页回归逃过冒烟。
	assertE2EPageRendered(t, page, errors, "/app/chat")
	// 货品档案与知识库已收敛为聊天抽屉页签，必须验证真实渲染而非只校验路由。
	assertChatAgentDrawerFlow(t, page, errors)
	assertE2EPageRendered(t, page, errors, "/app/items")
	assertE2EPageRendered(t, page, errors, "/app/delivery-templates")
	assertE2EPageRendered(t, page, errors, "/app/ops-agent")
	// 设置页仅管理员可进入，进入成功即证明管理员会话与路由权限均正常。
	assertE2EPageRendered(t, page, errors, "/app/settings")
	// 发货 SLA 配置卡必须随系统设置页挂载，证明配置入口已归位。
	waitE2EForText(t, page, "发货 SLA", e2eNavigateTimeout)
	// MCP 服务卡是设置页的入站服务入口；卡片动线跑通证明前端产物与后端接口同时在线。
	assertMCPServiceCardFlow(t, page, errors)
	// 客服 Agent 已并入聊天页输入框抽屉，独立页面不再存在；连接器页仍逐个校验渲染与关键分区。
	assertConnectorsPage(t, page, errors)
	// 通知中心单页承载租户与系统两个作用域，必须验证页面挂载、关键分区与作用域切换。
	assertNotificationPages(t, page, errors)
	// 管理员动线跑完后换独立上下文验证会员动线，确认权限门禁只对管理员放行配置类页面。
	assertMemberFlow(t, chromium, errors)
}

// assertMemberFlow 用独立浏览器上下文登录非管理员账号，验证普通用户动线与管理员门禁。
// 独立上下文让会员会话与管理员的 Cookie 互不覆盖，两条动线可共用同一常驻 server。
func assertMemberFlow(t *testing.T, chromium playwright.Browser, errors *e2eConsoleErrors) {
	t.Helper()
	// memberContext 是会员专用的隔离上下文，与管理员上下文并行存在互不干扰。
	memberContext, contextErr := chromium.NewContext()
	if contextErr != nil {
		t.Fatalf("创建会员浏览器上下文失败: %v", contextErr)
	}
	defer func() { _ = memberContext.Close() }()
	// memberPage 是会员动线复用的一页，登录后一直保持会话贯穿全部断言。
	memberPage, pageErr := memberContext.NewPage()
	if pageErr != nil {
		t.Fatalf("创建会员页面失败: %v", pageErr)
	}
	attachE2EErrorCollection(memberPage, errors)

	// 未登录访问首页应先呈现登录表单，再用会员凭证完成登录。
	if _, gotoErr := memberPage.Goto(e2eBaseURL+"/", playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded}); gotoErr != nil {
		failE2EWithScreenshot(t, memberPage, fmt.Sprintf("会员访问首页失败: %v", gotoErr))
	}
	waitE2EForSelector(t, memberPage, "input[type=password]", e2eNavigateTimeout)
	executeE2ELogin(t, memberPage, errors, e2eMemberUsername, e2eMemberPassword)
	// 仪表盘是普通用户的落地页，先证明会员会话本身可用。
	assertE2EPageRendered(t, memberPage, errors, e2eDashboardPath)
	// 两条仅管理员可见的配置路由逐个直达，都必须被改写回仪表盘而不是渲染配置表单。
	for _, adminOnlyPath := range []string{"/app/settings", "/app/ops-agent"} {
		assertE2ERedirectedToDashboard(t, memberPage, errors, adminOnlyPath)
	}
	assertMemberConnectorsPage(t, memberPage, errors)
	// 通知中心对所有登录用户开放，会员必须能看到自己的租户事件视图。
	assertE2EPageRendered(t, memberPage, errors, "/app/notifications")
	waitE2EForText(t, memberPage, "通知中心", e2eNavigateTimeout)
}

// assertE2ERedirectedToDashboard 以地址栏直达方式访问仅管理员路由，断言非管理员被改写回仪表盘。
// 不能复用 assertE2EPageRendered：后者要求地址栏停留在被访问路径，与本动线的预期正好相反。
func assertE2ERedirectedToDashboard(t *testing.T, page playwright.Page, errors *e2eConsoleErrors, path string) {
	t.Helper()
	// gotoErr 保存导航错误；导航失败说明路径或静态资源加载异常。
	if _, gotoErr := page.Goto(e2eBaseURL+path, playwright.PageGotoOptions{WaitUntil: playwright.WaitUntilStateDomcontentloaded}); gotoErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("导航到 %s 失败: %v", path, gotoErr))
	}
	// deadline 是等待路由被改写的截止时间；改写由 React 会话校验完成后的 effect 触发。
	deadline := time.Now().Add(e2eNavigateTimeout)
	// redirected 表示地址栏已落在仪表盘路径上。
	redirected := false
	for time.Now().Before(deadline) {
		if strings.Contains(page.URL(), e2eDashboardPath) {
			redirected = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !redirected {
		failE2EWithScreenshot(t, page, fmt.Sprintf("非管理员访问 %s 后地址栏未改写为 %s，当前 %q", path, e2eDashboardPath, page.URL()))
	}
	// 改写发生在会话校验之后，需再等应用真正挂载，避免只断言到空白骨架就收工。
	waitE2ERendered(t, page, e2eDashboardPath)
	assertNoE2EConsoleErrors(t, page, errors)
}

// assertMemberConnectorsPage 断言非管理员可看到自己的用户级通知渠道与共享凭据。
func assertMemberConnectorsPage(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	assertE2EPageRendered(t, page, errors, "/app/connectors")
	// 「通知渠道」是所有登录用户可见的用户级分区，缺失说明页面骨架或渠道列表渲染中断。
	waitE2EForText(t, page, "通知渠道", e2eNavigateTimeout)
	// 共享凭据对非管理员同样开放；标题缺失说明权限门禁误伤了普通用户。
	waitE2EForText(t, page, "共享凭据", e2eNavigateTimeout)
	assertNoE2EConsoleErrors(t, page, errors)
}

// assertNotificationPages 校验通知中心单页的租户视图与管理员系统作用域切换动线。
func assertNotificationPages(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	assertE2EPageRendered(t, page, errors, "/app/notifications")
	// 页头、作用域切换器与租户事件分区同时在场，证明租户视图完成挂载。
	waitE2EForText(t, page, "通知中心", e2eNavigateTimeout)
	waitE2EForText(t, page, "我的通知", e2eNavigateTimeout)
	waitE2EForText(t, page, "最近事件", e2eNavigateTimeout)
	// 管理员切到系统作用域后，系统事件与管理员共享渠道两个分区都应挂载。
	systemTab := waitE2EForText(t, page, "系统告警", e2eNavigateTimeout)
	// clickErr 保存切到系统作用域的点击结果，失败时附带截图便于定位渲染中断。
	if clickErr := systemTab.Click(playwright.LocatorClickOptions{Timeout: playwright.Float(5000)}); clickErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("切换到系统告警作用域失败: %v", clickErr))
	}
	waitE2EForText(t, page, "系统事件", e2eNavigateTimeout)
	waitE2EForText(t, page, "系统告警渠道", e2eNavigateTimeout)
	assertNoE2EConsoleErrors(t, page, errors)
}

// assertConnectorsPage 校验连接器页的通知渠道与共享凭据分区同时可用。
func assertConnectorsPage(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	assertE2EPageRendered(t, page, errors, "/app/connectors")
	// 两个分区同页证明通知渠道与支撑渠道的上游凭据都能从同一入口维护。
	waitE2EForText(t, page, "通知渠道", e2eNavigateTimeout)
	waitE2EForText(t, page, "共享凭据", e2eNavigateTimeout)
	// 全部配置卡默认收起，标题与状态徽章就是入口本身；保存条随卡片展开才出现，这里不再按保存条断言。
	waitE2EForText(t, page, "AI 模型与密钥", e2eNavigateTimeout)
	waitE2EForText(t, page, "邮件发送（SMTP）", e2eNavigateTimeout)
}

// assertChatAgentDrawerFlow 断言聊天页客服助手抽屉的全局页签已按作用域分组并真实渲染。
func assertChatAgentDrawerFlow(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	// trigger 是输入工具栏的 AI 客服助手按钮；聊天页已由前置断言完成挂载。
	trigger := page.GetByRole("button", playwright.PageGetByRoleOptions{Name: "AI 客服助手"})
	// triggerErr 是等待入口按钮可见的失败原因，超时说明工具栏未渲染。
	triggerErr := trigger.WaitFor(playwright.LocatorWaitForOptions{State: playwright.WaitForSelectorStateVisible, Timeout: playwright.Float(float64(e2eNavigateTimeout.Milliseconds()))})
	if triggerErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("等待 AI 客服助手入口失败: %v", triggerErr))
	}
	// 打开抽屉；抽屉内两个全局事实源页签必须随面板挂载。
	if clickErr := trigger.Click(); clickErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("打开 AI 客服助手失败: %v", clickErr))
	}
	waitE2EForText(t, page, "本会话 · 仅影响当前买家", e2eNavigateTimeout)
	waitE2EForText(t, page, "全局 · 对所有账号生效", e2eNavigateTimeout)
	waitE2EForSelector(t, page, "[aria-label='AI 客服助手面板']", e2eNavigateTimeout)
	// 逐个切换到全局事实源页签，验证页面内容而非仅校验页签文案。
	waitE2EForText(t, page, "货品档案", e2eNavigateTimeout).Click()
	waitE2EForText(t, page, "把货的构成、发货、售后与底价固定下来", e2eNavigateTimeout)
	waitE2EForText(t, page, "知识库", e2eNavigateTimeout).Click()
	waitE2EForText(t, page, "通用政策、个性化回答与沟通 SOP 集中维护", e2eNavigateTimeout)
	assertNoE2EConsoleErrors(t, page, errors)
}

// assertMCPServiceCardFlow 断言系统设置页的 MCP 服务卡已挂载，并完成一次启用与令牌生成动线。
func assertMCPServiceCardFlow(t *testing.T, page playwright.Page, errors *e2eConsoleErrors) {
	t.Helper()
	// card 是 MCP 服务卡根节点；等待可见即证明前端卡片随系统设置页成功挂载。
	card := waitE2EForSelector(t, page, "[data-testid=mcp-service-card]", e2eNavigateTimeout)
	// enabledToggle 是启用 MCP 服务的开关控件。
	enabledToggle := card.Locator("#mcp-service-enabled")
	// checked、checkedErr 是开关当前状态与读取失败原因。
	checked, checkedErr := enabledToggle.IsChecked()
	if checkedErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("读取 MCP 启用开关失败: %v", checkedErr))
	}
	// 默认关闭时先启用；已启用时保持现状，避免把动线变成关闭操作。
	if !checked {
		// clickErr 是点击启用开关并触发保存的失败原因。
		if clickErr := enabledToggle.Click(playwright.LocatorClickOptions{Timeout: playwright.Float(5000)}); clickErr != nil {
			failE2EWithScreenshot(t, page, fmt.Sprintf("点击 MCP 启用开关失败: %v", clickErr))
		}
		// enabledDeadline 是等待开关呈现已勾选状态的截止时间。
		enabledDeadline := time.Now().Add(e2eNavigateTimeout)
		// enabledSettled 表示开关已呈现已勾选状态。
		enabledSettled := false
		for time.Now().Before(enabledDeadline) {
			// settled、settledErr 是开关当前勾选状态与读取失败原因。
			settled, settledErr := enabledToggle.IsChecked()
			if settledErr == nil && settled {
				enabledSettled = true
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if !enabledSettled {
			failE2EWithScreenshot(t, page, "启用 MCP 服务后开关未落定为已勾选")
		}
	}
	// address 是只读接入地址输入框；启用成功后应展示真实 /mcp 地址。
	address := card.Locator("input[readonly]").First()
	// addressDeadline 是等待接入地址生效的截止时间。
	addressDeadline := time.Now().Add(e2eNavigateTimeout)
	// addressReady 表示接入地址已展示真实 /mcp 地址。
	addressReady := false
	for time.Now().Before(addressDeadline) {
		// value、valueErr 是接入地址当前文本与读取失败原因。
		value, valueErr := address.InputValue()
		if valueErr == nil && strings.Contains(value, "/mcp") {
			addressReady = true
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !addressReady {
		failE2EWithScreenshot(t, page, "启用 MCP 服务后接入地址未更新为 /mcp 地址")
	}
	// generate 是生成或轮换令牌按钮；兼容首次生成与后续轮换两种文案。
	generate := card.Locator("button:has-text('生成令牌'), button:has-text('轮换令牌')").First()
	// generateErr 是点击生成令牌按钮的失败原因。
	if generateErr := generate.Click(playwright.LocatorClickOptions{Timeout: playwright.Float(5000)}); generateErr != nil {
		failE2EWithScreenshot(t, page, fmt.Sprintf("点击生成令牌失败: %v", generateErr))
	}
	// tokenInput 是一次性令牌明文输入框；出现即证明生成流程完成。
	tokenInput := waitE2EForSelector(t, page, "[data-testid=mcp-token-plaintext]", e2eNavigateTimeout)
	// tokenValue、tokenErr 是本次生成的一次性明文与读取失败原因。
	tokenValue, tokenErr := tokenInput.InputValue()
	if tokenErr != nil || strings.TrimSpace(tokenValue) == "" {
		failE2EWithScreenshot(t, page, fmt.Sprintf("令牌明文未渲染: value=%q err=%v", tokenValue, tokenErr))
	}
	assertNoE2EConsoleErrors(t, page, errors)
}

// TestE2ENumericText 锁定统计卡数值判据：数字文本通过，空文本与 undefined/NaN 必须失败。
// 空文本正是字段名不匹配时 React 渲染 undefined 的结果，此用例保证断言真能抓住该回归。
func TestE2ENumericText(t *testing.T) {
	// cases 是待判定文本与期望结果；键为输入，值为是否视为合法数值。
	cases := map[string]bool{
		"0":         true,
		"22":        true,
		"-3":        true,
		"0.5":       true,
		"":          false,
		"undefined": false,
		"NaN":       false,
		"--":        false,
	}
	for /* input、want 是当前样例文本与其应得的判定结果。 */ input, want := range cases {
		// got 是该样例文本的实际判定结果。
		if got := e2eNumericText.MatchString(strings.TrimSpace(input)); got != want {
			t.Fatalf("数值判据 %q = %v，期望 %v", input, got, want)
		}
	}
}
