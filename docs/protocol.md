# DeepMac 协议观察与传输层（阶段 1）

涉及主机的敏感值（Cookie、`Authorization`、Token、`Set-Cookie`）一律不出现在本文档、日志、截图或测试夹具中。本文只记录接口形状与实现选择。

## 1. 传输模型

- **主聊天 UI**：原生 mygo 窗口（会话列表、对话流、输入框、设置），不承载网页。
- **WebKit WebView**：仅用于用户手动完成 DeepSeek 网页登录 / 验证码 / 二次验证 / 第三方登录回调。它是主窗口内嵌的一个页面：未登录时显示为登录界面，登录后隐藏但保留页面，不会另开第二个窗口。
- **BridgeTransport（默认且唯一启用）**：所有业务请求由主窗口内已登录页面（不可见时仍保留）的注入脚本 `window.__deepmac` 以同源 `fetch` 发出，凭证由 WKWebView 自身的 Cookie 存储携带；原生层只接收 JSON 结果，不读取、不落盘 Cookie 或 Token。
- **DirectTransport**：仅保留接口桩，所有方法返回 “direct mode is experimental and disabled in this build”。设置页中该项禁用并标注风险。Direct 模式会跳过页内上下文、显著提高风控概率。

## 2. 响应信封

DeepSeek 网页接口存在两套信封，桥接层 `bizOf()` 兼容二者：

1. 顶层错误：`{"code":40002,"msg":"Missing Token","data":null}`（`code != 0` 视为错误）。
2. 业务信封：`{"code":0,"data":{"biz_code":0,"biz_data":...}}`；`biz_code != 0` 视为业务错误，特别地 `history_messages` 的 `biz_code == 1` 表示会话无效（`Invalid`），状态层将其视为可恢复错误。

## 3. 已观察并实现的接口

| 方法 | 路径 | 用途 | 依赖页内会话 | 备注 |
| --- | --- | --- | --- | --- |
| GET | `/api/v0/users/current` | 当前用户信息 / 登录态校验 | 是 | 需要 `x-client-locale: zh_CN` |
| GET | `/api/v0/chat_session/fetch_page` | 会话分页（`lte_cursor.pinned`、`lte_cursor.updated_at`、`count`、`mode=lte`） | 是 | 游标分页，支撑“加载更多对话” |
| GET | `/api/v0/chat/history_messages` | 拉取会话历史（`chat_session_id`） | 是 | `biz_code=1` 视为 Invalid |
| POST | `/api/v0/chat_session/create` | 新建会话 | 是 | |
| POST | `/api/v0/chat_session/delete` | 删除会话 | 是 | |
| POST | `/api/v0/chat_session/update_title` | 重命名（或标题更新） | 是 | |
| POST | `/api/v0/chat/create_pow_challenge` | 获取 PoW 挑战（`target_path`） | 是 | 配合 `DeepSeekHashV1`（Keccak-f1600）本地求解 |
| POST | `/api/v0/chat/completion` | 发送消息并接收 SSE | 是 | 响应头 `X-DS-PoW-Response` 携带 base64 PoW 结果 |
| POST | `/api/v0/chat/stop_stream` | 停止生成 | 是 | 需要会话 ID 与响应消息 ID（若已获得） |
| POST | `/api/v0/users/logout` | 退出登录 | 是 | 同时清本地缓存并回登录页 |

未在请求中携带浏览器 UA 的直连请求会被网关返回 429；BridgeTransport 天然运行在 WebView 页内，请求 UA/指纹与页面一致。

## 4. `/api/v0/chat/completion` 的 SSE 事件

从页面 `fetch` 响应流读取后，桥接层归一为以下内部事件并经 `fetchShim` 回传原生层：

| 事件 | 含义 | 状态层处理 |
| --- | --- | --- |
| `ready` / `meta` | 流已建立、消息元信息 | 标记正在生成，记录响应消息 ID |
| `delta` | 增量片段（思考 / 正文） | 解析片段类型，追加到 `thinking` / `content` |
| `title` | 服务端生成/更新会话标题 | 更新会话标题并刷新列表 |
| `hint` | 服务端提示（限流、内容等） | 显示非阻塞提示条 |
| `close` | 流正常结束 | 收尾本轮状态并持久化 |
| `error` | 传输或协议错误 | 标记消息错误，保留已收到的部分内容 |
| `finish` | 生成结束标记 | 触发收尾 |

`chat/completion` 的错误同样可能以两套信封出现，桥接层按 §2 统一解析。停止生成先调用 `stop_stream`，随后本地立即将消息置为“已停止生成”，并保留已有内容。

## 5. 重试与退避

`bridge.callAPI` 对可重试失败执行最多 3 次重试：

- 基础退避 400 ms，限流场景 1200 ms，指数增长，上限 8 s，附 ±25% 抖动；
- 指标 `BridgeMetrics{Calls, Retries, Injections, NetworkFails, LastCallMs}` 仅统计次数与耗时，不含请求内容与凭证；
- 页内 `window.__deepmac` 脚本注入失败或 WebView 销毁时，传输层返回明确错误，状态层将其映射为“离线，保留缓存内容”，不误判为登出。

## 6. 登录态与隐私边界

- 登录由用户在内置 WebView 内手动完成；DeepMac 不读取、不保存密码，不自动填表，不绕过验证码。
- 启动时先展示本地缓存 UI，再后台静默校验；仅当服务端明确返回未登录/凭证失效时，才引导重新登录。网络错误不会触发登出。
- 本地 SQLite 只存：会话标题、消息内容（思考/正文/状态）、设置与时间戳；不存 Cookie / Token / Authorization。
- `scripts/check-secrets.sh` 在提交前扫描暂存文件中的凭据模式（Cookie/Authorization 头、Bearer、JWT、`sk-`、会话赋值、私钥），只输出 `file:line:rule`，不打印命中值。

## 7. 单窗口内嵌登录流程（修订）

- 启动仅创建一个 1120×780 窗口；无缓存时直接在该窗口显示登录页，有缓存时先显示原生缓存界面并后台探测。
- 登录页顶部 44 pt 为原生拖拽区（红绿灯位于其左侧），右侧“重新加载”与“稍后进入”。
- 服务端明确未登录或用户主动登录 / 退出时，同一窗口切到登录页；登录成功后自动收起登录页并进入原生对话。
- “稍后进入”后仍可在顶部提示条点“登录”回到登录页；网络错误只显示离线/重试提示，不强制跳登录。
- 退出登录会清缓存、回登录页并**重新启动登录态监视**；重新登录成功后再次自动切换。

## 8. 待实测项

真实账号登录与在线 Bridge 链路（历史拉取、发送、首字延迟、吞吐、停止、429 退避、重启保持登录、凭证失效表现）需要在用户手动完成 WebView 登录后进行；当前仓库不包含任何真实账号数据。
