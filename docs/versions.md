# 依赖版本锁定（阶段 0）

记录日期：2026-12-21

## 运行环境

| 项目 | 值 |
| --- | --- |
| macOS | 15.7.4（24G517），Apple M4 |
| 显示 | 1920 × 1080 @ 160 Hz（`UI Looks like: 1920 x 1080 @ 160.00Hz`） |
| Go | go1.27.3 darwin/arm64 |
| 工作区 | `/Users/shaoao/coding/deepmac` |

## 锁定的依赖

| 模块 | 版本 | 说明 |
| --- | --- | --- |
| `github.com/egoist/mygo` | `v0.10.0` | 官方仓库，即时模式 UI（`ui.Column(c)`、`c.Shortcut`、`ui.Local` 等） |
| `github.com/lobehub/lobe-mygo` | `v0.0.0-20261204063053-301314e86855` | 提交 `301314e8685532d0a8b8225930d120a20a6dd504`（2026-12-04），要求 `mygo v0.10.0` |
| `github.com/ebitengine/purego` | `v0.11.1` | 间接依赖 |
| `github.com/go-text/typesetting` | `v0.3.5` | 间接依赖 |
| `golang.org/x/image` | `v0.46.0` | 间接依赖 |
| `golang.org/x/net` | `v0.59.0` | 间接依赖 |
| `golang.org/x/text` | `v0.43.0` | 间接依赖 |

完整校验见 `go.mod` 与 `go.sum`。

## 为什么不使用 mygo main

- mygo main（`v1.0.0-beta.14`，2026-12-17）已切换为保留 / 信号引擎：`ui.Column()` 不再接收 `*ui.Context`，`ui.Color` 等即时模式 API 被移除。
- lobe-mygo main（`301314e8`，2026-12-04）仍固定依赖 `mygo v0.10.0` 的即时模式 API（`pkg/theme/tokens_gen.go:9` 使用 `ui.Color`）。将二者直接组合编译失败：
  `pkg/theme/tokens_gen.go:9:28: undefined: ui.Color`。
- 因此在阶段 0 由用户确认锁定 **`mygo v0.10.0` + `lobe-mygo 301314e8`**。后续如升级 mygo 到 v1.x，需要整体重写 UI 层，不在阶段 0–7 范围内。

## 依赖源码中影响实现的关键结论

1. **`Page.EvalContext(ctx, code)`**（`mygo@v0.10.0/window.go:1853`）把脚本作为 async 函数体执行：单表达式直接求值；多语句必须显式 `return`，否则返回空。会等待 Promise。
2. **WebView 初始文档是 `about:blank`**，其 `document.readyState` 已经是 `complete`；探针必须等到目标 URL / 页面标记出现后再执行检查（本阶段曾因此出现一次误报，已修复）。
3. **`Window.CapturePage()`**（`mygo@v0.10.0/window.go:1811`）对 Content 窗口通过 `ui` 的 `windowHost.capture()`（`ui/window.go:725`）把最近一帧重新光栅化为 PNG，可在无屏幕录制权限时留下实机帧证据；它不包含独立合成层的 WKWebView 内容。
4. **`markdown.Revealed(el)`** 只有在流式文本全部显示且淡入结束后才为 true；流式结束切到 `markdown.View` 后仍需要帧驱动与约 300 ms 淡入时间；`View` 在 reveal/fade 期间会自动请求 `AnimationFrame`。
5. **`ui.ListState.Key`** 必须返回稳定键；探针中若在结构体值拷贝上捕获状态会导致 `Prepend` 后锚定失效，键函数必须在指针接收者的 `View` 中绑定到最新切片。
