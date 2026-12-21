# DeepMac

> **非官方客户端**：DeepMac 是第三方开源实验项目，与 DeepSeek 官方无关。它不调用官方 API、不需要 API Key；登录态由用户在应用内嵌的系统 WebView 中访问 chat.deepseek.com 手动建立。

DeepMac 是一个原生 macOS DeepSeek 网页版客户端：只有一个主窗口。聊天界面由 mygo 原生控件绘制（会话列表、对话流、输入框、设置、动效）；未登录时同一窗口内嵌 WebKit 登录页（可拖动顶部栏移动窗口），登录成功后自动切回原生对话，WebKit 页面隐藏但保留会话并继续作为页内 Bridge 请求宿主。

## 功能

- 原生窗口：无标题栏、左上角原生红绿灯；纯黑白灰界面，深色 / 浅色 / 跟随系统。
- 侧边栏：毛玻璃材质、弹簧收起/展开（⌘\\）、新对话（⌘N）、搜索入口（⌘K）、会话行“…”菜单（重命名 / 置顶 / 分享 / 删除，删除带居中确认弹框）；会话按 今天/昨天/7 天内/30 天内/具体日期 分组，触底自动懒加载（无“加载更多”按钮），列表底部毛玻璃渐隐；底部账号区显示真实头像、昵称与连接状态，设置按钮为齿轮图标。
- 对话流：虚拟化列表、消息弹簧入场、逐词流式淡入、呼吸等待点、停止生成、复制整条回答、错误/停止/超时状态保留、顶部毛玻璃模糊过渡；富思考过程默认展开可折叠，折叠/展开使用缓动高度与透明度过渡且不重叠——思考段落按 Markdown 增量渲染（含代码框与复制），长思考流式时只渲染最近 3000 字并可一键展开全部，保证内容再多也流畅；“搜索到 N 个网页”站点徽标（站点图标、可点击，点击后在右侧滑出“搜索结果”面板，点击面板外空白处动画收起）、“浏览 N 个页面”可点击标题，富片段随本地缓存持久化。
- 引用与来源：正文中的 `[reference:N]` 渲染为灰色数字胶囊（数字垂直居中），悬浮即显示来源卡片（站点图标 + 站名 + 日期 + 标题 + 摘要）；点击胶囊或答案底部“N 个网页”按钮可打开右侧搜索结果面板。
- 消息操作栏：每条回答下方提供 复制 / 重新生成 / 喜欢 / 不喜欢 / 朗读 / 分享 / 本轮消耗额度 与“N 个网页”按钮，带忙碌加载态与轻量过渡；喜欢/不喜欢激活时使用主题色填充图标，使用服务端 `GOOD`/`BAD` 协议；分享自动成对提交用户问题与回答；用量弹框居中显示在毛玻璃背景上，完整解析 `usage_breakdown`（标题、说明、徽标、分节单价/用量/金额、提示与对话长度占比），服务端未返回明细时按父问题/回答 token 与 DeepSeek 标准/空闲时段价格本地估算；设置中开启“显示生成统计”后，回答下方显示带平滑数字动画的输出速度、token 用量与用时。
- 编辑与附件：用户消息可二次修改（铅笔 → 内联编辑框，蓝边、回形针、取消、发送，Enter 发送 / Esc 取消）；输入框与编辑框支持回形针选文件与 ⌘V 粘贴截图，最多 20 个、每个 ≤100 MB，上传经 PoW 走 `/api/v0/file/upload_file`，并轮询 `/api/v0/file/fetch_files` 直到解析完成后再携带 `ref_file_ids` 发送或编辑重发。
- 朗读与导航：答案通过 DeepSeek 服务端 TTS 朗读——页内获取 `tts` 票据后连接 `/api/v0/chat/tts/` WebSocket，按会话与消息 ID 合成并流式回传 24 kHz 单声道 PCM，原生音频输出带 300 ms 预缓冲，支持 0.75x / 1x / 1.25x / 1.5x / 2x 保持音调的倍速；朗读中喇叭变为 4 根跳动音柱，再次点击、切换音色、倍速或会话切换即停止；设置里可选朗读音色（贝壳 / 白浪 / 海星 / 暗潮，对应服务端 mira / echo / stella / tide）；窗口右侧消息导航条一列刻度，当前条为蓝色长条，悬浮显示问题摘要卡片、点击跳转。
- 设置：居中左右分栏对话框（左侧分类列表 + 右侧内容），毛玻璃背景；外观主题与五种主题色（深海蓝 / 青碧 / 松绿 / 暖橙 / 绯粉）、对话默认开关与“显示生成统计”、阅读样式（字体大小 12–22、行间距、字间距，带实时预览，作用于回答、思考、用户消息与输入框）、朗读音色与倍速、连接说明、账号与缓存（头像、昵称、账号 ID 可复制、连接状态与本地缓存统计）。
- 全文搜索：⌘K 或侧边栏搜索按钮打开居中毛玻璃搜索弹框，调用 `/api/v0/index/prepare` 与 `/api/v0/index/query`（SSE），实时搜索全部对话标题与消息内容，结果按主题色高亮关键词并显示时间、角色图标与摘要；点击结果跳转会话并定位到匹配消息。
- 输入卡：毛玻璃圆角卡片、自动 1–8 行、Enter 发送 / Shift+Enter 换行 / Esc 停止、深度思考与联网搜索开关、发送↔停止形变按钮；附件缩略图预览行。
- 渲染：GFM 表格、任务列表、删除线、引用、代码高亮与一键复制；`html` 代码块带“运行”按钮，一键写入临时文件并在默认浏览器打开预览（不额外嵌入 WebView）；**LaTeX 公式由纯 Go 排版器 untie 原生渲染**（内嵌 NewCMMath 字体，离线可用）；未闭合代码块/公式在流式过程中以占位符平滑过渡。
- 性能：思考区 Markdown 增量渲染 + 尾部窗口、引用改写按消息增量缓存、流式 token 事件 6 ms 合并刷新、滚动条独立留白不遮挡圆角行；-perf 压测长思考 + 流式回答保持满帧。
- 本地缓存：SQLite 保存会话标题、消息与设置；启动先上屏缓存，后台校验登录态；离线不误判登出。
- 隐私：不读取/保存密码，不自动填表；页面短期令牌只在页内注入脚本中使用，不进入 Go、日志或磁盘；日志、测试、提交均不含凭证；`scripts/check-secrets.sh` 在提交前扫描。
- 会话保持：登录态存于应用专属的持久 WebKit 会话（Bundle ID `app.deepmac.client` → `~/Library/WebKit/app.deepmac.client`）；只要不退出登录，后续更新重新打包无需再次登录。

## 构建与运行

要求：macOS 15+、Go 1.27+（Apple Silicon 已验证）。

```bash
go build -o bin/deepmac .
./bin/deepmac
```

首次启动直接在唯一窗口内显示 DeepSeek 登录页；手动登录成功后自动进入原生对话并同步会话。也可点右上角“稍后进入”先查看本地缓存，之后用提示条里的“登录”回到内嵌登录页。

开发/预览参数：

| 参数 | 用途 |
| --- | --- |
| `-version` | 打印版本 |
| `-diag` | 打印本地数据目录 |
| `-open-settings` | 启动即打开设置 |
| `-settings-tab appearance\|chat\|reading\|voice\|connection\|account` | 配合 `-open-settings` 打开指定设置分栏 |
| `-preview-session <id>` | 启动时选中指定缓存会话（开发预览） |
| `-open-usage` | 启动即打开最新一条含用量消息的居中用量弹框（开发预览） |
| `-open-search` | 启动即打开搜索弹框并填入示例结果（开发预览） |
| `-collapsed` | 启动即折叠侧边栏 |
| `-skip-login` | 启动直接进入原生对话界面（跳过内嵌登录页，开发预览） |
| `-force-theme light\|dark\|system` | 覆盖外观（写入本地设置） |
| `-demo-stream` | 离线合成流式回答演示（不触网） |
| `-shot <png> [-shot-delay 2.5s] [-shot-quit]` | 窗口截图 |
| `-perf <json> [-perf-secs 12]` | 离线帧时间采样，输出 JSON |

环境：`DEEPMAC_HOME` 可覆盖本地数据目录（默认 `~/Library/Application Support/DeepMac`）。

## 测试

```bash
go test ./...
go vet ./...
```

## 打包

```bash
./scripts/package.sh
```

产物：`dist/DeepMac.app` 与 `dist/DeepMac-0.4.0-arm64.dmg`。构建脚本执行 ad-hoc 签名（`codesign --sign -`），**未做 Apple 公证**；分发到其他机器时首次打开需在“系统设置 → 隐私与安全性”允许，或使用自己的 Developer ID 重签。证书与公证说明见脚本内注释。

## 文档

- [`docs/protocol.md`](docs/protocol.md)：接口观察、BridgeTransport 与隐私边界
- [`docs/rendering.md`](docs/rendering.md)：公式三种方案对比（untie / 自研 / KaTeX）、流式占位、动效令牌
- [`docs/features.md`](docs/features.md)：功能清单与验收状态
- [`docs/evidence/deepseek-stage1/`](docs/evidence/deepseek-stage1/)：界面截图、帧时间 JSON、证据说明
- [`docs/version-migration.md`](docs/version-migration.md)、[`docs/login-gate.md`](docs/login-gate.md)、[`docs/feasibility.md`](docs/feasibility.md)

## 已知限制

- 登录、历史同步与发送依赖 chat.deepseek.com 页面接口，接口变化可能导致失效；本项目仅对观察到的页面协议做了适配。
- 设置中的“实验性直连”禁用且不提供实现：跳过页内上下文会显著提高风控概率。
- 第三方登录（如 Google/微信）在 WKWebView 内的回调可用性未实测。
- 60/120 Hz 外接显示器、真实账号在线吞吐与首字延迟、VoiceOver 与输入法候选窗位置需人工验收，详见 `docs/features.md`。
- 本次离线帧时间采样见 `docs/evidence/deepseek-stage1/`；真实网络与前台滚动性能以人工实测为准。

## 许可

代码仅供学习与个人使用；DeepSeek 名称与商标归其权利人所有。内嵌数学字体为 GUST Font License（见 `internal/mathrender/assets/` 许可文件）。
