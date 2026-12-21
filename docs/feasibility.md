# DeepMac 阶段 0 可行性报告

日期：2026-12-21　环境与依赖版本：见 `docs/versions.md`

## 结论总览

| # | 能力 | 结论 | 主要依据 |
| --- | --- | --- | --- |
| 1 | 中文输入法：组字、候选窗位置、多行 | **支持**（候选窗实机位置待人工抽检） | `ui.TextArea`、`OnTextKey`、`Composing()`；无头测试 `TestIMECompositionDoesNotSend` 通过 |
| 2 | 长列表虚拟化、变高、滚动锚定 | **支持** | `ui.List` + `ListState`；`TestListVirtualizationAndAnchoring` 通过；1000 条只构建视口内行（测试 7–10 行，实机 28 行） |
| 3 | 动画：缓动、弹簧、可中断、60/120Hz | **支持**（实测平均 142–143 fps） | `AnimateTo`/`Velocity`/`ui.Snappy`/`ui.EaseOut`；`TestMotionSpringRetarget` 通过；实机采样见下 |
| 4 | 富文本：Markdown、代码高亮、表格、LaTeX、跨段选择复制 | **支持 / 部分需自研**：除 LaTeX 渲染外均支持，**LaTeX 渲染需自研或引入渲染器** | `ui/markdown`；`TestMarkdownStreamRenderAndCopy` 通过；实机截图见 `04-markdown.png` |
| 5 | 毛玻璃侧栏、透明标题栏、原生菜单、明暗跟随系统 | **支持**（毛玻璃与浅色外观实机观感待人工确认） | `Vibrancy: VibrancySidebar`、`TitleBarHidden`、`c.TitleBar()`、原生菜单、`theme.Apply` |
| 6 | 内嵌 WebView 读写 localStorage / Cookie / 执行脚本 / 回传结果 | **支持**（实机 7/7 通过） | 运行日志 `docs/evidence/webview-runtime.log` |
| 7 | VoiceOver 基本可用 | **支持框架层；真实 VoiceOver 朗读/导航需人工确认** | 无障碍树角色/名称/值/状态/开关与 live announcement 测试 `TestAccessibilityTree` 通过 |

> 说明：本次所有“实机截图”由运行中的原生窗口 `Window.CapturePage()` 输出（重新光栅化该窗口最近一帧）；当前终端没有 macOS 屏幕录制与辅助功能权限，无法用系统 `screencapture` 抓取窗口、也无法注入真实鼠标/键盘事件。因此少数需要真人操作的项目被明确列为“待人工确认”，没有用无头结果代替实机结论。

---

## 1. 中文输入法

**结论：支持。** 框架层具备完整的组字生命周期与按键隔离；真实 Pinyin 候选窗在窗口中的落点需用实体键盘确认一次。

**证据**
- API：`ui.TextArea(c, &s.Draft)`，配合 `.Lines(1, 6)`、`.Label`、`.Placeholder`、`.AutoFocus()`、`.OnTextKey(func(k ui.TextKey) bool)`；`k.Key`、`k.Mods`、`k.Text()`、`k.SetText("")`；`area.Composing()` 返回是否处于 marked text。
- 无头测试 `TestIMECompositionDoesNotSend`（`internal/probe/probe_test.go:24`）：
  - 输入框获得焦点，`TextCaret()` 返回正的插入点锚点矩形（供系统 IME 定位候选窗）；
  - `Tester.Compose("nihao", 5)` 模拟组字：`Composing()==true`，绑定值 `Draft` 仍为空（标记文本不污染值）；
  - 组字期间按 Enter：**`OnTextKey` 未被调用（0 次），`Submits==0`，组字状态保持**；Enter 只被 IME 用于确认候选；
  - `Type("你好")` 提交后 `Composing()==false`、`Draft=="你好"`；
  - `Shift+Enter` 在草稿中插入换行且不发送；普通 Enter 发送并清空草稿。
- 实机截图 `docs/evidence/01-ime.png`（本地探针窗口）。

**限制与待确认**
- 无头 `Tester.Compose` 不驱动真实 macOS 输入法进程；在无边框标题栏窗口、多行输入框、窗口缩放后，拼音候选窗是否紧贴光标由 macOS IME 负责，需人工用实体键盘抽检一次（阶段 2 聊天输入区完成后一并验收）。
- 探针组件未处理输入法候选窗在高分屏/多显示器下的偏移，这属于系统行为，风险低。

## 2. 长列表虚拟化与滚动锚定

**结论：支持。**

**证据**
- API：`ui.List(c, &s.State, n, rowFn)`，`ui.ListState{Key func(i int) any, FollowEnd bool, FollowAnimation *ui.Animation, ScrollTo(row, align), ScrollToEnd()}`；每行 `.Key(m.ID)`，行高由内容自然撑开（变高）。
- 无头测试 `TestListVirtualizationAndAnchoring`（`internal/probe/probe_test.go:98`）：
  - 1000 条、行高 50–110 DIP 的消息：首帧打开在底部（末行 `#1000`），只构建视口内行（断言 `Built ≤ 80`；测试视口 760×760 实测构建 7 行，实机窗口实测 28 行）；
  - `ScrollTo(500, ui.Start)` 后首行落在 `#500` 附近且构建行数仍 ≤ 80；
  - 在顶部 `Prepend(20)` 插入 20 条更早消息（总数 1020）后，可见锚点行 `#500` 的 Y 位移在 ±2 DIP 内（测试日志 159.1 → 159.1，构建 10 行），首行不是新插入的行，构建行数仍 ≤ 80；
  - `ScrollToEnd()` 回到 `#1000`。
- 实机截图 `docs/evidence/02-list.png`：总条数 1000、本帧构建行 28、首行→末行 `#973 → #1000`、单帧构建耗时 0.84 ms。

**限制与待确认**
- 探针把 `FollowEnd` 固定为 true 验证“跟随底部”；正式聊天页需要自研“用户上滑离底后停止跟随、回到底部恢复跟随、流式更新时保持锚点”的策略（属于阶段 2/3 业务逻辑，框架具备所需能力）。
- 未构建行的行高为估算值，极长历史跳转到任意位置依赖 `ScrollTo(row, align)` 的估算落点；探针已验证中段跳转，未验证 10 万条量级。
- 跨虚拟化行选择复制未探测，正式实现按可见行选择 + 数据源区间处理。

## 3. 动画：缓动、弹簧、可中断、刷新率

**结论：支持。** 弹簧支持飞行中改目标并继承速度；缓动按给定时长收敛；`Reduce Motion` 生效；原生 UI 跟随高刷新率屏幕（本机 160 Hz）。

**证据**
- API：`el.AnimateTo(key, target, ui.Snappy)` 与 `el.Velocity(key)` 读取弹簧位移与瞬时速度；`AnimateTo(key, target, ui.Animation{Duration: 140*time.Millisecond, Ease: ui.EaseOut})`；循环动画每帧由 `c.Now()` 计算相位，不依赖定时器；空闲时不请求帧；`c.AnimationFrame()` 请求下一帧；`c.Preferences().ReduceMotion` 读取系统设置。
- 无头测试 `TestMotionSpringRetarget`（`internal/probe/probe_test.go:160`）：
  - 触发“弹到右侧”后 90 ms 位移在 (1, 199) 之间且速度 > 0；
  - 飞行中改目标回左侧：目标切换瞬间位移跳变 ≤ 25 DIP（未瞬移），2 s 后收敛到 0（误差 ≤ 1 DIP）；
  - 缓动条 140 ms：60 ms 时进度在 (0.5, 1) 内，300 ms 后等于 1；
  - 打开 `Preferences{ReduceMotion: true}` 后，弹簧立即到位（x == 200）。
- 实机帧率采样（`internal/probe/motion.go`，页面展示 2.5 s 后自动请求 120 帧，按真实 `c.Now()` 间隔统计；显示器 1920×1080 @ 160 Hz）：
  - 两次采样：**143.0 fps / 平均 6.99 ms / 最大 74.77 ms**；**142.2 fps / 平均 7.03 ms / 最大 85.74 ms**（另一轮 1200 ms 预热后为 142.6 fps / 7.01 ms / 81.16 ms）。
  - 由总时长反推：120 个采样间隔中除 1 个约 75–86 ms 的离群间隔外，其余 118 个间隔平均约 6.4 ms（≈ 157 fps），与 160 Hz 刷新率一致，说明 UI 帧循环不锁 60 Hz，可以跟上 120 Hz 以上高刷。
  - 该离群长帧出现在通过命令行后台拉起窗口、终端仍在前台的阶段（窗口被遮挡/激活过程中）；前台持续交互下的最大帧间隔未单独测量，列入验收项。
- 截图：`docs/evidence/03-motion.png`（显示实测帧率、弹簧位置/速度、缓动进度、呼吸光点、减弱动态效果状态）。

**限制与待确认**
- 未在 60 Hz / 120 Hz 外接显示器上分别复测（取决于验收机器）；未测流式输出 + 长列表滚动同时进行时的掉帧。
- 该采样是 UI 帧循环节奏，不代表 GPU 栅格化耗时；阶段 3 流式压测时补充。

## 4. 富文本：Markdown、代码高亮、表格、LaTeX、跨段落选择复制

**结论：除 LaTeX 排版渲染外均支持（LaTeX 需自研）。**

**证据**
- API：`markdown.Stream(c, src, &opts)`（流式中）、`markdown.View(c, src, &opts)`（完成后）、`opts.Reveal = &markdown.Reveal{Unit: markdown.ByWord, CatchUp: 250ms, Fade: 300ms}`、`markdown.Revealed(el)`。
- 实测渲染能力（`docs/evidence/04-markdown.png`）：标题、粗体、斜体、删除线、行内代码、链接、无序/任务列表、引用、Go 代码块语法高亮与右上角 Copy 按钮、GFM 表格、行内/块级数学 **以 TeX 源码展示**。
- 无头测试 `TestMarkdownStreamRenderAndCopy`（`internal/probe/probe_test.go:233`）：
  - 流式过程中分段到达；到达末尾后 `Revealed` 先为 false（仍在匀速显示/淡入），给 2 s 后变为 true；
  - 代码块 Copy 按钮复制出 `func main() { println("hi") }\n`；
  - 全选复制纯文本：段落之间以空行分隔，包含代码块文本，表格单元格以制表符分隔、行以换行分隔（`列 A\t列 B\n1\t2`）；
  - `Shift+Cmd+C` 复制整篇 Markdown 源码（含 `**粗体**`、`` `code` `` 等标记）；
  - 鼠标从第一段开头拖到第二段末尾，`Cmd+C` 得到“第一段…。\n\n第二段…。”；跨到第三段后 `Shift+Cmd+C` 得到 Markdown 源码。
- 实机流式状态验证：`04-markdown.png` 中显示 538/538 字符、状态“已完成”、`Revealed` = 是。

**限制与待确认**
- **LaTeX 渲染：不可行（依赖内置无渲染器）→ 需自研。** `markdown.Options` 只提供 `Math func(c *ui.Context, tex string)` 与 `InlineMath func(tex string, size float32) (InlineObject, bool)` 钩子；当前探针以内联/块级 TeX 源码显示数学内容。若要排版公式，需要自研 TeX 数学布局（或引入纯 Go/WebView 渲染器，需在阶段 2 评估工作量与流式性能影响）。
- 未做超长文档（数百段/上万字）增量解析的单帧耗时基准；`markdown` 包内部缓存末块，但 Big-O 与首次解析成本需在阶段 3 压测。
- 真实鼠标拖选与系统“拷贝”菜单在实机窗口中的行为尚未人工操作验证（无头测试已覆盖同一选择/复制通路）。

## 5. 毛玻璃侧栏、透明标题栏、原生菜单、明暗跟随系统

**结论：支持。** 视觉材质与浅色外观的最终观感需人工在实机窗口确认。

**证据**
- App 配置（`main.go`）：`TitleBarStyle: mygo.TitleBarHidden`、`TrafficLightPosition: &mygo.Point{X:14, Y:14}`、`Vibrancy: mygo.VibrancySidebar`、`BackgroundColor: "light-dark(#f4f4f5, #0b0b0c)"`。
- 标题栏内容区域通过 `c.TitleBar()` 实时读取（实机截图显示 `H=44 L=68 R=0 B=30`，红绿灯让出左侧 68 DIP）；标题区 `DragWindow()` 可拖动窗口；`c.Vibrancy()` 返回 Sidebar。
- 原生菜单（`internal/probe/shell.go`）：应用菜单、文件（新建对话 ⌘N，占位）、编辑（`RoleEditMenu`，提供 Undo/Redo/Cut/Copy/Paste/Select All）、视图（切换侧边栏 ⌘\、切换外观 ⇧⌘L、探针 ⌘1…⌘7、全屏）、窗口、帮助；快捷键同时由 `c.Shortcut` 响应。
- 明暗：默认 `theme.Apply(c)` 跟随系统；强制覆盖用 `c.SetTheme(theme.Default().Theme(dark))`；侧栏底部可切换 跟随系统 → 浅色 → 深色。
- 测试 `TestShellBuildsEveryProbe` 覆盖外壳与各探针同帧构建；`docs/evidence/05-chrome.png` 为实机帧。

**限制与待确认**
- 系统 `screencapture` 因权限只得到桌面壁纸，`CapturePage` 的离屏光栅化不包含窗口合成层的真实毛玻璃模糊效果；因此“毛玻璃实际观感、当前系统为深色时的浅色覆盖效果、原生菜单栏与窗口层级”需要人工查看实机窗口确认一次。
- 截图时系统处于深色外观；浅色主题下的对比度未截图取证。

## 6. 内嵌 WebView：脚本执行、localStorage、Cookie（含 HttpOnly）

**结论：支持。实机运行 7/7 项通过。**

**证据**
- API：`win.NewWebView(mygo.WebViewOptions{URL})` → `*mygo.WebView`；`v.Page().EvalContext(ctx, js)`；`mygo.Cookies.List(mygo.CookieFilter{URL})`；`ui.WebView(c, v)` 嵌入页面；`win.Update(func())` 从 goroutine 更新 UI 状态。
- 实机运行日志 `docs/evidence/webview-runtime.log`（窗口加载本地 HTTP 测试源，页面写入 localStorage 与一个可见 Cookie，响应头额外下发一个 `HttpOnly` Cookie）：
  1. 加载本地页面：`origin=http://127.0.0.1:54178`，探针标记就绪；
  2. `Eval` 读取 localStorage：`probe_token="local_ls_123"`；
  3. `Eval` 写入并回读 localStorage：`probe_written="from_eval"`；
  4. `Eval` 读取 `document.cookie`：`"probe_cookie=visible_456"`，**不含 `probe_http`**（HttpOnly 对 JS 不可见，符合预期）；
  5. `Eval` 执行页面函数并返回对象 JSON：`{"ls":"local_ls_123","cookie":"probe_cookie=visible_456","title":"DeepMac WebView Probe"}`；
  6. Go 侧 `mygo.Cookies.List` 读取 Cookie 存储：`probe_cookie=visible_456 · probe_http=hidden_http_789 HttpOnly`（能读到 HttpOnly Cookie，这是登录后取凭据的关键）；
  7. 清理测试键：localStorage 键已移除。
- 实机帧截图 `docs/evidence/06-webview.png` 显示 7 项 ✓ 与“通过 7/7”；下方 WebView 区域在离屏光栅化中为黑色（WKWebView 独立合成层不被 `CapturePage` 捕获），运行日志是该项的权威证据。

**限制与待确认**
- 尚未访问真实 DeepSeek 登录页：验证码、第三方登录跳转、OAuth 回调、Cookie 域名/路径、SPA 路由与登录成功判定需在阶段 1 由用户配合登录一次实测。
- `Eval` 多语句必须显式 `return`；`about:blank` 的 `readyState` 也是 `complete`，阶段 1 的登录等待逻辑应按最终 URL/页面元素判定，不能只看 readyState。
- Cookie 读取依赖 `mygo.Cookies.List` 的过滤参数；断言中 `HTTPOnly` 标志可读。

## 7. VoiceOver 基本可用

**结论：框架层支持可访问性树与 live announcement；真实 VoiceOver 语音与导航需人工开启确认。**

**证据**
- API：`ui.Text(...).Role(ui.RoleHeading)`、`ui.TextInput(...).Label(...)`、`ui.Switch(...).Label(...)`、`ui.Slider(...).Label(...)`、`c.Announce(text)`；只读角色 `ui.RoleStatus` 等；`c.Accessibility` 树由 Tester 暴露为 `AccessByRole`/`AccessAll`。
- 无头测试 `TestAccessibilityTree`（`internal/probe/probe_test.go:322`）：
  - `RoleHeading` 名“偏好设置”存在；
  - `RoleTextField` 名“显示名称”值 = “小主”；
  - `RoleSwitch` 名“新消息通知”初始 `Checked=true`，`RoleSlider` 名“音量”存在，`RoleButton` 名“保存设置”存在；
  - 启用 `UseScreenReader()` 后点击开关、点击保存：开关 `Checked` 变 false，`Announcements()` 含“设置已保存”，`Saved==1`。
- 实机截图 `docs/evidence/07-a11y.png`（逐控件有可见标签，保存按钮旁有状态播报说明）。

**限制与待确认**
- 未在真实 VoiceOver（⌘F5）下听读、未验证焦点顺序、未验证 Markdown 正文的标题/表格/代码块/任务列表在无障碍树中的角色映射（探针仅覆盖表单控件与标题；截图中的 Markdown 语义说明是计划项，不是已验证结果）。
- 真实 VoiceOver 需要人工在实机开启后走查；阶段 2 完成聊天页后统一做一轮。

---

## 阶段 0 计划（执行前制定）

1. 拉取并通读 `mygo` 与 `lobe-mygo` 源码/示例，锁定兼容版本并记录理由（见 `docs/versions.md`）。
2. 在 `internal/probe` 下为七项能力各写一个探针页面，统一由原生外壳（毛玻璃侧栏 + 隐藏标题栏 + 原生菜单）承载，入口 `main.go` 支持 `-probe ime|list|motion|md|chrome|web|a11y`。
3. 用 `ui.NewTester` 编写无头测试覆盖 IME、列表、动画、Markdown 复制、无障碍；对 WebView 与真实帧采样使用实机运行取证。
4. 实机逐个运行探针，用 `Window.CapturePage()` 保存截图到 `docs/evidence/`，运行日志写入同目录。
5. 汇总为 `docs/feasibility.md`，编译/静态检查/测试通过后提交 git。

## 主要风险（阶段 0 视角）

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| LaTeX 无内置渲染器 | 公式只能显示 TeX 源码 | 阶段 2 评估自研子集排版或引入渲染器；先保证 TeX 源码可读、可复制 |
| 真实登录页未知（验证码/第三方登录/风控） | 登录与 Cookie 抓取方案可能需调整 | 阶段 1 先实测登录并记录；WebView 已验证可跑脚本、读 HttpOnly Cookie |
| 真实 IME 候选窗、VoiceOver、毛玻璃、浅色外观未经人工验收 | 可能存在实机体验问题 | 保留探针页与验收清单，阶段 2–3 人工逐项确认 |
| 动画帧率采样包含被遮挡时的离群长帧 | 最大帧间隔数据偏保守 | 验收时前台重测；阶段 3 对流式渲染做帧耗时压测 |
| mygo 锁定 `v0.10.0`，上游 main 已切新引擎 | 无法直接跟进新 API/修复 | 阶段 0 决定锁定以保证 lobe-mygo 可用；如需升级 v1 需独立评估重写成本 |
| 大文档增量 Markdown 性能未压测 | 长对话可能掉帧 | 阶段 3 做基准测试与分块缓存 |

## 复现命令

```bash
cd /Users/shaoao/coding/deepmac
go build ./... && go vet ./... && go test ./... -count=1

# 实机运行某个探针
go run . -probe chrome

# 实机运行并保存当前帧（-delay 控制等待）
go run . -probe md -delay 5s -shot docs/evidence/04-markdown.png

# WebView 探针（输出 7 项检查日志）
go run . -probe web -delay 5s -shot docs/evidence/06-webview.png
```

## 证据文件清单

| 文件 | 内容 |
| --- | --- |
| `docs/versions.md` | 版本锁定、环境、关键 API 结论 |
| `docs/evidence/01-ime.png` | 中文输入法探针实机帧 |
| `docs/evidence/02-list.png` | 1000 条列表实机帧（构建 28 行、0.84 ms） |
| `docs/evidence/03-motion.png` | 动画探针实机帧（143.0 fps / 6.99 ms 平均） |
| `docs/evidence/04-markdown.png` | 流式 Markdown 完成态实机帧（Revealed=是，含代码高亮/表格/任务列表/TeX 源码） |
| `docs/evidence/05-chrome.png` | 毛玻璃侧栏、隐藏标题栏、原生菜单探针实机帧 |
| `docs/evidence/06-webview.png` | WebView 探针实机帧（7/7 通过） |
| `docs/evidence/07-a11y.png` | 无障碍表单探针实机帧 |
| `docs/evidence/webview-runtime.log` | WebView 实机运行日志（7/7 OK） |
