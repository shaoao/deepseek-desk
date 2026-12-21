# DeepSeek Desk

一个用 **Go + [MyGo](https://github.com/egoist/mygo)** 构建的 macOS 原生 DeepSeek 桌面客户端。界面由 MyGo 的 GPU 原生绘制能力与系统 SF Symbols 构成，不依赖 Electron、WebView 或网页套壳；所有请求走 **DeepSeek 官方 API**，不读取浏览器登录态、不模拟网页协议，从根源上规避风控问题。

> 本项目是一个独立的第三方客户端，与 DeepSeek 官方没有隶属关系。使用前请自行准备 DeepSeek 开放平台的 API Key。

## 界面预览

| 欢迎页 | 对话页 |
| --- | --- |
| ![欢迎页](docs/screenshots/welcome.png) | ![对话页](docs/screenshots/chat.png) |

| 深色模式 | 设置 |
| --- | --- |
| ![深色模式](docs/screenshots/chat-dark.png) | ![设置](docs/screenshots/settings.png) |

## 核心特性

- **官方 API 流式对话**：`POST /chat/completions`，SSE 增量渲染；自动重试限流与临时故障，内容输出后不重试，避免重复生成。
- **深度思考**：支持 `thinking` 开关与 `reasoning_effort`（低 / 高 / 最高）；思考过程独立折叠展示，并统计思考用时。联网搜索时按官方协议完整回传 `reasoning_content`。
- **官方服务端联网搜索**：声明 `deepseek_web_search` / `deepseek_read_url` 工具，搜索与网页读取全部在服务端完成；解析 `server_tool_event`、`server_tool_calls` 与 `annotations`，展示搜索词、引用来源及跳转链接。
- **语音朗读（TTS）**：优先调用 DeepSeek 官方 `/v1/tools/tts`（Stella 女声 / Tide 男声），失败时自动回退到 macOS 系统语音；Markdown 会先转为适合朗读的纯文本；支持自动朗读与试听。
- **完整会话管理**：多会话、自动生成标题、置顶、重命名、全文搜索、删除撤销、清空、重新生成、停止生成、导出 Markdown。
- **账户与模型**：从 `/models` 拉取模型列表并展示上下文长度；从 `/user/balance` 展示余额；API Key 保存在 macOS 钥匙串（也可用 `DEEPSEEK_API_KEY` 环境变量预置）。
- **Apple 风格原生 UI**：隐藏标题栏 + 系统毛玻璃侧栏、SF Symbols、圆角卡片、细腻阴影；浅色 / 深色 / 跟随系统；字号可调；每个页面与操作都带过渡动画，弹簧与缓动曲线混合使用，并遵循系统「减弱动态效果」设置。
- **快捷键与命令面板**：`⌘K` 命令面板、`⌘N` 新对话、`⌘,` 设置、`⌘\` 侧栏、`⌘⇧S` 导出、`Esc` 停止生成。

### 与网页版的功能边界

以下能力未实现，原因是它们依赖网页登录态或平台侧账号体系，走这类路线会引入风控与账号安全风险，与本项目的设计目标冲突：

- 网页登录 / 注册、手机号验证码、会员与充值页面（请前往开放平台管理）；
- 对话云端同步与分享链接（本地会话存储在 `~/Library/Application Support/DeepSeek Desk/`）；
- 文件上传 / 知识库与图片识别（当前官方 Chat Completions 文本接口未提供等价能力）。

其余高频能力——流式回答、思考链、联网搜索、来源引用、语音朗读、Markdown 渲染、会话管理——均已覆盖。

## 安装与运行

### 直接使用

从 [Releases](https://github.com/shaoao/deepseek-desk/releases) 下载 `.dmg`，拖入「应用程序」即可。首次打开若被系统拦截，请在「系统设置 → 隐私与安全性」中允许。

### 从源码构建

环境要求：macOS 14+、Go 1.27.3+（MyGo 工具链会自动通过 `go tool` 使用）。

```bash
git clone https://github.com/shaoao/deepseek-desk.git
cd deepseek-desk
go tool mygo dev       # 开发模式
go tool mygo build     # 生成 .app 与 .dmg，位于 build/darwin-arm64/
```

## 配置 API Key

1. 前往 [DeepSeek 开放平台](https://platform.deepseek.com/api_keys) 创建 API Key；
2. 打开应用，进入「设置 → 账户」，粘贴 Key，点击「验证并保存」；
3. 验证通过即会拉取模型列表与账户余额。Key 通过 MyGo 的 `Secrets` 存入 macOS 钥匙串，不会写入会话文件，也不会上传到任何第三方服务器。

也可以在启动前设置环境变量 `DEEPSEEK_API_KEY`，应用会优先读取它。

## 测试

```bash
go test ./...            # 单元测试（含 SSE 解析、重试、会话、存储、界面渲染）
go test -race ./...      # 竞态检测
SHOTS_DIR=/tmp/shots go test -run TestRenderShots .   # 导出浅色/深色界面截图
```

测试使用本地 `httptest` 服务模拟 DeepSeek 响应，不需要真实 API Key，也不会访问网络。

## 项目结构

| 文件 | 职责 |
| --- | --- |
| `main.go` | 应用入口、窗口配置、钥匙串读写 |
| `api.go` | 官方 API 客户端：SSE 流式解析、重试、错误映射、模型与余额 |
| `app.go` | 应用状态：发送、取消、上下文构造、朗读、会话管理、导出 |
| `model.go` | 设置 / 会话 / 消息模型、本地存储、搜索分组、朗读文本提取 |
| `tts.go` | DeepSeek 官方 TTS 与 macOS `say` 回退 |
| `theme.go` | 品牌色板、MyGo 主题、Markdown 主题、动效令牌 |
| `view.go` | 根视图、欢迎页、顶栏、命令面板、快捷键 |
| `sidebar.go` | 侧栏、会话列表、分组、搜索、余额入口 |
| `chat.go` | 消息列表、Markdown、思考链、来源面板、消息操作 |
| `composer.go` | 输入框、深度思考 / 联网搜索开关、发送按钮 |
| `settings_ui.go` | 设置面板：账户、模型、外观、语音、搜索、关于 |
| `icons.go` | SF Symbols 封装与品牌标识 |
| `resources/icon.png` | 应用图标 |

## 设计说明

设计上下文记录于 `.impeccable.md`：品牌个性为「沉静、克制、精密」，以内容优先、每个操作都有回应、弹簧与缓动混用、真实状态、可访问性为五条原则。动画按 100/300/500 毫秒三档组织：微交互 100–160ms，页面过渡 260–420ms，入场与呼吸动效 520ms 以上；退出动画约为进入的 75%，并尊重系统「减弱动态效果」。

## 致谢

- [MyGo](https://github.com/egoist/mygo)：轻量、原生的 Go GUI 框架。
- [MyDouyin](https://github.com/margbug01/MyDouyin)：在架构分析与原生桌面化思路上提供了重要参考；本项目未使用任何逆向协议。
- [DeepSeek](https://www.deepseek.com/)：提供官方 API 与模型能力。

## 许可

MIT License。详见 [LICENSE](LICENSE)。
