# DeepMac 协议观察与传输层（阶段 1）

涉及主机的敏感值（Cookie、`Authorization`、Token、`Set-Cookie`）一律不出现在本文档、日志、截图或测试夹具中。本文只记录接口形状与实现选择。

## 1. 传输模型

- **主聊天 UI**：原生 mygo 窗口（会话列表、对话流、输入框、设置），不承载网页。
- **WebKit WebView**：仅用于用户手动完成 DeepSeek 网页登录 / 验证码 / 二次验证 / 第三方登录回调。它是主窗口内嵌的一个页面：未登录时显示为登录界面，登录后隐藏但保留页面，不会另开第二个窗口。
- **BridgeTransport（默认且唯一启用）**：所有业务请求由主窗口内已登录页面（不可见时仍保留）的注入脚本 `window.__deepmac` 以同源 `fetch` 发出，凭证由 WKWebView 自身的 Cookie 存储与页面会话携带；原生层只接收 JSON 结果，不读取、不落盘 Cookie 或 Token。
  - 实测发现 `/api/v0/users/current` 等接口仅带 Cookie 会返回 `40002`（Missing Token）；Web 客户端把短期用户令牌保存在页面自身的 `localStorage["userToken"]`（一个 JSON 包装，取其中 `.value` / `.token`）。注入脚本在**页内**读取该值并在每次 `fetch` 头中加入 `Authorization`，令牌不跨进程边界进入 Go、不写日志、不落盘。原生层只通过桥接函数拿业务 JSON（不含该响应头）。
- **DirectTransport**：仅保留接口桩，所有方法返回 “direct mode is experimental and disabled in this build”。设置页中该项禁用并标注风险。Direct 模式会跳过页内上下文、显著提高风控概率。

## 2. 响应信封

DeepSeek 网页接口存在两套信封，桥接层 `bizOf()` 兼容二者：

1. 顶层错误：`{"code":40002,"msg":"Missing Token","data":null}`（`code != 0` 视为错误）。
2. 业务信封：`{"code":0,"data":{"biz_code":0,"biz_data":...}}`；`biz_code != 0` 视为业务错误，特别地 `history_messages` 的 `biz_code == 1` 表示会话无效（`Invalid`），状态层将其视为可恢复错误。

## 3. 已观察并实现的接口

| 方法 | 路径 | 用途 | 依赖页内会话 | 备注 |
| --- | --- | --- | --- | --- |
| GET | `/api/v0/users/current` | 当前用户信息 / 登录态校验 | 是（Cookie + 页内令牌） | `x-client-locale: zh_CN`；`biz_data.id`、`id_profile.name`、`id_profile.picture`（头像 URL，64 字节） |
| GET | `/api/v0/chat_session/fetch_page` | 会话分页（`lte_cursor.pinned`、`lte_cursor.updated_at`、`count`、`mode=lte`） | 是 | 仅 GET（POST 返回 405）；`updated_at` 为带小数的秒（float），状态层转毫秒；`has_more` 控制“加载更多对话” |
| GET | `/api/v0/chat/history_messages` | 拉取会话历史（`chat_session_id`） | 是 | `biz_code=1` 视为 Invalid；`message_id` / `parent_id` / `current_message_id` 为 JSON 数字（兼容字符串），`inserted_at` 为 float 秒；`current_message_id` 位于 `chat_session` 内 |
| POST | `/api/v0/chat_session/create` | 新建会话 | 是 | |
| POST | `/api/v0/chat_session/delete` | 删除会话 | 是 | |
| POST | `/api/v0/chat_session/update_title` | 重命名（或标题更新） | 是 | 请求体 `{chat_session_id, title}`；返回 `biz_data.title` |
| POST | `/api/v0/chat_session/batch_update_pinned` | 置顶 / 取消置顶 | 是 | 请求体 `{chat_session_ids:[id], pinned:bool}`；置顶会话排在列表最前 |
| GET | `/api/v0/index/prepare` | 准备全文搜索索引 | 是 | 返回 `biz_data:null` 视为成功 |
| POST | `/api/v0/index/query` | 全文搜索（SSE） | 是 | 请求体 `{query, before_seq_id}`；首页 `before_seq_id` 省略或 `null`，翻页传上一页 `status.queried_seq_id`；SSE `event:` 为 `item`（消息命中）、`chat_session_title_item`（标题命中）、`status`（`queried_seq_id:"0"` 表示无更多）、`close`（`success/invalid_query/timeout/error`）；`content` / `chat_session_title` / `title` 为 `{parts:[{text,highlight}],is_begin,is_end}`，`timestamp` 为浮点秒 |
| POST | `/api/v0/chat/create_pow_challenge` | 获取 PoW 挑战（`target_path`） | 是 | 配合 `DeepSeekHashV1` 本地求解，见 §4 |
| POST | `/api/v0/chat/completion` | 发送消息并接收 SSE | 是 | 请求头 `X-DS-PoW-Response` 携带 base64 PoW 结果；`parent_message_id` 必须是 JSON **数字**（字符串化数字会得到 HTTP 422）；`model_type:"default"` 与省略均可；`thinking_enabled` / `search_enabled` 均可用 |
| POST | `/api/v0/chat/stop_stream` | 停止生成 | 是 | 需要会话 ID 与响应消息 ID（若已获得） |
| POST | `/api/v0/users/logout` | 退出登录 | 是 | 同时清本地缓存并回登录页 |
| POST | `/api/v0/chat/regenerate` | 重新生成回答 | 是 | 请求体含会话 ID、`child_message_id`（数字）；返回 SSE 流，复用 `completion` 的流解析 |
| POST | `/api/v0/chat/edit_message` | 编辑用户消息并重发 | 是 | 请求体含 `chat_session_id`、`message_id`、`prompt`、`ref_file_ids`；返回 SSE 流 |
| POST | `/api/v0/chat/message_feedback` | 喜欢 / 不喜欢 | 是 | `message_id` + `feedback_type`，服务端线值为 `GOOD` / `BAD`（本地仍存 `LIKE` / `DISLIKE`，历史解析时归一）；结果写入本地 `messages.meta` 持久化 |
| POST | `/api/v0/share/create` | 生成分享链接 | 是 | 请求体 `{chat_session_id, message_ids}`；**消息必须成对出现**（否则业务码 6 `MESSAGES_MUST_APPEAR_IN_PAIRS`），分享回答时自动带上其父问题 `[userID, assistantID]`；返回分享 ID，客户端拼出 `https://chat.deepseek.com/share/<id>` 并复制到剪贴板 |
| POST | `/api/v0/file/upload_file` | 上传附件 | 是 | 先 `create_pow_challenge`（`target_path` 为该路径），再分块 `uploadBegin / uploadChunk / uploadFinish`（桥接辅助页内脚本），返回 `file-…` 字符串 ID；上传后状态为 `PENDING`，必须继续轮询 `GET /api/v0/file/fetch_files?file_ids=<id>` 直到 `SUCCESS` 才能放入 `ref_file_ids`，否则发送/编辑会返回业务码 9 |
| GET | `/api/v0/file/fetch_files?file_ids=<id>` | 查询附件解析状态 | 是 | 返回 `files:[{id,status,file_name,file_size,is_image,model_kind,token_usage,signed_path,width,height}]`；`PENDING/PARSING` 继续轮询，`SUCCESS` 可用，`FAILED/CONTENT_FILTER/CONTENT_EMPTY` 为解析失败 |
| GET | `/api/v0/chat/tts/voices` | 朗读音色列表 | 是 | 返回 `voices[{voice_id,name_i18n,description_i18n,gender,languages,demo_urls,is_default,color_palette}]`、`default_voice_id`、`current_voice_id`；当前账号为 mira（贝壳）、echo（白浪）、stella（海星）、tide（暗潮） |
| POST | `/api/v0/chat/tts/voice` | 设置当前音色 | 是 | 请求体 `{voice_id}`；切换后服务端持久化，客户端朗读自动使用新音色 |
| POST | `/api/v0/auth/ticket` | 获取 TTS 短时票据 | 是 | 请求体 `{scope:"tts"}`，返回 `biz_data.ticket`；票据只在页内脚本中使用，不进入 Go 或日志 |
| WS | `/api/v0/chat/tts/` | 服务端朗读合成 | 是 | 查询参数 `chat_session_id`、`message_id`、`ticket`、`mode=manual`、`format=pcm`；服务端按消息 ID 取正文合成，二进制帧为 4 字节大端序号 + s16le 单声道 24 kHz PCM；文本帧 `ready` / `finish`（`code=0` 成功，4 额度、5 限流、6/12 无内容或过滤、7/8 语言/音色不支持、11 禁止） |

未在请求中携带浏览器 UA 的直连请求会被网关返回 429；BridgeTransport 天然运行在 WebView 页内，请求 UA/指纹与页面一致。桥接请求同时携带 Web 端标识头 `x-client-bundle-id: com.deepseek.chat`、`x-client-platform: web`、`x-client-version: 2.10.2`、`x-client-locale: zh_CN`、`x-client-timezone-offset`（秒），以匹配服务端功能载荷（如 `usage_breakdown` 与全文搜索）。

## 4. PoW（`DeepSeekHashV1`）与页面头像

`POST /api/v0/chat/create_pow_challenge {"target_path":"/api/v0/chat/completion"}` 返回 `challenge{algorithm,salt,signature,difficulty,expire_at,challenge}`：

- `challenge` 是 64 位十六进制（32 字节）；`salt` 20 字符，`signature` 64 字符，`difficulty` 为搜索上界（如 144000），`expire_at` 为秒级时间戳。
- 哈希函数：SHA3-256 的 Keccak-f[1600]（rate 136 字节、capacity 64 字节，域分隔 `0x06`、末字节 `0x80`，输出 32 字节），但**跳过 Keccak 的第 0 轮，只执行第 1..23 轮**。
- 输入为 `salt + "_" + strconv(expire_at) + "_" + 十进制(answer)`；客户端在 `[0, difficulty)` 内搜索使摘要等于 `challenge` 的 `answer`。实现有快路径：前缀 + 20 位数字 ≤136 字节时直接构造单块吸收，每候选一次置换，无分配。仓库内 `pow_test.go` 固定了公开发表的测试向量与 3 个求解用例。
- 请求头 `X-DS-PoW-Response` 为 base64(JSON `{algorithm,challenge,salt,answer,signature,target_path}`)，不包含 `expire_at` / `difficulty`。
- `chat/completion` 的请求体（实测可用的最小集合）：`chat_session_id`、`parent_message_id`（首轮 `null`，后续为数字消息 ID）、`prompt`、`ref_file_ids:[]`、`thinking_enabled`、`search_enabled`、`source:null`、`action:null`、`preempt:false`，`model_type` 可省略或传 `"default"`。

头像：`users/current` 的 `id_profile.picture` 是一个 https 图片 URL。原生层优先直接 HTTPS 下载（带 `Referer` 与图片 `Accept`，上限 2 MB），失败时回退到已登录页面的 `fetch`（`credentials: "include"`，仅在 `content-type` 为 `image/*` 且 ≤2 MB 时返回 base64），再用内嵌解码器生成 `ui.Image`。头像 URL 与图片字节不写日志；下载在后台单飞执行，失败后进入 20 秒冷却并显示占位人形图标。

## 5. `/api/v0/chat/completion` 的 SSE 事件与片段模型

实测 SSE 由 `event:` 与 `data:` 块组成，`data` 为 JSON 补丁（`{p,o,v}` 或裸 `{v}`），桥接层在页内解析为语义事件后经 `pollStream` 回传原生层：

| SSE 形态 | 含义 | 归一事件 |
| --- | --- | --- |
| `event: ready` | `{request_message_id,response_message_id,model_type}` | `ready` |
| 首个 `data: {"v":{"response":{...}}}` | 完整响应对象（含 `fragments` 初始片段） | `meta`（完整片段快照） |
| `p:"response"`, `o:"BATCH"`, `v:[{p:"fragments",v:[...]}]` | 新增/替换片段快照（新思考段、搜索、打开页面等） | `meta`（完整片段快照，含富字段） |
| `p:"response/fragments/-N/content"` + `o:"APPEND"` 或裸 `{v:"..."}` | 追加当前片段内容 | `frag`（append/set） |
| `p:"response/fragments/-N/results|queries|result|status|elapsed_secs"` | 工具片段元数据更新（可能无 `o`，为省略的 BATCH 数组） | `fragmeta`（完整单片段替换） |
| `p:"response/accumulated_token_usage"` | 本轮累计 token 用量（首个响应对象中也可能直接带 `accumulated_token_usage`） | `tokens`（写入 `messages.meta`，供用量弹框显示） |
| `p:"response/usage_breakdown"` | 费用明细对象（按量计费账号在生成结束时返回；含 `title/description/badges/cost/footer{text,progress}/sections[{title,items[{title,subtitle,unit_price,quantity,cost,notices}],notices}]/notices`） | `usage`（原始 JSON 存入 `messages.meta`）；缺失时客户端按父问题 token（输入）与本轮累计 token（输出）及 DeepSeek 标准/空闲时段（00:30–08:30）价格本地估算 |
| `event: title` / `toast` / `hint` | 标题、服务端提示 | `title` / `hint` |
| `event: close` | 流逻辑结束 | `close` → `end` |
| `error`（HTTP 非 2xx 或读流异常） | 传输/协议错误 | `error`（仅含状态码与业务码） |

片段类型（`fragments[].type`）与字段：

- `THINK`：`content` + `elapsed_secs`（思考段耗时，秒）。
- `RESPONSE` / `TEMPLATE_RESPONSE`：正文 `content`，其中引用标记 `[reference:N]` 在原生展示前移除。
- `TOOL_SEARCH`：`content`（如“搜索到 N 个网页”/“Found N web pages”）、`queries:[{query}]`、`results:[{url,title,snippet,site_name,site_icon}]`、`status:"WIP|FINISHED"`。
- `TOOL_OPEN`：`result:{url,title,snippet,site_name,site_icon}`、`reference`、`status`；连续多个 `TOOL_OPEN` 在界面中合并为“浏览 N 个页面 + 可点击标题”。
- 负索引 `-1` 指最后一个片段、`-N` 指倒数第 N 个片段；省略 `o` 且 `v` 为 `{p,v}` 数组时按 BATCH 处理。
- 历史接口 `history_messages` 返回同样的富片段（含 `elapsed_secs`、`queries`、`results`、`result`），原生层持久化并原样还原思考/搜索过程。

`chat/completion` 的错误同样可能以两套信封出现，桥接层按 §2 统一解析。停止生成先调用 `stop_stream`，随后本地立即将消息置为“已停止生成”，并保留已有内容。

### TTS 流（页内 WebSocket）

- 页面脚本 `ttsStart` 先 `POST /api/v0/auth/ticket {scope:"tts"}`，再用票据打开 `wss://chat.deepseek.com/api/v0/chat/tts/?chat_session_id=…&message_id=…&ticket=…&mode=manual&format=pcm`；连接后服务端直接按消息 ID 合成，无需再发送正文。
- 文本帧：`{"event":"ready","audio_id":…,"format":"pcm","voice_id":…}`、`{"event":"finish","code":0,"msg":"success"}`；客户端每秒发送 `{"event":"ack","received_seq":N,"played_seq":N}`，停止时发送 `{"event":"abort","reason":"user_interrupt"}`。
- 二进制帧：前 4 字节为 big-endian `seq`，其后为 PCM。`format=pcm` 时为 s16le 单声道 24 kHz（每片约 4800 字节 = 100 ms），Go 侧 `pcmStreamDecoder` 转 float32 后交给 mygo `audio.NewPlayer` 播放，先预缓冲 300 ms；播放速度来自设置 `read_speed`（0.75x–2x），通过 `SetPreservesPitch(true).SetSpeed(speed)` 保持音调。
- 每个流有页内 ID；Go 侧的 `ttsPoll(id)` / `ttsStop(id)` 只作用于对应流，快速切换朗读消息不会互相打断。
- 错误码：4 今日朗读次数上限、5 操作频繁、6 无内容、7 当前语言不支持、8 该音色不支持当前语言、11 禁止、12 内容过滤；其余按朗读失败提示。

## 6. 重试与退避

`bridge.callAPI` 对可重试失败执行最多 3 次重试：

- 基础退避 400 ms，限流场景 1200 ms，指数增长，上限 8 s，附 ±25% 抖动；
- 指标 `BridgeMetrics{Calls, Retries, Injections, NetworkFails, LastCallMs}` 仅统计次数与耗时，不含请求内容与凭证；
- 页内 `window.__deepmac` 脚本注入失败或 WebView 销毁时，传输层返回明确错误，状态层将其映射为“离线，保留缓存内容”，不误判为登出。

## 7. 登录态与隐私边界

- 登录由用户在内置 WebView 内手动完成；DeepMac 不读取、不保存密码，不自动填表，不绕过验证码。
- 启动时先展示本地缓存 UI，再后台静默校验；仅当服务端明确返回未登录/凭证失效时，才引导重新登录。网络错误不会触发登出。
- 本地 SQLite 只存：会话标题、消息内容（思考/正文/状态）、设置与时间戳；不存 Cookie / Token / Authorization。
- `scripts/check-secrets.sh` 在提交前扫描暂存文件中的凭据模式（Cookie/Authorization 头、Bearer、JWT、`sk-`、会话赋值、私钥），只输出 `file:line:rule`，不打印命中值。

## 8. 单窗口内嵌登录流程（修订）

- 启动仅创建一个 1120×780 窗口；无缓存时直接在该窗口显示登录页，有缓存时先显示原生缓存界面并后台探测。
- 登录页顶部 44 pt 为原生拖拽区（红绿灯位于其左侧），右侧“重新加载”与“稍后进入”。
- 服务端明确未登录或用户主动登录 / 退出时，同一窗口切到登录页；登录成功后自动收起登录页并进入原生对话。
- “稍后进入”后仍可在顶部提示条点“登录”回到登录页；网络错误只显示离线/重试提示，不强制跳登录。
- 退出登录会清缓存、回登录页并**重新启动登录态监视**；重新登录成功后再次自动切换。
- 登录态监视只读取页内本地状态（`location.href`、`document.readyState`、令牌是否存在的布尔值），每 800 ms 一次；仅当这些状态变化或超过冷却时间（15 s / 认证失败 2→16 s 退避）才发一次 `users/current` 探测。探测失败时**绝不**主动重载或重定向页面，因此不会出现登录后反复刷新、无法进入原生界面的情况。
- 原生页面切换使用同级 Keyed 过渡：登录面板退出淡出+微缩，原生外壳淡入+0.985→1 缩放（280 ms ease-out，退出 180 ms）；欢迎页↔对话流同为 280 ms 淡入上移；会话切换 200 ms 淡入上移 8 pt；设置浮层缩放+淡入 220 ms（退出 140 ms）。

## 9. 实测记录

真实账号登录后已用脱敏探针与临时构建（Bundle ID `app.deepmac.client`，复用持久 WebKit 会话）实测：

- 启动后无需再次登录：日志显示 `app chat.deepseek.com/` → `current_user ok`（Bearer 注入生效）→ 切换原生对话，随后同步到真实会话列表（60 条）与历史消息（表格/引用/长文正常渲染）。
- 头像：`users/current` 返回 `id_profile.picture`，下载解码后侧栏底部显示真实头像；设置入口为齿轮图标。
- 完整发送流：`fetch_page` → 创建会话 → `create_pow_challenge`（64 hex、difficulty 144000）→ 本地求解 → `completion` SSE → `ready×1, meta×1, frag×7 (RESPONSE), title×1, close×1, end×1`（36 字符），随后删除测试会话成功。
- 修复后经真实 `Service.Send` 路径（临时测试会话，完成后删除）实测三轮：第 1 轮（草稿→创建会话）`status=ok`、正文 6 字；第 2 轮（同会话，`parent_message_id` 为数字，`model_type:"default"`）`status=ok`、正文 6 字；第 3 轮开启深度思考+联网搜索 `status=ok`、正文 176 字、思考 1625 字，片段序列 `[THINK, TOOL_SEARCH, THINK, TOOL_OPEN×5, THINK, RESPONSE]`；6 条消息全部持久化。此前界面发送失败（HTTP 422 “请求被服务端拒绝”）的根因是 `parent_message_id` 被序列化为字符串，已改为 JSON 数字并补回归测试。
- 界面实测（`cmd/seedpreview` 合成数据，截图 `08/09`）：侧栏按 今天/昨天/7 天内/30 天内/具体日期 分组，无“加载更多对话”按钮，滚动触底懒加载并在列表底部渐隐（毛玻璃渐隐层）；对话区显示“已思考（用时 N 秒）”、思考段落、“搜索到 N 个网页”+站点徽标、“浏览 N 个页面”+可点击标题。
- TTS 实测（真实登录态、只读探针）：`/api/v0/chat/tts/voices` 返回 4 个音色（mira/echo/stella/tide，当前 echo）；`auth/ticket` 成功；WebSocket `format=pcm` 对历史消息 `9c88d398-…/2` 返回 20 个 PCM 分片（94598 字节，约 1.97 秒，`ready` + `finish code=0`），经 `pcmStreamDecoder` 写入 WAV 经 `afinfo` 校验为 1 ch / 24000 Hz / Int16。
- 附件/反馈/分享/编辑实测（真实登录态，一次性测试会话已删除、分享已删除）：上传 PNG 后 `fetch_files` 经 `PARSING` → `SUCCESS`；带 `ref_file_ids` 的 `chat/completion` 成功并收到 `accumulated_token_usage=252`（SSE `tokens` 事件）；`message_feedback` 以 `GOOD` 成功；`share/create` 以 `[userID, assistantID]` 成对成功并 `share/delete` 清理；带同一 `file-…` 附件的 `edit_message` 成功。
- 以上验证只输出事件计数与布尔结果，不含消息正文、令牌、Cookie 或用户身份信息；真实账号截图不纳入仓库。

仍需人工验收：输入法候选窗位置、前景帧率主观流畅度、浅色主题与毛玻璃观感、VoiceOver；第三方登录回调在 WKWebView 中的可用性、429 退避的长时间压测与凭证失效后的重登表现。
