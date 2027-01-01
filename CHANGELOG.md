# 更新内容

## 2027-01-02 — 整行图层模糊、最老行时钟与临界阻尼滚动（0.6.89）

- 整行离屏图层模糊（`paint.go`、`runtime.go`、`reveal.go`）：`textRevealLine` 将整行清晰绘制进复用的离屏 `Canvas`，再以单次 `OpImage` 连半径高斯模糊输出；`lookAt` 去掉 64 级 sigma 量化，改为连续半径，彻底消除模糊跳级闪烁。
- 行时钟与节拍（`richtext.go`、`code.go`、`reveal.go`）：一行以最老 span 的进度为准（`maxE`），代码块/表格/长段落追加文字继承行当前状态而不重置整行；`stepLine` 以 `last + beat` 取绝对节拍并丢弃过期候选时间，避免新行以半清晰状态进入，`LineWait` 恢复 420ms。
- 临界阻尼滚动跟随（`list.go`、`motion.go`、`output_anim.go`）：`FollowTau = 120ms` 时 `glideToEnd` 用临界阻尼弹簧 `x = target + (x0 + b·dt)·e^{-ω·dt}` 替代一阶指数，单调无过冲且速度连续；流结束后沿用同一曲线自然收敛，不再切回 `ui.Smooth` 产生回弹。
- 实测：`-scroll-trace` 14 秒采样无回退、无过冲、结束 lag 0；`-perf` 20 秒流式 157.8fps、构建 p95 1.78ms、p95 帧耗 6.33ms；`-burst` 30 帧逐帧核对代码块/表格行整行模糊进入、无重模糊；`go vet ./...`、`go test ./...`、`scripts/check-secrets.sh`、`codesign --verify --deep --strict` 全通过；产物 `dist/DeepMac-0.6.89-arm64.dmg`。

## 2027-01-02 — 主窗口逐行模糊与超页指数跟随对齐参考实现（0.6.88）

- 统一逐行原语（`output_anim.go`、`reveal.go`、`paint.go`、`spans.go`、`motion.go`）：按主演示网页的 `650ms cubic-bezier(.22,.61,.36,1)`、`opacity 0→1`、`blur(7px)→0` 实现，整视觉行同步聚焦，无位移、缩放、扫光或逐词动画；64 级 sigma / 1024 级透明度量化保证 120Hz 连续插值。
- 固定行节拍（`reveal.go` `stepLine`）：严格每 160ms 释放一行，采用绝对节拍而非帧时间量化；移除突发折叠（`MaxBacklog`）、积压 drain 加速和首块缓冲，避免多行同时涌出或突然变清晰造成闪动；长时间停顿后重置节拍，不回放积压行。
- 超页平滑跟随（`third_party/mygo/ui/list.go`、`motion.go`、`chat.go`）：`ui.Animation.FollowTau` 为列表跟随增加逐帧指数收敛 `lag = (lag + growth) * exp(-dt / 170ms)`，单调向下、永不回滚、不再每帧重设定时曲线，消除流式输出上下晃动；底部渐隐遮罩对齐参考的 44px、`transparent → bg 85%`，流式结束后淡出还原。
- 统一正文、思考、代码、表格、公式、图片、状态行、页面与版本切换的模糊语言；保留主窗口与迷你窗口各自独立的思考前沿（`thinkStamp`），旧行保持清晰不重播。
- 实测：启动真实窗口运行 `-demo-stream`，连续 40 帧跟踪表头位置全程单调上移、无回滚，逐帧核对模糊前锋与参考页一致；`TestOpenUILineRevealFrameByFrame`、`TestOpenUILineCadence`、`TestBlurPresetMatchesOpenUI`、`TestBlurEaseAt` 与 `gofmt`、`go vet`、`go test ./...` 全通过。

## 2026-12-28 — 切换动画优化、消耗面板精简、导出升级与迷你阅读窗变形动画（0.6.51）

- 会话切换：选中背景色块改用合成位移与短缓出动画，移除选中行悬停颜色叠加，长对话页面切换更顺滑跟手。
- 今日消耗：移除数字下方的小字说明，仅保留核心数据。
- 导出：会话「…」菜单新增「导出」；Markdown 直接导出单个 .md 文件（多选合并带目录文档，不再压缩）；文件名包含对话名称与导出时间；PDF 重做封面、目录与消息排版，显示对话标题与用户名。
- 迷你阅读窗：主窗口右上角新增按钮，点击平滑收缩为置顶迷你阅读窗并可平滑恢复；新图钉图标与置顶/恢复按钮。

## 2026-12-28 — 更新系统、会话内查找、批量导出、迷你阅读窗与快捷键自定义（0.6.50）

- 更新系统：关于页自动 / 手动检查 GitHub Releases 新版本，展示更新摘要，应用内下载 dmg 并显示进度，支持打开安装包 / 在访达中显示；更新日志弹窗同步显示新版本提示。
- 会话内查找（⌘F）：浮动查找条、匹配计数、片段高亮、上下跳转与结果列表，点击结果滚动定位并高亮对应消息。
- 批量导出：多选底栏新增「导出」，支持 Markdown（分文件 ZIP）、JSON、PDF（封面、目录、A4 排版），保存到下载文件夹并支持打开定位。
- 迷你阅读窗（⌘⇧M）：置顶小窗实时阅读当前对话、继续提问与一键置顶。
- 快捷键：设置新增快捷键总览与自定义（录制、冲突检测、恢复默认、全局快捷键），⌘/ 打开总览，原生菜单同步更新。

## 2026-12-25 — 多选进出体验、界面语言（中文 / English）与英文排版（0.6.49）

- 多选入口对齐：`chat.go` 的分组行统一 `Padding(10,4,3,8)` 与 24×24、圆角 7 的 `sidebarSelectButton`，与会话行最右「...」按钮中线对齐。
- 多选进出动画丝滑：`sessionRow` 每帧记录当前对话行 `sessSelPrev` 实时 bounds；退出期间 `slidingIndicator` 以 `track` 模式直接 `Jump` 贴合行位置、透明度随 `motionHover` 淡入，背景块跟着「新对话」占位展开全程跟随，不再隐藏后突然出现或跳到旧位置再动画；`draft-slot` 高度/透明度按 `selT` 连续过渡，不再在 `selT <= 0.02` 处跳变；勾选框占用宽度改为 `30*selT`（含原 7pt 间距），标题行改为内部 `Gap(7)` 的独立 `titleRow`，间距随勾选框一起收起，标题文字水平位置全程平滑回到原位，不会在勾选框消失时突然左移卡一下；品牌栏/底栏/选择栏仍按 `clamp01(1-selT*1.9)` 与 `clamp01((selT-0.35)/0.65)` 先后交替淡入淡出。
- 界面语言：新增共享 `internal/i18n` 包（`SetEnglish` / `English` / `T` / `Tf`）与约 1070 条英文字典；`model.Settings` 增加 `Language` 字段，设置 → 外观首项「界面语言」分段控件（中文 / English）即时生效并持久化；`Start()` 启动前同步语言，切换后通过 `setupMenu()` 重建原生菜单；`main.go` 新增 `-ui-lang zh|en` 预览参数；设置搜索索引支持「界面语言 / interface language」等关键词。
- 全界面英文覆盖：`internal/appui` 所有界面文案（设置、侧栏、会话、多选、搜索、弹窗、toast、用量、安全验证、关于、登录、附件、渲染卡片/图表/HTML/Mermaid/天气等）与服务层用户可见提示通过 `T()` / `tr()` 翻译；renderer 格式错误改用 `errf(...)` 生成恒定格式串；整理启动时冻结的中文全局数据（关于特性卡、首页问候与建议、发送动画名称、音色名、主题色名、字重、设置分类、语气选项、内置快捷指令显示标题与预览）。英文仅影响界面，模型提示词、记忆算法、会话与演示内容、renderer JSON schema 与单位判断保持原样。
- 英文排版适配：字体行英文宽度 `titleW=92 / weightW=142` 防止 `Interface font`、`Weight · Default` 截断；数据卡单复数与坐标轴、底部 `Now`、设置分类、快捷指令名称与描述按英文长度调整；英文下发送动画选项改用 `.Wrap()` 自定义分段轨道，7 个选项自动排成两行并保留选中胶囊与 hover 反馈，不再右侧溢出，中文仍使用原生 `ui.Segmented`。
- 原生菜单中英文：`setupMenu()` 按当前语言显式构建 App / File / Edit / View / Window 全部菜单项与角色项；中文模式为「关于 DeepMac / 服务 / 隐藏 DeepMac / 隐藏其他 / 全部显示 / 退出 DeepMac」「新建对话 / 搜索对话… / 刷新 / 设置… / 关闭窗口」「撤销 / 重做 / 剪切 / 拷贝 / 粘贴 / 粘贴并匹配样式 / 删除 / 全选 / 开始朗读 / 停止朗读」「切换侧边栏 / 刷新会话列表 / 进入全屏幕」「最小化 / 缩放 / 前置全部窗口」；菜单用「停止朗读（菜单）」→ `Stop Speaking`，避免与操作按钮文案冲突。
- 更新日志保持中文：条目、日期与弹窗标题/筛选/展开按钮在英文界面下仍显示中文（`appearance.go` 的 `releaseLabel` 固定返回中文），移除更新日志英文翻译文件并恢复 160 宽度。

## 2026-12-25 — 头部与气泡精简、侧栏多选与批量操作（0.6.45）

- 回答头部去掉状态胶囊：`internal/appui/message.go` 不再渲染 `renderAssistantStatus`，并删除 `assistantStatusInfo` / `assistantStatusPhase` / `renderAssistantStatus`；无思考过程的回答仍保留右对齐复制按钮行，有思考过程时复制按钮继续位于「已思考（用时 N 秒）」行最右。
- 用户气泡操作按钮悬浮显示：`renderUser` 将气泡行与复制/编辑操作条包进同一个贴着内容宽度的 `uhover-<rowKey>` 列，以 `wrap.Hovered()` 驱动 `actions.AnimateTo("uhover", target, motionHover)` 淡入淡出；发送动画播放期间仍由 `applySendAnimActions` 接管透明度，历史与普通消息仅悬浮气泡或按钮条时显示，平时只保留占位不产生布局跳动。
- 侧栏多选：`App` 新增 `selectMode`、`selectIDs`、`deleteBatch`；`chat.go` 新增 `enterSelectMode` / `exitSelectMode` / `toggleSelectID` / `selectedSessionIDs` / `sidebarSelectButton` / `selectActionBar` / `selectActionButton` / `batchPinSessions`。`sidebar` 内用 `inner.AnimateTo("select-mode", …, motionSelect)`（240ms ease-out）作为统一过渡时钟，驱动顶部搜索/收起按钮淡出、品牌栏与「选择对话」标题顺序交叉淡入淡出（品牌/底栏先淡出，标题/操作栏随后淡入，避免文字重叠）、`draft-slot` 高度折叠、行首圆形勾选框宽度与透明度展开、标题色 `AnimateColor(..., motionSelect)` 过渡、底部个人信息与操作栏滑动交叉切换，以及选中胶囊淡出；新对话行与「今天」分组多选入口随同一时钟收起/隐藏。勾选行使用 `accent` 12% 底色，底栏「置顶 / 删除」未选中时禁用弱化，全部选中项均已置顶时置顶按钮自动变为「取消置顶」。
- 多选批量操作：`batchPinSessions` 退出多选后后台逐条 `SetPinned`（每条 10 秒超时，汇总失败数量并 toast）；「删除」打开 `deleteConfirmOverlay` 的批量模式（`deleteBatch`），二次确认后逐条 `DeleteSession` + `forgetListSession` 并退出多选；`renderer_html.go` / `renderer_htmlcard.go` 的弹层抑制判断同步把 `deleteBatch` 视为模态。
- 会话菜单新增「多选」项：`overlays.go` 的 `sessionMenuOverlay` 增加 `iconMultiSelect` 入口，点击 `closeSessionMenu()` 后 `enterSelectMode(sess.ID)` 预选当前对话；菜单高度适配 5 项（`top+182` / `wh-188`），`sessionRow` 多选模式下隐藏「...」更多按钮与重命名输入。
- 图标与动效：`icons.go` 新增 `iconMultiSelect`（双圆点 + 横线）；`motion.go` 新增 `motionSelect = 240ms ease-out`。
- dev 预览：`main.go` 新增 `-select-mode empty|<sessionID>` 与 `App.EnterSelectModeDev`，方便离屏截图验证多选进入与勾选状态。

## 2026-12-25 — 引用序号与悬停修复、响应式布局、新 Logo、连贯发送动画与侧栏细节（0.6.44）

**同版本补充（重新打包合并到本次更新日志）：**
- HTML 组件去内部滚动条并自动贴合高度：`htmlCardDocument` 统一隐藏 WebKit 滚动条（`::-webkit-scrollbar{display:none}` + `scrollbar-width:none`），并注入只通过 `document.title` 回报的尺寸监听脚本（`ResizeObserver` + load/图片加载/延时复测），`OnPageTitleUpdated` 解析 `dmh:` 前缀实时更新 `contentH`；`renderCardHTML` 不再只在内容比模型 `height` 矮时收紧，而是按实测内容高度上下自适应（120–1600px），内容变高、标签切换也能撑开且不裁切；渲染提示词升级 v9，明确禁止 `overflow:auto/scroll`、`max-height` 内部滚动与 `100vh`，要求高度按内容总高预估、宁可略高。
- 转盘抽奖指针与色块对齐：修复扇区角度表达式 `float32(-90+i)*seg` 的运算优先级错误（实际变成 `(-90+i)*seg`，导致非 8 等分转盘整体错位、指针总落在黑色分隔线上）；抽出 `wheelSectorBounds` 与 `wheelTargetRotation`，`renderCardWheel` 统一使用，指针精确落在所选色块中心；新增 `TestWheelTargetAlwaysCentersSelectedSectorUnderPointer` 覆盖 2–16 个选项与连续多轮抽签。
- 流式输出时「回到底部」按钮显示主题色环形指示：当回答仍在生成且用户向上滚动离开底部时，按钮内绘制 62% 弧长的主题色圆环，以 1.15 秒/圈匀速旋转，使用 `Painter.AnimationFrame()` 仅在可见时请求重绘（不增加布局与定时器负担），输出结束或回到底部即消失；系统开启减少动态效果时保持静态弧线。
- 重做发送消息动画（`Settings.SendAnim`，设置 → 对话 → 发送动画，5 种逐一可选）：新增 `internal/appui/sendanim.go`，所有动画均由 `Painter.AnimationFrame()` 逐帧绘制，不依赖新挂载子树的进入过渡，因此每次发送都真实播放、历史消息不重播；开启减少动态效果时退化为静态气泡。
  - **气泡升起**（默认）：发送键处亮起一颗小气泡种子，沿三次贝塞尔弧线（先近垂直离开发送键，再横向弯入目标）一路上浮，尺寸从 30pt 圆点缓入式长成完整气泡，身后跟着一串渐隐光点；到达后轻微 1.022 倍过冲落定，与元素底色交叉淡入，文字随后浮现。
  - **流光**：四层彗尾柔光（9pt 微光 + 3.4pt 主体 + 1.8pt 主题色 + 0.8pt 白芯）从发送键蜿蜒升到气泡下缘，光点带光晕抵达时爆开一圈扩散光环，随后一条 64pt 高光带在气泡圆角裁剪内扫过，气泡被点亮、文字淡入。
  - **丝带**：46 段渐细圆点组成的主题色丝带从发送键升起，按曲线法线做 9pt 正弦飘动并叠加高光丝；抵达气泡右下角后，气泡从右向左以垂直光边擦除式铺开（圆角裁剪），擦除边带主题色细光，丝带尾端渐隐。
  - **羽毛轻落**：气泡从右上方沿曲线飘落并带 2.6°→0° 轻微旋转，右上方绘制一根约 25pt、带 4 根羽枝的小羽毛与 14 点渐隐星尘。
  - **礼花绽放**：气泡弹性落定（0.72→1.07→0.975→1.01→1），20 片六色系统彩屑（方块 / 圆点 / 纸条）从右下角扇形喷出并受重力下落，同时一次主题色柔光。
  - 三种「从输入框到气泡」的动画由窗口级 `sendAnimOverlay` 绘制（位于输入框之上，不会被列表底边裁切），起点取自 `sendBtnRect` 的发送键中心，终点每帧跟踪 `sendBubbleRect`，消息列表随流式布局移动时动画始终贴合气泡；文字透明度与复制/编辑按钮淡入由 `Keyframes` 按同一时钟驱动。
- 首页：欢迎页徽章使用软件自有图标（64×64、`Radius(15)`、主题色柔和投影）；「有什么可以帮你？」改为 `welcomeGreeting(now, snap.User.Name)` 的短句，如「晚霞落窗，小奥」「入夜了，小奥」「灯火可亲，慢慢问」；按时段与日期轮换（同一天同一时段稳定不闪），有的带用户名（超过 6 字截断）、有的不带，未登录时使用不带名字的句子。
- / 快捷指令提示词不再进入长期记忆：发送时用 `model.ShortcutPromptBlock` 把指令自带提示词包进 `<!-- deepmac:shortcut:start --> … <!-- deepmac:shortcut:end -->`，并在前面加一个隐藏的策略块 `<!-- deepmac:shortcut-policy:start -->`，说明「指令模板只是本轮任务说明，不是用户本人信息，禁止从中提取任何长期记忆」；`model.StripToneBlocks` 隐藏策略块与标记但保留模板正文，聊天气泡显示不变；`MemoryOpsTaskBlock` 新增规则明确忽略指令模板；本地候选提取 `extractMemoryCandidates` 先调用 `model.StripShortcutPromptBlocks` 完全剔除模板正文；用户自己输入的文字位于标记之外，仍正常参与记忆判断。新增 `internal/model/shortcut_test.go` 与 `TestMemoryCandidatesIgnoreShortcutPromptBodies`。
- 流式输出更丝滑：`markdown.Reveal` 调整为 `CatchUp: 95ms`、`Fade: 340ms`（原 70ms/240ms），`third_party/mygo/ui/markdown/reveal.go` 的透明度量化从 24 级提升到 64 级，缓出曲线下每帧连续变化、不再呈阶梯感。
- 侧栏动画继续优化：`motionSidebar` 使用 330ms ease-out 单段缓出；`nextContentPaneWidth` 改为在展开和收起两个方向都返回当前帧真实 pane 宽度（`winW - sidebarAnimW`），不再在展开首帧一次性把正文列从 780 压到 642 导致整段文字集中重排，也保留收起时逐帧变宽不跳变的体验；正文列宽在 pane 宽于阅读列时保持 780 不变，低于后再随侧栏平滑伸缩。侧栏内容在滑动期间调用 `Cache()` 作为单层缓存，按动画宽度裁剪该位图而非重画整个会话列表；`sess-fade` 与 `sess-fade-top` 在滑动期间移除 `glass.Blur` 实时模糊、落定后恢复；根容器在移动时使用 `p.sidebarSolid` 纯色底。新增 `-sidebar-perf` 探针（`RunSidebarPerfDev`）：900×760 窗口连续 4 次收/展，收起 p99 7.17ms / max 8.99ms，展开 p99 7.10ms / max 7.10ms，0 帧超过 20ms（实测 144Hz 满帧，单帧视图构建展开 p99 2.26ms / max 6.44ms）。
- 生成计时 Bug 修复（截图 `1362.04 秒`）：`statAnimState` 新增 `clock/clockAt`，`renderStats` 仅在真实渲染帧间累计活跃生成时间，间隔超过 3 秒（macOS 休眠/挂起）只按 0.25 秒计；`buildSnapshotLocked` 将不是当前活跃轮次的 `StatusStream` 残留消息归一为 `StatusStopped`（“已停止生成”），`renderAssistant` 的 `live` 同时要求 `snap.Streaming`，杜绝计时器无限跑；对旧版本已落盘的异常 `finalElapsed` 用 输出 token ÷ 速度 做合理性上限校正；超过 60 秒格式化为「X 分 YY.Y 秒」（`formatStatSeconds`）。
- 引用角标悬停蓝线真正移除：`ui.Link` 构造返回时 `endBuild` 会立即执行 `afterInput` 回调，指针已悬停时下划线在 `LinkHoverUnderline(false)` 调用之前就已写入样式；`Element.LinkHoverUnderline(false)` 现在除设置 `noLinkHoverUnderline` 外，还会同步清除 `ts.underline/wavy/dotted/solid` 并置 `setUnderline`，后续重建帧同样先加后清，角标 hover 不再出现蓝线；普通链接悬停仍正常显示下划线（已用 headless UI 截图验证 hover 前后）。
- 侧栏动画列宽管理：新增 `App.contentPaneW` 与 `nextContentPaneWidth`（`internal/appui/chat.go`），正文列由 `WidthPercent(100).MaxWidth(listMax)` 改为显式 `Width(colW)`，输入框列同理；侧栏保持推开布局（不做浮层覆盖正文），展开/收起时正文列宽与位置都跟随当前帧 pane 宽度，最小化布局跳变；侧栏动画宽度钳制在 `[0, sidebarWidth]` 防止过冲。
- 侧栏隐藏时在展开按钮右侧（Left 110）新增「新对话」图标按钮（`reveal-new-chat`，`iconCompose`），点击直接 `a.newChat()`，与展开按钮共用淡入/悬停反馈。
- 窄屏展开侧栏时欢迎页堆叠卡片给出明确宽度 `stackW = min(420, max(contentPaneW-48, 240))`，避免 `FillWidth()` 在居中列里塌缩。
- 侧栏隐藏按钮组：按「展开侧栏 · 搜索 · 新对话」排列——展开侧栏 Left 78、搜索 `reveal-search` Left 110（`iconSearch`，点击 `a.openSearch()`，快捷键 ⌘K）、新对话 `reveal-new-chat` Left 142（`iconCompose`，点击 `a.newChat()`），三个按钮共用淡入缩放与悬停反馈。
- 引用角标高度：`refLinkIcon` 的 `boxH` 从 `size*0.88` 调整为 `size*0.94`（总高度 1.06em，较正文高约 6%），`TestRefBadgeMatchesTextHeight` 同步更新预期，数字垂直居中不变。
- 引用角标圆角：`third_party/mygo/ui/paint.go` 新增 `Painter.StrokeRadii(r, radii, c, width)`（四角独立半径，顺时针自左上）；`refLinkIcon` 改用 `corners := [4]float32{radius, radius, radius, 0}` 配合 `p.FillRadii`/`p.StrokeRadii`，形成左上、右上、右下圆角与左下直角的引用标签形状（已放大截图确认）。
- 搜索面板结果：`panelRow` 的序号角标改用 `.Radius(5, 5, 5, 0)` 同步左下直角；新增 `App.panelSeq`（每次 `openSearchPanel` 自增）并写入行 key，保证每次打开结果面板都重新播放入场动画——每条结果 28ms 依次错峰（最多 10 条）、320ms ease-out、自下而上 12px 浮入 + 透明度 0→1 + 轻微 0.985→1 缩放，形成自上而下清晰而克制的渐显节奏。
- 渲染提示词升级 v8：`RendererPromptMarker` 与 `DefaultRendererPrompt` 升至「内容渲染协议 v8」，旧会话按 marker 自动重新注入；在 card html 段新增完整的 Apple 设计美学规范（留白与最多 3 级字号层级、系统字体与 tabular-nums、仅用 --dm-* 变量适配深浅色、12–18px 圆角分组与 1px 细边、轻阴影/玻璃材质、10–12px 统一控件与 ≥40px 点击区、悬停/按压缩放与 focus 描边、flex/grid 自适应与防止水平滚动、200–300ms 错峰淡入入场与 140–220ms 交互过渡、prefers-reduced-motion 关闭动效，并明确禁止粗黑边框/高饱和渐变/霓虹/浮雕/默认灰按钮等旧式风格），普通 html 单文件网页也同步遵循；`usage_test.go` 更新 v8 断言与关键词校验。

- 引用角标悬停蓝线：markdown 链接统一由 `coreLink` 在 hover 时给整段文本加实线/下划线，角标虽用 `InlineObject` 覆盖了文字，下划线仍画在角标下方。`third_party/mygo/ui/element.go` 新增 `noLinkHoverUnderline` 字段与 `api_extra.go` 的 `Element.LinkHoverUnderline(bool)`；`coreLink` hover 下划线增加该开关判断；markdown `Options` 新增 `LinkNoHoverUnderline func(dest string) bool`，`internal/appui/markdown.go` 对 `deepmac-ref:` 引用链接返回 true，普通超链接仍保留下划线反馈。
- 引用角标序号：`internal/appui/cite.go` 新增 `referenceOrderMap(m)`，按官方前端规则遍历片段：TOOL_SEARCH 的 results URL 依次编号，再追加 TOOL_OPEN 的 result.url，去重保序并从 1 开始。`buildRefsMap` 优先使用该顺序；新增 `refNumberMap` 缓存（以 tool 片段签名失效）与 `refDisplayNumber(msgID, n)`，角标显示所解析 URL 的全局序号，而非 `[reference:N]` 的槽位 `N+1`。`cite_test.go` 覆盖“9 条搜索 + 第 10 个打开页面 + `[reference:0]`”应显示 10。
- 流式引用列表截断：`internal/transport/bridge_helper.go` 的 APPEND 补丁原先直接覆盖数组字段（导致流式 citations 只留最后一条），helper 升至 v12 强制已登录页面重装；新增 `applyArrayPatch` 正确支持 SET / APPEND / 索引 patch，并统一用于 queries / results / references / files（保留数量上限）。
- 旧缓存引用自愈：`internal/service/service.go` 新增 `maxReferenceMarker` / `messagesNeedRefRepair`，选中缓存会话时若发现引用了超出 `references[]` 范围的索引（旧版截断特征），后台静默 `RefreshHistory` 拉取完整引用表；新增 `refrepair_test.go`。
- 响应式布局：`internal/appui/chat.go` 新增 `sidebarCollapseWidth = 950`、`sidebarExpandWidth = 1030` 与 `nextResponsiveSidebar` 状态机（滞后避免抖动，手动开关清掉自动标记），`updateResponsiveLayout` 在 `appShell` 开头计算；App 增加 `narrowLayout`、`sidebarAutoHidden`、`mainW`；最小窗口宽度 860→780。`transcript` / `composer` 在 `mainW < 700` 收紧横向边距；欢迎页推荐卡片在 `mainW < 720` 由横排三张改为纵向堆叠（`suggestionCard` 新增 `fullWidth`）。新增 `responsive_test.go` 覆盖自动收起/恢复与手动优先。
- 超链接字重：`internal/appui/markdown.go` 将 `th.LinkWeight = 500` 改为 `0`，取消链接最小字重抬升，表格内链接与正文同字号同字重。
- 思考状态闪光：`internal/appui/message.go` 在非记忆/非 reduced-motion 的「正在梳理回答」上叠加 `org-status-shine` 扫光层，`shimmerFrames` 以 10 步 × 190ms 从左到右扫过、停驻至 2800ms 循环；`MaskLinearGradient` 动态三段 alpha（峰值 0.62）让柔光克制不刺眼。
- 新 Logo：重写 `cmd/icongen/main.go` 为纯程序化 SDF 绘制 1024×1024 PNG（石墨蓝渐变圆角底、顶部高光描边、白色圆角「D」、蓝紫发光内核），替换 `internal/appui/renderassets/appicon.png`（原 1.3MB AI 鲸鱼图 → 约 184KB），侧栏品牌栏与打包 AppIcon 同步生效。
- dev 预览参数：`main.go` 增加 `-win-size WxH`、`-new-chat`，`App` 增加 `SetWindowSizeDev`、`NewChatDev`，便于离屏截图验证响应式布局。

- 侧栏上下渐隐恢复为柔和渐变：移除此前挂在 `LinearGradient` 之后的 `glass.Blur`（材质会覆盖渐变并把 30/34pt 区域画成硬边灰矩形），`sess-fade` / `sess-fade-top` 恢复纯 `sidebarSolid → Transparent` 渐变，滑动期间不触发实时模糊，`-sidebar-perf` 复测 p99 7.14ms / 展开 p99 7.12ms。
- 首页问候语扩充：`welcomeLines` 每个时段从 3 句扩到 8 句（共 56 句，带名字与不带名字各半），`welcomeGreeting` 未登录时也在多个无名字句子里按 `YearDay+slot` 轮换；同步扩充 `TestWelcomeGreetingIsShortAndVaries` 校验。
- 发送动画新增「默认」「随机」：`sendAnimStyles` 增至 7 项（默认 / 气泡升起 / 流光 / 丝带 / 羽毛轻落 / 礼花绽放 / 随机）；`defaultSendAnimID="default"`，默认模式沿用行进入的 10pt 上浮淡入、不启用 overlay 与自定义绘制；`resolveSendAnim` 在发送时（`markSendAnimation`/`PlaySendAnimDev`）把 `random` 从 5 种连贯动画中随机解析并固定到 `sendAnimKind`，避免中途换风格；旧配置中已存的 `lift` 等 ID 保持不变，空值/未知值回退默认。设置分段器 7 项与搜索索引同步更新。
- 回答头部精简：`renderAssistant` 移除固定的「DeepSeek」文字标签，`renderAssistantStatus` 在 `NeedsContinue()` 时直接返回、不再绘制「未完成」胶囊（下方原因横幅与继续/重新生成按钮已经承载该信息）。
- 更新日志弹窗重做：`updatesModalOverlay` 改为宽 700 / 高 610 的圆角面板，头部「更新日志 + v0.6.44 胶囊」与副标题、右侧日期对齐、`releaseItemHead` 把含短「：」前缀的条目拆成加粗标题 + 说明两级排版、细分割线与宽松留白；新增 `updatesShown`/`updatesExpanded` 状态，版本每次加载 4 个（接近底部或内容未占满时自动追加，也可点击「加载更多版本」），当前版先展示 5 条、其余版本 4 条，超出部分提供「展开其余 N 条更新 / 收起更新内容」按钮；`resetUpdatesSheet` 在打开弹窗与切换范围时重置分页和滚动。
## 2026-12-25 — 修复续写消息业务码 2 与发送路径性能优化（0.6.42）

- 用户反馈：在本机 App 对已有会话发送“不够直观”时提示“请求被服务端拒绝（业务码 2），请稍后重试”，网页端发送同一问题可以正常进入思考并回答。
- 根因：服务端历史中 user / assistant 的 `created_at` 存在几毫秒倒置（助手早于用户 4ms），`store.LoadMessages` 原先按 `ORDER BY created_at, rowid` 读取，缓存重载后会话内存顺序变成 `[assistant, user]`；`Service.SendWithAttachments` 仅从列表末尾取最后一个非本地消息作为 `parent_message_id`，取到了 USER 消息。核验 DeepSeek 前端枚举 `COMPLETION_ERROR_CODE.PARENT_ROLE_NOT_ASSISTANT = 2`，服务端拒绝父消息角色不是 ASSISTANT 的续写请求，因此返回业务码 2；网页端按会话树选择父节点，不受本地排序影响。
- 修复 `internal/store/store.go`：`LoadMessages` 改为 `ORDER BY rowid`，按真实插入（转录）顺序还原缓存，`ReplaceMessages` 按切片顺序重建 rowid，恢复与重启后保持 user → assistant 顺序。
- 修复 `internal/service/service.go`：`SendWithAttachments` 选择 `parentID` 时强制要求 `Role == model.RoleAssistant` 且非 `local-` 本地 ID，再向前回退；即使历史顺序异常或上一轮失败留下本地消息，也始终续写到合法的助手消息上。
- 回归测试：新增 `TestLoadMessagesKeepsInsertionOrderWhenTimestampsInvert`（时间戳倒置仍按插入顺序读取）与 `TestFollowUpParentIgnoresReorderedTranscript`（乱序 `[assistant, user]` 会话续写时 `parent_message_id` 必须为 assistant ID）。
- 性能优化：`hiddenSendBlocksLocked` 检测渲染协议、`toneSendBlockLocked` 检测当前语气、`memorySendBlockLocked` 检测上轮记忆块均改为直接扫描请求片段并倒序命中即停，去掉对整段历史 `m.Text()` 的重复拼接分配；`normalizeThinkMarkdown` 在对白无围栏时直接返回，避免流式思考每帧做正则与分行。`go test ./... -count=1` 全通过。

## 2026-12-25 — 卡片 JSON 容错、渲染提示词 v7 与思考 text 围栏修复（0.6.41）

- 卡片渲染失败根因：真实会话中模型把 `card html` 的 HTML 字符串直接写成多行（字符串内有裸换行）且 HTML 属性使用未转义双引号，严格 `json.Unmarshal` 报“出现了非法字符”；同时 v6 提示词自相矛盾地写着“严禁用 card…作卡片围栏语言”。
- 新增 `renderer_json_repair.go`：`repairJSONSource` 对非法 JSON 做扫描式修复，只修复字符串内裸换行/制表符、HTML 属性中未转义双引号、原始反斜杠（JS 正则/CSS 转义）、尾随逗号与字符串外注释，并容忍对象外围多余文字；合法 JSON 原样返回。`cardParse`、`chartParse`、`looksLikeCardJSON`、`looksLikeChartJSON` 全部接入；用真实失败卡片原文（5030 字符）验证可解析为 `type=html`。
- 卡片围栏救援：答案渲染额外注册 `text` / `txt` / `plaintext` 围栏，若内容能被识别为合法卡片或图表 JSON 则按组件渲染，普通文本仍按代码块显示；卡片 fallback 增加「让模型修复」按钮。
- 提示词升级为 v7（`RendererPromptMarker`）：去掉“严禁用 card”的错误句子，明确唯一围栏、严格 JSON 与转义要求，补充 `card html` 正确转义示例（单引号 HTML 属性、无裸换行）和输出前强制自查；v6 旧会话会自动注入 v7。
- 思考区修复：新增 `normalizeThinkMarkdown`，在渲染每个 THINK 片段前去除裸围栏与 `text` / `txt` / `plain` / `plaintext` / `md` / `markdown` 围栏，丢弃散落围栏行，未闭合的真实代码围栏自动补全；避免 `text` 代码块把后续正常思考文字全部包住。
- 测试：新增 `renderer_json_repair_test.go` 覆盖真实 HTML 卡片原文、原生卡片/图表容错、合法 JSON 不被改动、JS 原始反斜杠、text 围栏救援；新增思考围栏归一化测试；`go test ./... -count=1` 与 `go vet ./...` 全部通过。

## 2026-12-24 — 弹窗统一磨砂背景、消除分界线与模糊恢复延迟（0.6.40）

- 统一模糊机制（`renderer_htmlcard.go` / `renderer_html.go`）：移除给 WKWebView 单独注入 CSS `blur(22px)` 的 `syncModalWebViewBlur` / `applyModalBlur` / `blurWebView` 及 `blurMu` / `modalBlurOn` / `blurGen` 状态机。改为在加载完成后通过 `CapturePage` 缓存内联组件与预览页画面；弹窗打开时不再向场景放置原生 `ui.WebView`（mygo 自动隐藏 WKWebView），直接在原位置用 `ui.Image(...).Fit(ui.FillBox)` 把画面画进 scene，由弹窗自身的 `glass.Blur` 与 scrim 统一虚化，彻底消除组件与周围背景的分界线、明暗不均与内容漏出。菜单类浮层仍不模糊背景（`anyModalOpen` 规则不变）。
- 消除延迟：不再有 240ms 固定等待与跨进程 JS 模糊指令；弹窗关闭与背景恢复在同一渲染帧完成，组件同步恢复清晰。
- 快照可靠性（`third_party/mygo/internal/darwin/window.go`）：`takeSnapshotWithConfiguration:` 改为传入显式 `WKSnapshotConfiguration` 而非 nil，解决刚加载时快照返回空图；应用层增加 `retryCaptureInlineHTML` / `retryCaptureHTMLPreview`（600ms 节流）在组件正常可见后重试，直到拿到有效画面；文档重载时清空旧缓存。
- 验证：`gofmt -l internal/ main.go third_party/mygo/internal/darwin/window.go`、`go vet ./...`、`go test -count=1 ./...` 全通过；离屏截图核对弹窗背景均匀模糊无分界线，并确认快照成功生成 PNG。

## 2026-12-24 — 弹窗背景模糊统一、HTML 组件与设置搜索综合优化（0.6.39）

- 弹窗模糊规则统一（`renderer_htmlcard.go`）：设置、全局搜索、用量、更新、验证码、放大查看、删除/撤销确认等所有弹窗打开时，背景连同内联 HTML 组件、标题与预览页同步虚化；`glass.Blur` 无法覆盖原生 WKWebView，故通过 `syncModalWebViewBlur` / `applyModalBlur` / `blurWebView` 对所有内联与预览 WebView 注入等价 CSS `blur(22px)`，关闭后延迟 240ms 恢复，并用 `blurGen` 世代号防止旧过渡把已关闭的组件重新模糊。菜单类浮层（音色、主题色、字体、右键菜单、输入面板、侧栏内联删除确认）不触发背景模糊。
- HTML 组件单层化与底部收紧：`renderCard` 对 `type:"html"` 直接交由 `renderCardHTML` 绘制，标题与内联沙盒同处一张卡片，去掉嵌套内框与「HTML 组件」字样；加载后实测文档 `scrollHeight`（180ms 后复测）并按实际内容收紧 WebView 高度（不超过模型 `height`、不低于 120px），body 底部内边距 14→8px、卡片底部 14→10px；渲染协议 v6 同步要求 `height` 贴合内容、避免底部留白。
- 渲染提示词 v6（`internal/model/renderprompt.go`）：`RendererPromptMarker` 升级为 `【内容渲染协议 v6】`，旧会话下次发送自动注入；新增「均衡覆盖，雨露均沾」原则，避免长期偏向少数卡片；明确 html 在「无合适原生组件」及「问题天然更适合可调参数模拟、专用计算、定制交互可视化」两种情况下主动使用，原生能准确表达时优先原生。
- 代码输出防抖（`chat.go` `transcript`）：流式期间 `snap.Streaming` 为真时将 `FollowAnimation` 置空，列表逐帧即时贴底，避免 `followLag` 被每个 token 重设 spring 目标造成代码块上下跳动；非流式仍保留 `ui.Smooth` 跟随。
- 设置搜索直接显示原始控件（`settings.go`）：搜索结果不再渲染跳转卡片，改为按分区直接渲染命中的原始设置控件（开关、分段选择、下拉、操作按钮），搜到即改；`settingsItem` 统一命中卡片样式，隐藏原分区大卡片与分隔线，搜索期间左侧不误高亮旧分类，Esc 或清空立即还原；`settingsSearchIndex` 覆盖全部分区真实控件。
- 对齐、焦点与视觉细节：设置侧栏搜索框去掉左右额外 margin，与下方分类块左右完全对齐；输入内容或点击清空后 `settingsSearchFocus` 持续保持输入框焦点；搜索弹窗输入框与结果列等宽、左右空隙对称；「新对话」按钮恢复主题色实心胶囊并带 `⌘N` 提示；品牌栏去掉 logo 浮动、扫光与右侧呼吸圆点。
- 验证：`gofmt -l internal/ main.go`、`go vet ./...`、`go test -count=1 ./...`、密钥检查全通过；离屏截图核对弹窗模糊、设置侧栏对齐与组件底部收紧。

## 2026-12-24 — 修复验证码遮罩拦截点击、指示器首次不跳动、全新应用图标与侧栏细节（0.6.35）

- 修复 0.6.34 引入的点击失效：`captchaOverlay` 在 `!open && t<=0.002` 提前返回前未调用 `IgnoreInput(true)`，导致关闭状态的全屏透明层仍留在视图树顶层拦截所有指针事件；现改为创建图层后立即 `IgnoreInput(!open)`（与 `settingsOverlay` 一致），并保留关闭动画期间的穿透。
- 滑动指示器首次定位不跳动（`chat.go` / `settings.go` / `app.go`）：新增 `sessIndSnap`、`settingsSnap` 状态，在 `valid` 由 false→true 的首帧调用 `slidingIndicator` 的 `Jump` 分支直接落到目标位置与透明度，后续切换仍用 `AnimateTo(motionIndicator)` 弹簧滑动。
- 侧栏品牌栏（`chat.go` `brandHeader`）：移除会溢出到 30×30 区域外（`Draw` 不受自身 `Clip` 裁剪）的旧轨道图标绘制，改为嵌入新的应用图标 `internal/appui/renderassets/appicon.png`（`brandicon.go` 通过 `go:embed` + `ui.DecodeImage` 单例解码），并加入 3.2s 轻微上下浮动 + 缩放呼吸、4.2s 循环扫光、原呼吸圆点动画，支持减少动态效果；`scripts/package.sh` 的图标生成改用该 1024px 透明圆角 PNG（仍保留 `cmd/icongen` 兜底）。
- 侧栏底部用户区（`chat.go`）：`Padding(0,10,10,10)` → `Padding(0,10,4,10)`，整体下移 6px。
- 验证：`gofmt -l internal/ main.go` 无输出、`go vet ./...`、`go test -count=1 ./internal/...` 全部通过；截图确认新品牌图标渲染干净、无溢出光晕、底部用户区下移、选中指示器位置正确。

## 2026-12-24 — HTML 自定义组件、侧栏焕新与滑动指示器、转盘/时间线精修、点阵球动画、应用内验证码弹窗（0.6.34）

- HTML 自定义组件（`renderer.go` / `renderer_card.go` / 新增 `renderer_htmlcard.go`）：卡片新增 `html` 类型，模型可在没有合适内置组件时直接输出一份自包含 HTML（含 CSS/JS 交互），由沙盒 WebView（`Untrusted + NoBridge + EphemeralSession`）内联渲染在卡片中；`rendererRuntime.inlineWebs` 按卡片 key 复用与清理（`pruneInlineHTMLViews` 每帧调用、`destroyInlineHTMLViews` 退出清理），浅/深色背景随主题同步；`internal/model/renderprompt.go` 升级为「内容渲染协议 v5」（`RendererPromptMarker` 更新触发老会话平滑再注入），补充 html 组件的使用原则、字段与安全约束；`renderer_demo.go` 增加演示卡片。
- 转盘抽奖（`renderer_card_extra.go`）：结果区改为固定 34px 占位槽 `wheel-result-slot`，未抽中时显示弱化提示「结果将在这里揭晓 / 正在抽取结果…」，抽中后原地显示「抽中「结果」」，卡片高度全程不变；占位槽背景与描边用 `AnimateColor` 过渡。
- 时间线卡片（`renderer_card_more.go`）：`renderCardTimeline` 重写为自绘轨道、节点光晕与时间胶囊，替代原有的简单列表。
- 侧栏（`chat.go`）：顶部 `brandHeader` 以自绘品牌徽标 + 呼吸/星点小动画取代重复的「新对话」；底部用户区去掉横线，改为 46px 高的安静悬浮胶囊行；会话列表与设置侧栏新增滑动胶囊选中指示器（`slidingIndicator`、`motionIndicator` spring 380ms bounce .10，`sessIndY/H/Valid/SelPrev`、`settingsIndY/H/Valid/Prev` 记录位置，选中行不再自设背景）。
- 思考动画（新增 `orbs.go`、`message.go`）：移植 thinking-orbs 的 `solving` 点阵球（20px），用于「正在梳理回答」等非记忆状态行，支持减少动态效果。
- 应用内验证码弹窗（新增 `internal/appui/captcha.go`，改 `transport` / `bridge` / `bridge_helper` / `service` / `verify.go` / `chat.go` / `app.go` / `main.go`）：识别 40303 风控挑战（`transport.Challenge`，shumei/hcaptcha、mode 白名单、rqdata、trace id）与 WAF 信号（`x-amzn-waf-action`、`cf-mitigated`、429/403）；在独立沙盒 WebView 中加载数美验证码组件页面（透明背景、设备指纹 `/static/fp.min.js`、`window.__dmCaptcha` 回报状态），以原生模态卡片呈现（标题、刷新/关闭、验证码区、ID、底部说明，深浅主题与暗色遮罩）；通过后 `SetChallengeResponse` 将编码凭据存入桥接页，`RetryAfterVerify` 删除失败消息并自动携带 `x-ds-challenge-response` 重试；新增 `-open-captcha` 开发预览参数与 `OpenCaptchaDev`；补充 `transport` / `service` 单元测试。
- 验证：`gofmt -l internal/ main.go`、`go vet ./...`、`go test -count=1 ./internal/...` 全部通过；截图核验转盘占位槽、时间线、侧栏品牌栏与底部用户区、设置滑块、HTML 组件、点阵球动画与验证码弹窗（深/浅色）。

## 2026-12-24 — 组件做减法、小测翻页、对比重设计、天气恢复旧版、设置搜索聚焦修复（0.6.33）

- 按反馈回退 0.6.32 的过度装饰：删除 `internal/appui/cardstyle.go` 统一设计层（彩色图标徽标 `cardBadgeIcon`、渐变底色 `cardSurfaceStyle`、信息胶囊、`cardFooter` 页脚提示等）；`renderer_card.go` / `renderer_card_extra.go` / `renderer_card_more.go` / `renderer_weather.go` 恢复 0.6.31 的简洁原生样式（标题 + 右上状态文字、纯卡片表面）；`renderer.go` 的 `rendererSurfaceColor` / `rendererShadow` / `rendererCardFrame` 及源码视图恢复 0.6.31 配色与结构（仍不显示复制/源码按钮）。保留的动效：卡片与天气卡 260ms `EaseOut` 入场、进度条 320ms 宽度过渡、悬停/按压颜色与缩放反馈、Mermaid 悬浮工具栏、图表悬停提示。
- 小测翻页（`renderCardQuiz`）：多题时每次只显示一题，底部为 `cardCircleButton` 上一题（180° 箭头）/ 下一题箭头 + 中间进度圆点（当前题强调色、已答题次色），切页带 180ms 淡入位移过渡；`rendererUIState.quizIndex` 与 `cardPersistState.QuizIndex` 持久化当前页，「重新作答」重置到第一题；单题保持原有展示。
- 方案对比重设计（`renderCardCompare`）：去掉紫色胶囊表头与斑马纹，改为「对比项」浅色表头 + 细分隔线 + 行悬停高亮（`AnimateColor`），列宽 82/60、标题 13/11.5px 更清晰；`renderer_chart.go` 保留新版绘制（渐变柱、平滑曲线、环形图、雷达、桑基、tooltip），仅把 `renderChartPreview` 外壳恢复为 0.6.31 简洁卡片（标题 + 单位、文字分段切换、无边框图例、放大按钮）；`renderer_mermaid.go` 仅恢复简洁图面外壳（无外层卡片头/页脚），保留 `theme:'base'` 与 viewBox 修复。
- 设置搜索聚焦（`settings.go`）：设置面板 `settings-panel` 增加 `.Focusable()`，作为模态层的首个焦点停靠点，打开设置时焦点落在面板而不是搜索输入框；只有点击搜索框才聚焦输入。
- 验证：`go vet ./...`、`go test ./...` 通过；演示页浅/深色截图确认小测翻页、对比表格、天气旧版、图表/流程图简洁外壳与设置搜索框无自动聚焦。

## 2026-12-24 — 组件 UI 全面精修、图表/流程图重绘、提示词 v4、设置搜索、业务码 1 自动验证与内存优化（0.6.32）

- 新增 `internal/appui/cardstyle.go` 作为统一 Apple 卡片设计层：`cardTone` 系统色、`cardHeader`/`cardHeaderCustom` 图标胶囊标题、`cardSurfaceStyle` 连续圆角材质表面、`cardInfoChip`、`toneButton`/`softButtonLarge`、`cardFooter`（仅保留可选提示文字，去掉复制/源码按钮）。全部 19 种卡片（quiz/flashcard/compare/recipe/itinerary/timer/weather/stats/checklist/wheel/mortgage/word/tutorial/poll/rating/timeline/proscons/faq/budget）重排层级与间距并加入 260ms `EaseOut` 入场过渡（首帧与减少动态效果时跳过）；`renderer_card_more.go` 的 poll/rating/timeline/proscons/faq/budget 整函数重写（渐变比例条、hero 均分、时间轴连接线、绿红双卡、手风琴、预算堆叠条）。
- 天气卡片（`renderer_weather.go`）整体重写为 Apple Weather 风格：天空蓝渐变卡面（浅/深两套 alpha）、76px 天气 glyph + 58px 温度、蓝色系指标磁贴（去掉灰底）、无边框 7 日列表（降水概率、四段渐变温度区间条、今日白心当前温度点）；演示数据补充 5 天与降水概率。
- 图表（`renderer_chart.go`）整体重写：Apple 系统色板；类型分段开关 + 放大入口；胶囊图例可点击隐藏；虚线网格、顶部圆角渐变柱、Catmull-Rom 平滑折线与面积渐变、环形点、悬停十字线与提示浮层；饼图改为环形 donut（中心指标、hover 半径外扩与其余降透明、双列图例百分比）；雷达图 4 环网格与悬停轴高亮；桑基图改为 32 段渐变流带多边形、按列垂直居中精确堆叠与二分命中测试；`chartHitTest` 与 tooltip 同步适配。
- Mermaid（`renderer_mermaid.go`）：`theme:'base'` + 浅/深完整 `themeVariables`（Apple 配色、圆角节点、去阴影、14–15px 字体）；尺寸优先使用 Mermaid 原始 viewBox 并用 `outerHTML` 栅格化，修复时序图过小与错位；外层改为统一卡片头部（图型标题、缩放胶囊、全屏）与底部操作提示。
- 清理界面上的复制/源码按钮：`renderer.go` 源码视图、错误卡、画布标题栏、卡片回退卡，`renderer_mermaid.go` 交互回退卡中的「复制 / 复制源码」按钮全部移除，保留右键菜单与 ⌘C。
- 提示词（`internal/model/renderprompt.go`）升级为「内容渲染协议 v4」：使用原则、场景 → 唯一推荐组件对照表（proscons vs compare、timeline vs itinerary、stats vs budget 等）、各 type 字段与取值硬约束（含 JSON 示例）、chart 各类型数据长度约束、mermaid 写法与 shell 规则（去掉强制“用途”行）；`RendererPromptMarker` 变更触发老会话一次平滑再注入。
- 设置搜索（`settings.go`）：`settingsSearchIndex` 约 25 条中英文关键词；侧栏「账号管理」上方搜索框（Esc 清空 / Enter 跳首项 / 清空按钮），结果列表点击跳转并由 `settingsHighlight` 高亮目标行；新增 `settings_search_test.go`。
- 业务码 1 自动验证：`transport.NeedsVerifyPrompt` 识别 `ErrProtocol && Code==1`；`service.markVerifyRequiredLocked` 设置 `VerifyRequired` 与含“业务码 1/安全验证/验证码”的文案（流式 EvError 与 `finalizeTurn` 同步失败两路）；`appui.maybeAutoOpenVerify` 在上升沿延迟 260ms 自动打开验证页；`verifyPane` 增加“在浏览器中打开验证页”入口；补充 `transport`/`service` 单元测试。
- 内存优化：`debug.SetMemoryLimit` 64MB → 48MB（实测帧构建耗时不变：build p50 1.69ms / p95 2.58ms）；启动首帧跳过入场动画（`bootFrame`/`bootPaint`）。实测 1120×780@2x 可见窗口：空闲稳态 99–114MB（原 119–127MB），流式输出 203–216MB（原 231MB），启动峰值 203–216MB（原 229–233MB）；帧率 116fps / p95 8.41ms（流式）、89–95fps（切换会话）。说明：vendored mygo 的 Metal 渲染器首帧本身会占用约 120MB GPU 内存（空窗口峰值 118–145MB），这是活跃渲染时的框架下限，因此“全程峰值 ≤150MB”在现有渲染器下无法达成，稳态已稳定低于 150MB。

## 2026-12-24 — 记忆提示词通用化（0.6.31）

- 按用户要求移除“下个月想去东北玩”这一具体个例在提示词中的硬编码，改为通用判断原则：只要信息描述了用户本人的事实、状态、偏好、需求、关系、经历、目标或计划，且以后可能用于更个性化地回答，就应记录；会变化的信息也先记，之后用 update/delete 处理。
- 重写提取范围与排除项：身份背景、家庭关系、健康饮食、偏好厌恶、习惯技能工具、目标计划经历、对助手的要求、明确要求记住的内容；排除任务查询、助手回答、无关讨论、瞬时情绪、代码链接等；多事实拆条、语义提炼、不编造，并核对已有记忆去重。
- 格式示例改为多样化的通用示例（职业与工具、出行打算、回答偏好、删除记忆、查天气），明确仅示范判断标准，禁止照抄；更新测试断言提示词不得包含“东北”。

## 2026-12-24 — 重写记忆提示词，修复旅行计划不被记住（0.6.30）

- 现场排查：0.6.29 下用户消息已正确携带完整记忆协议（`fragments` 中 `deepmac:memtask` 存在），但模型在 THINK 中把“下个月想去东北玩”自行归类为“临时计划，不记为长期记忆”，返回 `ops` 为空，因此记忆库一直为空。
- 提示词重写（`model.MemoryOpsTaskBlock`）：改为分节的强制协议，明确七类必须 add 的内容（身份、关系/健康、偏好、技能工具、目标/旅行计划、对助手的要求、明确“记住”），并单列“不要记”清单；强调用户自己的计划/想去的地方/偏好/经历不是一次性任务，明确禁止模型因“时间近、顺带一提”而判为临时信息；加入“下个月想去东北玩”等强制示例，以及用户改口、忘掉记忆的 update/delete 示例；自动整理开启时要求即使没说“记住”也逐句检查。
- 回归测试：更新 `model/memory_protocol_test.go` 断言提示词包含“下个月想去东北玩 / 必须 add / 不能因为时间近 / 不是一次性任务 / 即使没有说‘记住’”等关键规则；`go vet ./...` 与全量测试通过。

## 2026-12-24 — 长期记忆改由回答模型语义整理（0.6.29）

- 新协议：`model.MemoryOpsTaskBlock(auto)` 生成隐藏的记忆维护指令（`<!-- deepmac:memtask:start/end -->`），在 `SendWithAttachments` 与编辑重发时以 `WithTrailingHidden` 追加到用户消息最末尾；`MemoryOpsStart/End` 标记模型返回的 JSON 操作块（兼容 `<dm-memory>` 与末尾 ```memory 围栏）。
- 注入内容：提示词包含当前【长期记忆】列表（沿用 `MemoryBlock`），并要求模型在完整回答结束后输出 `{"ops":[{"op":"add|update|delete",...}]}`；记忆写成省略主语的短事实，主动提取长期偏好/身份/计划（如“明年想去新疆”），改口/搬家/换工具时同步更新或删除旧记忆，删除全部用 `"*"`。`MemoryAuto` 关闭时只响应明确记住/忘掉请求。
- 隐藏与解析：`model.VisibleAssistantText(s, live)` 剥除协议块并在流式阶段隐藏未完成的起始标记；聊天正文、复制、朗读、对比、引用与答案完整性检查均使用可见文本。`finalizeTurn` 在回答完成后解析隐藏块、剥离并持久化干净的助手消息，再调用 `applyAssistantMemoryOps` 应用操作；全流程不新增 Completion 请求、不创建隐藏会话。
- 删除语义：`deleteMemoryMatchesLocked` 支持 `*` 清空全部、内存 ID、序号、原文/关键词子串（如“关于新疆的记忆”消去包装词后匹配多条），以及 bigram 相似度 ≥ 0.45 的模糊兜底；`update` 若新内容已存在则移除旧条，避免残留重复；`memoryKey` 忽略句首“用户/我”以改进去重。
- 状态反馈：Snapshot 新增 `MemoryUpdated` / `MemoryForgotten`，底部状态行支持组合显示“已记住 N 条 · 已更新 N 条 · 已忘掉 N 条”；设置→记忆文案更新为“由当前回答模型顺带提炼…不新增请求/会话”。
- 测试：新增 `model/memory_protocol_test.go`、`service/memory_protocol_test.go`，覆盖任务块位置与剥离、流式半截标记隐藏、多种 JSON 形态容错、解析失败忽略、去重、语义/多目标删除、清空全部、禁用记忆跳过、助手片段清理；旧本地规则路径不再接入回答流程。

## 2026-12-24 — 修复渲染图表时 JSC 闪退、思考轨道图标与自动折叠开关（0.6.28）

- 崩溃根因：崩溃报告显示故障线程为 `JSC Heap Collector Thread`，崩溃时 WebKit WebContent 反复出现 `runJavaScriptInFrameInScriptWorld: Request to run JavaScript failed`。macOS 15 自带 WebKit（< 622）会把 `WKScriptMessageHandler` 的消息体和 `callAsyncJavaScript` 的返回值在主线程用 JavaScriptCore 转成 Objective-C 对象，导致主线程被注册进 JSC 的 GC；GC 线程扫描正在跑 Go 代码的栈时读到负栈深，触发 `Trace/BPT trap: 5`。修法：
  - `third_party/mygo/internal/darwin/window.go` 的 `CallAsyncFunction` 在 `webKitConvertsWithJSC()` 为真时用 `evalThrowing` 把字符串结果夹在随机标记之间抛出，经异常消息以纯 NSString 取回（`evalResult`），不再把返回值交给 JSC 转换；`webKitBranch(WebKit.framework CFBundleVersion)` 用于检测 WebKit < 622。
  - vendored mygo 的 `PageOptions` 新增 `NoBridge`，`Window.pageScripts()` 在 `NoBridge` 时不注入 `bridge.js`（该脚本的 `dom-ready` / theme / contextmenu 都会 `window.webkit.messageHandlers.mygo.postMessage`，同样会注册主线程 JSC）。登录页、Mermaid 离屏 WebView、HTML 预览 WebView 均设为 `NoBridge: true`；这些页面只用 `EvalContext` / `LoadURL` / `LoadHTML` / `CapturePage`，不依赖页面桥接事件。
- 思考轨道：`railBlock` 增加 `mark` 参数；`TOOL_SEARCH` 传入 `"search"`，`TOOL_OPEN` 传入 `"page"`，在轨道圆点位置绘制 14px 放大镜 / 页面图标（`ui.Icon` 绝对定位在左侧 0–14px 轨道内，正文保持 16px 左内边距），竖线从图标下方开始，普通 THINK 与记忆段仍为圆点。
- 思考折叠：`renderTrace` 默认 `open = true`；仅在 `Settings.AutoCollapseThink && !live` 时默认折叠。`model.Settings` 新增 `AutoCollapseThink bool json:"auto_collapse_think,omitempty"`（默认 false）；设置 → 对话新增「回答结束后自动折叠思考」开关，说明默认关闭以避免正文跳动。
- 验证：`-renderer-bench 24` 连续渲染 24 张 Mermaid 图无崩溃退出；`-renderer-demo` 流程图/时序图/思维导图/甘特图正常；登录页 WebView 正常加载并完成 Eval 探测；临时会话截图确认搜索/网页图标与圆点分段轨道排版与图 4 一致，完成后的思考内容默认保持展开。

## 2026-12-24 — 甘特图 / 思维导图修复、Mermaid 防溢出与工具栏、图片与思考轨道优化（0.6.27）

- Mermaid 甘特图：`mermaidHarnessHTML` 为 `gantt` 配置 `useMaxWidth:false, useWidth:780, axisFormat:'%m-%d', tickInterval:'1day'`，修复离屏 WebView 中 `offsetWidth=0` 导致日期范围 `[0,-150]`、矩形宽度为负而渲染空白的问题；日期轴按天单一标签，不再重叠。
- 思维导图：新增 `dmSanitizeMindmap`，仅当源码以 `mindmap` 开头时，把后续缩进节点中整行恰为保留字 `mindmap` 的文本改写为 `dm_node_mm[mindmap]`（保留缩进层级），修复 `Parse error`；演示页加入用户原始示例。
- Mermaid 卡片：`renderMermaidPreview` 重构，外层卡片加 `Clip`，`Draw` 内使用 `pt.Clip(r,16,...)` 把缩放/平移后的位图严格裁剪在圆角卡片内；输入层 `mermaid-hit` 作为 `box` 的底层兄弟，工具栏、下载菜单、点击捕获层位于其上，修复外层 `HandleInput` 拦截按钮点击的问题；放大/缩小图标换为 `iconZoomIn` / `iconZoomOut`（放大镜）；双击进入全屏、单击/拖拽平移；下载菜单与全屏下载保持可用。
- 思考轨道：`renderSearchStep` 移除行内 `iconSearch`、`renderOpenPages` 标题移除 `iconPage`、记忆动作行移除 `iconMemory`，文字起点对齐轨道段落，由 `railBlock` 圆点承担标记；`renderOpenPages` 标题移除 `DottedUnderline()`，页面标题保持可点击。
- 图片：vendored `markdown/image.go` 给行内图片加 `MaxWidth(520).MaxHeight(380)`（仍保留 `MaxWidthPercent(100)` 与比例）；`markdown.go` 解码最长边由 1800 收紧到 1280，字节上限 16MB→12MB，新增容量 2 的 `mdImageGate` 限制并发下载/解码；`markdown_image_test.go` 增加多帧 GIF 与大图缩放回归测试。
- 提示词：`model.RendererPromptMarker` 升级为「内容渲染协议 v3」，新增“需要配图时输出 `![说明](真实图片URL)`，支持 png/jpg/webp/gif/svg，优先真实直链、不编造 URL”的规则，旧会话将重新注入一次提示词。
- 内存：vendored `markdown/view.go` 新增 `Options.ClearImageCache()`，释放 `*ui.Bitmap` 像素并清空缓存；`syncListSession` 切换会话时清空 `a.md` / `a.mdThink` 图片缓存；`closeLightbox` 清空 `lightboxSrc` / `lightboxChart` 引用。
- 测试：`go build`、`go vet ./...`、`go test ./... -count=1` 全部通过；截图验证甘特图、用户原始思维导图、Mermaid 悬浮工具栏与卡片裁剪。

## 2026-12-24 — 蓝色链接、Markdown 图片、Mermaid 悬浮工具栏与思考点线（0.6.26）

- 链接：`markdown.go` 新增 `markdownLinkColor(dark)`（深色 `#6d8bff` / 浅色 `#4d6bfe`），正文与思考区链接恢复蓝色可点击样式。
- 图片：`markdown.go` 实现 `loadMarkdownImage`（http/https、data URI、file:// 与本地路径，16MB 上限，远端 20s 超时，解码时最长边 1800px，SVG 保持矢量）并接入 `markdown.Options.LoadImage`；vendored `third_party/mygo/ui/markdown` 增加 `OnImageClick` 回调（`view.go` / `image.go`），点击图片通过 `openLightboxImage` 打开可缩放查看器。图片加载沿用 markdown 库的后台 goroutine + Invalidate，不阻塞 UI。新增 `markdown_image_test.go` 覆盖 Data URI、本地文件、HTTP 与 SVG。
- Mermaid：`renderer_mermaid.go` 重写 `renderMermaidPreview`：卡片圆角/边框/阴影；悬停（或缩放/菜单激活时）右上角浮出半透明工具栏，包含缩小、放大、下载、全屏四项；下载弹层提供“下载 SVG / 下载 PNG / 下载代码（.mmd）”；单击仅进入拖拽平移，双击打开全屏；`lightbox.go` 新增 `openMermaidLightbox` 与全屏底栏“下载”菜单（SVG / PNG / 代码）。
- 思考过程：`thinking.go` 改用 `railBlock` 分段轨道，每个 THINK 段落 / 工具步骤 / 浏览页面组独立绘制一行，左侧 4.5px 圆点 + 1.5px 竖线，段间 7px 断开；搜索 WIP 时圆点为主题色。`renderOpenPages` 标题增加 `DottedUnderline()`。
- 引用角标：`cite.go` 为 inline chip 增加 `leftGap = size*0.26` 的左间距，保持正文与相邻角标呼吸感。
- 离线演示：`renderer_demo.go` 增补 Markdown 蓝色链接与 Data URI 图片示例；保留 5 列 compare 示例。
- 测试：`go vet ./...`、`go test ./... -count=1` 全部通过。

## 2026-12-24 — Shell 运行环境、多列对比卡片、更新日志与引用角标（0.6.25）

- Shell 运行：`internal/appui/shellrun.go` 新增 `shellLoginPath` / `shellCommandEnv`，首次运行通过 `/bin/zsh -ilc` 读取用户登录 Shell 的 PATH（3 秒超时，失败时回退追加 `/opt/homebrew/bin`、`/usr/local/bin`、`~/go/bin` 等常见目录），执行代码块时使用该环境。修复 GUI 启动继承精简 PATH 导致 `go clean -cache` 报 `zsh:1: command not found: go`。新增 `shellrun_test.go` 回归测试。
- 对比卡片：`renderer_card.go` 将 compare 的 options 上限由 4 放宽到 6，5–6 列时自动把标签列宽 74→58、列间距 12→8、内边距 14→10、字号 12.5→11.5 并设等宽 `Basis(0)`；更新提示词与错误文案为 2–6 个 options。离线演示页新增 5 列“2027 年西藏旅行月份对比”示例。
- 更新日志：`releaseNote` 移除 `Title` 字段及全部标题文案；`updatesModalOverlay` 中版本胶囊与日期同排，日期右对齐，下面直接显示修改条目。
- 引用角标：`cite.go` 的 `refLinkIcon` 去掉主题色渐变，改为中性灰底（深色 `#2c2c2f` / 浅色 `#f1f1f3`）、细边框与柔和数字，字号 0.70、高度 0.88、圆角上限 4.5，与正文行内基线对齐。
- 测试：`go build`、`go vet ./...`、`go test ./... -count=1` 全部通过。

## 2026-12-24 — 切换会话去重绘、转盘卡片升级与更强卡片触发（0.6.24）

- 会话切换：恢复 per-session `listStates`（`App.listStates` / `syncListSession`），切换时保存旧会话 `ui.ListState` 并恢复目标会话已测行高，随后强制 `FollowEnd` 与 `ScrollToEnd()`；`forgetListSession` 同步清理。`third_party/mygo/ui/list.go` 在 `FollowEnd` 且无任何测量高度时将初始估算行高由 8 提高到 200，首帧只构建底部可见消息，消除数十条消息的过度排版与二次重排。
- 只显示一次：`Service.SelectSession` 仅对本地没有任何消息的会话自动拉取历史，已缓存会话切换不再后台 `RefreshHistory`；`RefreshHistory` 增加 `sameVisibleTranscript`，仅比较影响显示的字段（消息 ID / 角色 / 状态 / 错误 / FinishReason / Issue / Feedback / BanEdit / BanRegenerate 及 fragment 的 type / content / status / elapsed / queries / results / result / references / files），仅元数据变化时更新缓存但不触发 `changed()`。
- 性能复测（`-skip-login -perf 8s`）：长回答流式 `frames=793 fps=155.5 p95=6.36ms`；会话切换 `frames=397 fps=110.4 p95=22.12ms`，长回答首帧 layout 由 96–124ms 降至约 29–39ms（本地打字机 ticker 22ms 计入 p95）。
- 转盘卡片：`renderer_card_extra.go` 重写 `renderCardWheel`：252×252 转盘、扇区 1.1° 分隔缝、多层底托与 24 刻表盘、135° 玻璃高光、主题色定位针、84×84 中心滚盘（抽签中 / 已抽中 / 初始）、结果胶囊与选项 chip 细节；整个转盘可点击；抽签为 3200ms 四次缓出、每 8ms 请求一帧并避免连续重复。
- 卡片触发：`internal/model/renderprompt.go` 升级为「内容渲染协议 v2」，`RendererPromptMarker` 改为 `【内容渲染协议 v2】` 使旧会话重新注入一次；开头由保守措辞改为命中场景优先输出 card / chart / mermaid，并增加 wheel / weather / budget / compare / checklist / word / quiz / rating / poll / timeline / faq / itinerary / recipe / mortgage / stats 优先规则；wheel 条目补充选择困难 / 吃什么 / 抽一个场景必须优先使用。
- 测试：`go build`、`go vet ./...`、`go test ./... -count=1` 全部通过。

## 2026-12-24 — 闪退根治、会话切换 120Hz 过渡与输入统一（0.6.23）

- 回答闪退根治：崩溃报告定位在 WebKit `JSC Heap Collector Thread` 的 `EXC_BREAKPOINT`。登录后隐藏桥接 WKWebView 不再常驻完整 chat.deepseek.com SPA，改为 `loadHTMLString` 的极简同源壳 `bridgeShellHTML`（`baseURL=https://chat.deepseek.com/`，已实测共享 cookie 与 localStorage）；登录成功、验证完成、回收重建后都切回壳页面；退出登录 / 进入验证页时再离开壳。
- 桥接脚本 v10：`push` 合并相邻 frag append 与 tokens / usage / status / fragmeta 覆盖事件；`metaFrag` 去掉随元数据反复复制的正文，`emitFrag` 不再在页面累积 `frag.content`；`Service` 处理 `EvFragMeta` 时保留已有 `Content` / `Type`，页面只保留轻量元数据。
- 崩溃兜底：`App.view` 渲染 panic 记录日志并按 600ms 节流触发一次重绘；`renderMessageSafe` 隔离单条消息；`bridgeStream.run`、`Service.runSend`、`parseChartJob`、`parseCardJob`、Mermaid worker 全部加 `recover` 转为普通错误；Mermaid 共享 WebView 每渲染 6 张图或关闭查看器后销毁重建，空闲 8 秒仍回收。
- 会话切换：`syncListSession` 每次切换重置 `ListState{FollowEnd: pendingJumpMsg == ""}` 与 `listScroll`，删除 per-session `listStates`；视图进入使用无过冲弹簧 `motionSession`（320ms，Bounce 0.05）淡入并上浮 10pt；`-perf` 中过渡动画帧约 8–12ms/帧（约 120FPS），冷会话首次布局仍有一次文本排版开销。
- 搜索输入框：去掉 `search-focus` / `search-ring`，仅保留与对话输入框一致的按键弹簧（`motionInputKick`，底色 0.025、描边 0.28–0.38）。
- 长内容性能：完成态消息的思考过程默认折叠为头部行（正在思考时保持展开，点击后记住选择）；超过 48 行且 6000 字的长代码块默认显示前 24 行预览（单行最多 220 字），可展开 / 收起，复制 / 下载 / 运行仍用完整代码。
- 测试：`go build`、`go vet ./...`、`go test ./... -count=1` 全部通过。

## 2026-12-24 — 验证自动完成、切换顺滑与闪退修复（0.6.22）

- 验证页自动关闭：`internal/appui/verify.go` 新增页面内检测脚本 `verifyWatchJS`（识别 `captcha / geetest / hcaptcha / challenge` 等验证弹层与滑块文案，记录出现与消失时长）与 `watchVerifyCompletion` 轮询协程；挑战消失后以 `BridgeTransport.CurrentUser` 做轻量探测，若请求已恢复（非 `ErrVerify`）则在 UI 线程调用 `closeVerify(true)` 自动关闭验证页、清除待验证提示并提示重新发送；若仍被拒绝则重新布防，避免误判。`verifyGen` 世代号保证切换面板后旧协程立即退出。未检测到弹层（如渲染在 closed shadow root）时也会在页面稳定后探测确认。
- 会话切换即时化：`Service.SelectSession` 先切换当前会话并通知界面，再在后台执行历史台账回填（`backfillUsageFromMessages` 的逐条 SQLite 写入不再阻塞 UI 线程）。
- 去除会话二次刷新与回弹：`Service.RefreshHistory` 对拉取结果做深度比较，内容相同则不替换、不通知；标题 / 排序变化才通知侧栏；非当前会话的历史更新只写缓存静默完成。`transcript()` 在切换会话后的短暂时间窗内关闭列表跟随动画（`listNoGlideUntil`），新会话首帧直接落在阅读位置，不再出现「上滑又回落」；`syncListSession` 在进入草稿 / 空会话时同样同步列表状态。
- 其他页面去除二次刷新：数据管理页再次进入时静默校验导出状态（已加载过则不再显示加载态、数据未变化不重绘）；不透明与重复的 `redraw` 同步收敛。
- 闪退修复（WebKit JSC Heap Collector `EXC_BREAKPOINT`）：恢复空闲隐藏 WebView 回收机制，`monitorDestroyed` 每 3.6 秒在窗口失焦且无流式回答 / 上传 / 朗读 / 验证进行时，通过 `RunOnMain` 在主线程执行 `recycleBridgeView`（销毁并重建同一持久会话的桥接页，释放累积的 JS 堆）；重建后的登录探测走静默路径（`bridgeSilentReauth`），不触发会话与历史重同步。流式轮询间隔从 12–50 ms 调整为 22–60 ms，约减少一半的页面脚本求值与 JS 对象分配。
- 搜索框输入动画：搜索框改为独立描边输入框 `search-field`，复用输入框的聚焦 / 按键弹簧参数（`motionInputFocus`、`motionInputKick`）驱动底色、描边与柔和光环渐变；`searchKickAt` 在每次按键时更新，文字图层不做变换以保持清晰。
- 重命名点击空白取消：`sessionRenameInput` 在构建时检测 `PressedOutside()`，点击重命名输入框外的任意位置即调用 `cancelRename` 恢复原标题，不再需要按 Esc。
- 生成速度与耗时本地保留 7 天：`model.GenerationStatDays` 由 15 改为 7，`store` 打开与读取时清理过期样本；`App.genStats` 在内存中保留未过期样本，`renderStats` 在切换会话或重启后据此重建速度 / Token / 用时的静态显示；`pruneMemory` 到期清理 `genStats` 与 `statAnim`；设置说明文案同步改为 7 天。`syncListSession` 不再清空速度统计与引用源缓存。
- 测试：新增 `TestRefreshHistorySilentWhenUnchanged` 覆盖「相同历史不通知、可见变化通知一次、隐藏会话变化静默、标题变化通知」四种情况；`go build ./...`、`go vet ./...`、`go test ./...` 全部通过。

## 2026-12-24 — 纯本地记忆、内嵌安全验证与指令焕新（0.6.21）

- 记忆整理全面本地化：删除后台模型分析流程（不再隐藏新建会话、发送提示词、删除会话），改为 `internal/service/memory_local.go` 的纯本地规则提炼。流程为分句与清理（剔除代码块、URL、问句与取消请求）→ 槽位识别（称呼、城市、工作地、职业、语言、喜好、厌恶、习惯、工具、目标、回答风格、通用事实）→ 规范化为短语 → 与已有记忆对账（唯一槽位替换、工具切换删旧、极性翻转删旧增新、显式“忘掉 X”删除、重复跳过）→ 沿用 `applyMemoryOps` 去重、限量与持久化。
- 验证码识别：内嵌桥接脚本在页面内用 `looksLikeVerify` 检查响应文本与 403 / 429 状态（原始文本不过桥，只回传布尔 `verify`）；Go 侧 `Error.Verify` 与新增类型 `ErrVerify`、`transport.IsVerify` 全链路透传；流式错误命中时服务层设置 `VerifyRequired` 与 `verify` 通知，错误文案与技术详情明确提示需要安全验证。
- 内嵌安全验证面板：新增 `internal/appui/verify.go`。服务端拒绝回答且疑似触发验证码时，顶部横幅出现「去验证」；点击后主窗口切换为「安全验证」页，内嵌已登录页面直接完成人机验证，页头提供重新加载、「返回聊天」与「我已完成验证」；验证期间不回收桥接页面，完成后清除待验证提示并提示重新发送。新增 `-open-verify` 开发预览参数。
- 回答语气加强：重写 `ToneBasePrompt` 与六种语气（专业可靠、亲和友善、直言不讳、天马行空、高效务实、吐槽达人）为「必须做到 / 禁止」执行规则；吐槽达人要求开头 2–4 句狠吐槽具体问题点，再给完整专业解法。
- @ 引用会话标签化：选中会话后移除输入框中的 `@查询` 文本，改为在输入框卡片内显示「@ 会话名」标签；标签为中性底色、细边框、圆角 8 的样式，与指令标签（强调色胶囊 + 图标）明显区分但同排排布。支持多选、重复选择原位更新、点 × 或退格移除（退格优先移除引用标签，其次指令标签）；异步读取中的会话显示「读取中…」，未读完时阻止发送。提交时仍以隐藏 `RefBlock` 附带引用内容。
- 快捷指令更名为「指令」：设置侧栏与页面、`/` 面板、标签无障碍文案、保存与删除提示、服务层校验错误统一改名；历史更新内容保持不变。
- 修复 `ClearNotice` 在清除普通通知时无法同步复位 `verifyRequired` 的问题。

## 2026-12-23 — 状态统一、未完成提示与图标焕新（0.6.20）

- 状态文案统一：除读取 / 整理 / 已记住等记忆状态外，所有思考与整理阶段只显示「正在梳理回答」，移除「正在组织回答 / 正在组织语言 / 正在润色表达 / 正在思考」等轮换文案。
- 思考流式不跳动：长思考（超过 1 万字符）才裁剪为最近 4000 字符的窗口，并在窗口内保持前缀稳定，避免每帧重新解析 Markdown 导致页面上跳；超过阈值时仅偶尔裁剪一次。
- 未完成回答提示：解析流式 `finish` / `hint` 事件与 `finish_reason`，在消息元数据中持久化 `finish_reason`、`issue`、`issue_kind`；回答未写完或被中断时显示浅色醒目横幅，明确告知原因（服务器繁忙、长度上限、被中断、安全过滤、超时、网络异常等），并在可操作时提供「继续生成」或「重新生成」按钮；回答头部显示「未完成」胶囊。继续生成成功后自动清除问题状态。
- 底部操作图标放大并重绘：图标尺寸从 15 提升到 17，重新绘制复制、重新生成、赞 / 踩、朗读喇叭、分享与额度图标；喇叭改为一体式扬声器轮廓配两道声波，线条更圆润。
- 侧栏选中行高亮左右留白统一为 10pt，并保留 5pt 滚动条空间。
- 修复 `-perf` 帧采样器的构建耗时统计（此前 defer 参数提前求值导致 build 耗时接近 0）及退出时的空指针崩溃。

## 2026-12-23 — 清晰流程图、更多卡片与低内存优化（0.6.19）

- 流程图重做：去掉外层卡片框与 SVG 自带的黑色背景，直接以透明位图铺在内容区；字号提升到 16px、可用宽度加大、位图按 Retina 清晰度渲染，节点与连线在深浅色主题下都清楚可读。
- 全屏查看器：点击流程图、图表或图片即可打开全窗口查看器。支持滚轮 / 双指缩放（25%–800%）、拖动平移、双击复位、键盘 `+` `-` `0` `Esc`，底部悬浮工具栏显示当前百分比并提供缩小、放大、复位与关闭；图表以矢量方式按更大尺寸重绘，放大后依然锐利；流程图以卡片底色承托，不会透出下方页面内容。
- 图表可读性提升：绘图区高度从 300 提升到 420（展开时更高），坐标刻度、图例、悬浮提示字号整体加大，柱宽与圆角、折线与数据点加粗，新增右上角「放大查看」按钮。
- 新增六种原生卡片：投票（点击投票、占比条、票数统计）、评分（星级点击、平均分）、时间线（里程碑）、优缺点（双列对照）、常见问题（折叠问答）、预算统计（合计、比例条与冲减项），并同步渲染提示词、类型别名与演示页。
- Shell 代码块：只有可执行的命令行才显示复制按钮，注释与空行不再出现。
- 记忆展示只保留纯文字：自动记忆过滤代码块、命令行、JSON 与超长内容；设置页会清理旧版遗留的代码类记忆（手动记忆不受影响），显示时去掉反引号与 Markdown 符号。
- 记忆库排版：全部记忆合并为单一圆角面板内的一段连续文字，不再一行一条；点击右上角「编辑」才切换为带序号与编辑 / 删除按钮的紧凑列表。
- 组织回答状态：移除记忆 5 秒提示，改为在「正在组织回答」一行内切换显示「正在读取记忆 / 正在整理记忆 / 已记住 N 条」等状态，并让默认文案在「正在组织回答 / 正在组织语言 / 正在润色表达 / 正在梳理回答」之间柔和变化。
- 拖动流程图或图表不再把内容拖入输入框；流程图改为单击打开查看器、拖动平移、双击复位。
- 内存占用专项优化：位图解码上限从 1200 万像素降到 160 万像素，缓存预算收紧并按真实像素计费，渲染任务结束后立即调用 `debug.FreeOSMemory` 归还内存，离线渲染 WebView 空闲 8 秒即销毁；实测空载进程约 142 MB，渲染多张流程图后稳定在 90 MB 左右。

## 2026-12-23 — 运行反馈、记忆清理与表格复制（0.6.18）

- Shell 运行反馈：命令结束后弹出「运行成功 · 耗时」「运行失败 · 退出码 N · 耗时」「运行超时」提示，终端面板状态行改为图标 + 文字（运行成功 / 运行失败 / 运行超时 / 已停止），行内运行按钮短暂显示「成功 / 失败」标记；即使命令没有任何输出也能明确知道结果。
- Shell 逐行复制：鼠标悬停在代码块任意非空行时，右侧出现复制图标按钮，点击复制该行并短暂变为勾选，带淡入与弹跳动画。
- 移除旧版 `command` 命令卡片：渲染协议、解析与演示页同步删除；旧会话中已存在的 command / commands / terminal / shell 卡片会自动回退为普通 Shell 代码块，仍可整块或逐行运行与复制。
- 记忆库重做：设置 → 记忆中的记忆库改为单一圆角面板，全部记忆以文章段落形式连续展示，每条前有安静的小圆点，悬停整段高亮并渐显编辑 / 删除按钮，新记忆自动追加到顶部。
- 快捷指令设置页重做：去掉边框，改为柔和分组面板、图标行、触发名与预览文字；悬停整行高亮并渐显编辑 / 删除，编辑区改为无边框输入框与内联提示。
- 记忆整理算法升级：后台模型输出改为操作数组（add / update / delete）；取消、撤回、否定已有记忆时必须真正删除或更新旧条目，绝不把「用户已取消…」记为记忆；新增一次性指令、临时格式要求、问句与取消语句过滤；按提示词编号解析目标并固定到记忆 ID，避免并发修改时误删；启动时自动清理旧版本写入的无效自动记忆（不影响手动记忆）。
- 记忆提示改为内联：不再为自动记忆弹 toast，改为在思考区或回答底部安静显示「正在读取记忆 / 正在整理记忆 / 已记住 N 条 / 已更新 N 条 / 已删除 N 条」，约 5 秒后自动消失。
- 修复会话「…」菜单悬停延迟：移除菜单行上覆盖颜色、位置与尺寸的过渡动画，仅保留快速的悬停背景渐变动画。
- 表格复制：Markdown 表格右上角在鼠标悬停时淡入并上滑出现复制图标，点击复制整张表格的 Markdown 源文本，短暂显示勾选反馈；未悬浮时隐藏且不拦截点击。

## 2026-12-23 — 记忆智能整理、输入框浮层与丝滑输出（0.6.17）

- Shell 代码块去掉「用途」说明条（首行注释已足够），一个代码块只保留右上角一个整块「运行」按钮；鼠标悬停在任意可执行命令行时，该行右侧会安静地浮现一个「运行」小按钮，可只运行这一行，每条命令有独立的运行状态与输出面板。
- 快捷指令选中后不再把提示词正文写进输入框，而是以「图标 + 标题」的标签形式加入输入框，可多个叠加、退格或点 × 移除；发送时按顺序拼接到消息前，输入框更清爽。
- 设置 → 记忆页面重做：去掉全部边框线，改用柔和圆角分组、悬停整行高亮与渐显操作按钮，新增空状态与底部说明。
- 长期记忆改由后台模型分析提炼：每轮回答结束后，在后台创建临时会话调用模型总结「值得长期记住的用户信息」，只保留 3 条以内且自动去重；该会话全程不出现在会话列表中，分析结束（无论成败）立即删除，不占列表也不额外打扰。
- 记忆活动可见：思考区与底部组织回答处会显示「正在读取记忆 / 正在整理记忆」的文字提示。
- 修复 @ 引用面板为空、只能引用部分会话的问题：实时读取输入框当前文本与光标位置，列出全部会话（含当前会话，可滚动），本地未缓存的会话会按需从服务端读取摘要。
- @ 与 / 选择面板改为浮层：以弹簧动画直接出现在输入框上方，不再把对话内容往上顶，关闭时淡出收回。
- 修复粘贴图片后预览看不到图的问题：支持从剪贴板读取 PNG 与其他图片格式、复制图片文件导入，HEIC 等格式自动转码为 PNG，缩略图异步解码并并发读取附件，显示更快。
- 流式输出改为逐词渐显、240ms 淡入与更细腻的透明度量化，文字如流水般顺滑出现，同时保持低内存占用。

## 2026-12-23 — 长期记忆、Shell 运行与输入框升级（0.6.16）

- 修复发送消息后页面不跟随的问题：列表改为从当前位置以弹簧动画滑到末尾并恢复自动跟随，发送按钮与「回到底部」按钮共用同一路径。
- 长期记忆：发送消息时自动提取用户的偏好与背景事实，也支持「记住：…」显式记忆与设置页手动添加；记忆仅保存在本地 SQLite，可编辑、删除、清空，支持导出为 JSON 备份与从备份合并导入；发送时以隐藏块注入，界面与复制内容中不可见，且上一轮已注入相同内容时不重复。
- Shell 代码块：bash/sh/zsh 代码块显示从首行注释提取的「用途」说明，提供「运行」按钮（两次点击确认）在本机以 zsh 执行，输出经去色、UTF-8 清理与 64 KB 截断后实时显示，可随时停止，超时自动结束；渲染提示词同步要求为 Shell 代码块写明用途。
- 输入框：输入 `@` 弹出会话引用面板，支持键盘选择，发送时把被引用会话的可见摘要以隐藏块一并带给模型；输入 `/` 弹出快捷指令面板，插入指令正文；快捷指令可在 设置 → 快捷指令 中增删改与恢复默认，默认内置翻译、总结、解释代码、润色、计划五条。
- 图片预览：点击附件缩略图或消息图片可在全窗口遮罩中放大查看，图片仅引用内存数据，关闭预览或退出窗口即释放。
- 流式体验与性能：回答生成中在底部显示波点 + 「正在组织回答 / 正在思考」呼吸动画；服务层快照改为缓存式，仅在状态变化时重建，动画帧不再克隆整段对话。

## 2026-12-23 — 设置稳定、界面精简与关于重做（0.6.15）

- 修复设置页底部出现两个空白胶囊浮层的问题：关闭状态的语音与主题色浮层不再被反复创建。
- 设置面板改为固定矩形定位并移除整体缩放，打开或收起字体下拉、主题色面板与更新弹窗时，面板不再发生任何位置或尺寸变化。
- 「阅读样式」合并进「外观」：字体大小、行间距、字间距与恢复默认排版集中在「外观」页；设置顺序调整为账号管理、外观、对话、朗读、数据管理、关于。
- 界面字体与代码字体设置去掉卡片底框，改为干净的分组行并保留实时预览。
- 按更简洁的风格重做关于页与更新日志弹窗：居中应用图标与版本、分组能力卡片、分段范围切换与无厚重卡片的时间线列表。
- HTML 代码块的「运行」改回在系统默认浏览器中打开临时预览文件，同时更新渲染提示词与演示文案。
- 清理设置页多余浮层与空白区域，整体更整洁。

## 2026-12-23 — 丝滑 HTML 预览、外观升级与关于页重做（0.6.14）

- 修复真实会话中点击 HTML「运行」后预览空白：改用本地随机端口隔离源加载页面，支持 localStorage 与联网交互；打开动画期间不反复重排原生网页，预览从右侧弹簧滑出并与对话分栏，拖动分割线依旧 1:1 跟手。
- 打开设置、搜索等浮层时自动隐藏预览分割线与关闭按钮，切换会话、新建对话或搜索结果跳转时自动收起预览，不再残留线条。
- 关于页重做：只保留核心能力与三步快速上手，加入「查看更新」弹窗，可按全部 / 最近 5 个 / 最近 3 个版本合并查看更新记录，带弹簧缩放入场。
- 外观设置新增 65 色主题调色板（含自定义十六进制色值）、界面字体与代码字体（本地字体搜索 + 字重）以及内容宽度；所有下拉与弹层均有弹簧动画。
- 输入框聚焦与按键反馈升级为颜色弹簧，光标跟位弹簧加强，文字全程不缩放保持清晰。
- 优化内存占用：渲染缓存预算减半、条目上限减半，切换会话时清理上一会话的预览与排版缓存，并设置 256 MB 堆软上限。

## 2026-12-23 — 输入与预览修复、关于页面（0.6.13）

- 修复输入框字体发虚：去掉会触发文字重栅格的缩放/位移动画，改为纯边框辉光弹簧；光标改为 120Hz 弹簧跟位，点击、换行、方向键、历史回填都会从当前位置平滑滑过去，滚动时跟随文字不漂移。
- 修复设置页「回答语气」点击不生效的问题，并改为单行布局：左侧「回答语气」，右侧紧凑下拉。
- 修复真实会话中点「运行」后 HTML 预览只剩一条线：三栏布局改为显式宽度分配，预览从右侧滑出并与对话区平分宽度，左侧不再被挤出窗口。
- 命令卡片支持浅色 / 深色主题，命令、标题与说明均可鼠标拖选复制。
- 单词卡片开启释义后，切换上一个 / 下一个会保持释义显示。
- 发送新消息时自动滚动到最新消息底部，即使之前向上翻阅也会回到底部继续跟随。
- 设置新增「关于」页面：应用简介、四点优势与快速上手指南，带错落入场和悬停过渡动画。

## 2026-12-23 — 右侧预览分栏推挤、五类新卡片、回答状态与输入丝滑动画（0.6.12）

- 修复拖动右侧 HTML 预览面板导致崩溃的问题；预览面板从覆盖式浮层改为与对话区**平分宽度**的侧栏布局，左侧对话随分割线拖动实时让出/收回宽度，中间仍可 1:1 拖动与双击复位，预览为带圆角的独立卡片并保留悬浮关闭按钮与 Esc 关闭。
- 新增 5 类原生交互卡片（均使用 `card` 围栏，Apple 风格圆角与即时反馈）：
  - `wheel` 转盘抽签：彩色扇区转盘 + 顶部指针 + 缓动旋转与结果高亮，点击「开始抽签 / 再抽一次」，结果持久化。
  - `mortgage` 房贷计算：贷款金额 / 年限 / 年利率三组自定义滑块实时计算等额本息月供、总利息与还款总额，支持「万元 / 元」单位切换与状态持久化。
  - `word` 单词卡片：单词、音标、词性、释义、例句与记忆提示，点击翻面查看释义，支持多词卡组与上一个/下一个。
  - `tutorial` 分步教程：带进度条、当前步骤高亮、逐项打勾、提示条与重置进度，支持对象或纯字符串步骤。
  - `command` 命令速查：深色终端风格命令列表，每条命令一键复制并显示已复制反馈。
- 渲染器提示词升级到新协议：补充 5 类新卡片结构与使用场景；已有旧对话会自动补发一次新版协议提示词；演示页同步加入全部新卡片。
- 设置页「回答语气」改为紧凑下拉框（保持卡片原高度与摘要行），整体移除「连接」设置标签页。
- 回答状态明确分为「等待 / 思考中 / 生成正文 / 完成 / 已停止 / 出错」：状态胶囊固定在回答标题行内不遮挡内容；收到正文第一个字即切换为「生成正文」，完成、停止、断线、超时或出错时清除进行中状态。
- 输入框新增聚焦弹簧上浮与每次按键的微弹性反馈；输入光标改为弹簧平滑移动（fork 本地 mygo 补丁），点击、换行、换字段时光标竖线顺滑跟位；聚焦时边框与光标使用主题强调色。

## 2026-12-23 — 卡片围栏容错、HTML 独立代码块与右侧预览、贴边细滚动条（0.6.11）

- 修复卡片不渲染：明确提示词中所有卡片必须使用 `card` 围栏并给出正确示例；同时客户端容错识别 `weather / recipe / quiz / flashcard / compare / itinerary / timer / stats / checklist` 等按类型命名的围栏，以及 `json`/无语言围栏中合法的卡片与图表 JSON，普通 JSON 仍按代码显示。
- HTML 与内容渲染器彻底解耦：`html` / `html-app` 代码块不再被渲染器接管，始终输出代码；工具栏顺序调整为「复制 / 下载 | 运行」，仅在点击「运行」后从右侧滑出预览面板。
- 右侧 HTML 预览改为普通 WebView：可联网（fetch/XHR/WebSocket 等）、加载外部资源并正常交互，使用临时数据存储且不暴露原生桥；预览面板内嵌圆角卡片与悬浮关闭按钮，中间分割线可拖拽调宽。
- 会话滚动条移到窗口最右侧并改为 4pt 细条，消息仍保持居中阅读列；所有渲染组件（Mermaid / 图表 / 卡片 / HTML 预览 / 代码块）统一圆角裁剪。
- 更新设置页说明与演示页，测试同步更新并全部通过。

## 2026-12-22 — 天气卡片改为纯回答数据渲染与提示词更新（0.6.10）

- 天气卡片不再请求 Open-Meteo 或任何第三方天气接口：完全由回答中 weather 卡片 JSON 的 `current` 与 `days` 渲染，立即出图、无网络等待与失败重试；`source` 与 `current.time` 仅用于底部数据来源/更新时间标注。
- 更新内置渲染器提示词：明确天气卡片必须填写真实 `location` / `current` / `days`，给出完整字段示例与天气代码含义；要求模型先通过联网搜索或可靠实时数据源获取实况与预报，再填入 JSON 并注明来源与更新时间，没有实时数据时不得编造或生成卡片。
- 天气卡片解析支持 `days` 与 `region` 字段，校验 `current` 必填、预报最多 10 天；保留 `days_fallback` 兼容旧格式；补充解析测试与演示示例。

## 2026-12-22 — 渲染组件重设计、天气卡片、右侧 HTML 预览与输入体验（0.6.9）

- 渲染结果直接呈现：移除「原生卡片 / Mermaid 图 / 数据图表 / HTML 沙盒」标题徽标、悬停工具栏与说明文案；保留块级右键菜单（复制源码、导出、画布、全屏、切换源码、重置）。HTML 沙盒不再显示占位提示卡，打开即直接内嵌渲染。
- 按 Apple 设计语言重做全部原生渲染组件：统一的圆角材质卡片、克制的层次与阴影、细线进度、环形计时器、渐变抽认卡、无背景图例与分段切换；所有悬停/按压/切换动画即时响应并遵循「减弱动态效果」。
- 原生卡片扩充到 9 类：新增天气、数据统计、清单三类；天气卡片实时拉取 Open-Meteo（地理编码 + 当前天气 + 5 日预报），展示湿度/风速/体感、矢量天气图标与更新来源，10 分钟缓存，加载与失败有安静骨架/重试，离线示例仅在请求失败后标注展示。
- 普通 `html` 代码块不再打开系统浏览器：点击运行从右侧滑出预览面板，中间分割线可 1:1 拖动调整与对话的宽度（双击复位），Esc 或悬浮关闭按钮收起；面板为轻量玻璃控制与短淡入位移动画。
- 设置页隐藏渲染器提示词开关与可编辑 Prompt，仅保留「内容渲染器」总开关；开启即始终注入内置最新协议提示词，旧自定义/损坏的提示词文件不再影响卡片与图表渲染。
- 输入体验：粘贴 3000 字以上长文本自动折叠为附件卡片（显示字数、上传状态与移除按钮），输入框保持清爽；输入框按 ↑ 调出上一条提问修改重发、↓ 回到草稿；每个对话独立保存草稿；切换对话后恢复上次阅读位置。
- 默认渲染器提示词补充天气/统计/清单格式及「直接内嵌、天气只写城市不编造数值」规则；补齐相关单元测试。

## 2026-12-22 — 内容渲染器（Mermaid / 原生图表 / 原生卡片 / HTML 沙盒）与用量账本准确性（0.6.8）

- 新增「内容渲染器」开关（设置 → 对话）：解析 ```mermaid / ```chart / ```html-app / ```card 代码块并分发到渲染器注册表；普通 html、json 仍按代码显示。
- 通用架构：流式未闭合代码块显示固定高度骨架与「正在生成」，闭合后一次性渲染；解析/渲染失败显示原始代码、原因与「让模型修复」（点击才发送）；按内容哈希缓存 + 有上限 LRU，离屏释放位图与解析结果。
- 统一工具栏：预览/源码切换、复制、导出、全屏、右侧画布；右侧画布可拖动宽度，保留最多 8 个内容版本切换；Esc 关闭全屏、⌘C 复制、⌘S 导出；块级右键菜单；Mermaid 位图可拖出到访达。
- Mermaid：离线打包 mermaid.min.js 到共享无痕 WebView，任务排队、htmlLabels:false、按屏幕倍率生成位图后原生绘制；触控板双指缩放/平移、双击复位、放大后按新倍率重绘；深浅色按需渲染；支持流程图、时序图、思维导图、时间线、甘特图、类图；可导出 SVG/PNG；无法可靠转图的类型提供交互 WebView 查看。共享 WebView 闲置 30 秒或离屏销毁。
- 原生图表：纯原生绘制 bar / line / pie / radar / sankey，严格校验字段与数据长度（最多 120 类、200 条连线），支持悬停提示/十字线、图例开关、类型切换、导出 CSV；深色模式独立配色。
- 原生卡片：quiz / flashcard / compare / recipe / itinerary / timer 六类纯原生卡片，字段校验；进度、勾选与计时状态持久化到 card-state.json，计时结束发送系统通知；未知类型或缺字段回退为代码显示。
- HTML 沙盒：默认只显示原生占位卡和「运行」；运行时创建独立无痕 WebView（与登录会话完全隔离），启用 ContentRules 拦截 http/https/ws/ftp/file、Untrusted 模式、禁止导航/弹窗/下载，CSP 仅允许内联脚本样式；启动前做联网/本地文件/弹窗运行时探针，探针不通过则不运行并说明原因；高度自适应，页面滚出屏幕或点击停止时销毁 WebView；运行新的内容会先销毁旧的（全局最多同时保留 1 个沙盒 WebView）。
- 模型端协议：内置默认渲染器提示词（含四类代码块格式、示例与「图形确实更清楚才用、数据不编造、示例需标注」规则），保存在可编辑的 renderer-prompt.md，可在设置中开关、编辑与恢复默认；与语气提示词合并注入到新对话首条消息前并隐藏，编辑或重新生成首条消息自动补带；中途切换语气按原逻辑在下一条前置并注明替换。
- 离线「渲染器演示」页面（设置 → 对话 → 打开演示，或 `-renderer-demo`）：展示全部类型与异常/流式占位状态，不消耗对话请求。
- 遵循「减弱动态效果」：悬停/淡入动画在该设置开启时即时完成。
- 用量记录准确性：每轮对话结束都会写入用量账本（即使服务端未返回用量，也会按输入+输出本地估算落账；中断的空回答至少记录输入消耗）；历史/缓存会话加载与刷新时回填缺失账本，并可用服务端真实用量升级本地估算，但不覆盖已准确记录的轮次；消息统计行、本轮消耗额度弹窗、今日消耗与数据管理统一使用同一 token 汇总逻辑。
- 新增渲染器解析/校验/缓存/演示/用量账本相关单元测试。

## 2026-12-22 — 消息导航贴边定位、朗读高亮提前跟随、总 tokens 对齐与对话语气（0.6.6）

- 消息导航卡片：滚动条移到卡片最右边缘（靠边悬浮），鼠标展开时默认滚动到当前正在阅读的问题。
- 操作栏：“继续生成”按钮移到最右侧。
- 朗读高亮：提前量与响应速度提高，按倍速同步；句尾提前平滑交接下一句背景，不再出现语音已经读到背景外、高亮还在追赶的情况。
- 统计行总 tokens 改为与“本轮消耗额度”弹窗及本地用量账本同源的总数（输入缓存命中 + 输入未命中 + 输出）；速度仍只按输出 token 与真实用时计算，旧数据自动迁移。
- “重新生成对比”栏垂直居中对齐、统一胶囊高度与单行省略，字体不歪不溢出。
- 输入框新增“语气”选项：默认不注入；选择后以隐藏标记把通用底座 + 语气提示词拼在首条消息前，界面与复制/编辑均自动隐藏；对话中途切换会在下一条消息前注入替换提示；编辑或重新生成首条消息时自动保留/补上语气；网页端可看到隐藏标记文本属于正常现象。
- 补充语气注入/隐藏/切换、编辑与重新生成保留、朗读提前交接的单元测试。

## 2026-12-22 — 朗读改用原生音频、平滑背景高亮与体验修复（0.6.5）

- 朗读崩溃修复：TTS 完全移出页面 JS，改为原生 Go WebSocket 拉取 PCM 并播放，不再因 WebKit 页面堆累积触发 JSC Collector 崩溃；同步移除后台销毁 WebView 的不安全回收路径。
- 朗读高亮重做：不再逐字变色或按词跳格，只在当前整句加柔和圆角背景，句间用平滑步进交叉淡入淡出；按音频实际位置与倍速跟随，朗读时正文不再被滚到底部。
- 引用角标去掉残留的下划线；共享链接管理页改为只覆盖设置窗口。
- 生成速度改为仅统计输出 token 的实时估算，结束后用服务端精确输出 token 与真实用时计算平均速度；旧版虚高数据自动忽略。
- 生成过程中可直接输入并发送下一问（preempt）；被中断/停止的回答新增“继续生成”按钮。
- 登录态判断加快：启动即探测并缩短超时，已登录时短暂网络抖动自动重试，不再误弹“网络不可用”。
- 支持文件拖入窗口及 PDF / DOC / XLSX / PPT / 图片 / 文本 / 代码上传（视频不在支持范围）。
- 侧栏滚动条右侧留白，不再压住会话行。
- 正文代码块标题栏滚动时吸顶（思考区代码不吸顶），新增下载按钮直接保存到「下载」文件夹。
- 设置新增“重新生成时保留对比”：旧回答自动快照，可在新回答 / 旧回答 / 并排之间切换对比。

## 2026-12-22 — 修复朗读时 WebKit 崩溃、引用角标等高（0.6.4）

- 朗读崩溃修复：崩溃报告定位到 WebKit 的 JSC Heap Collector 线程陷阱。隐藏桥接页不再只做原地刷新，而是复用同一个持久化 WebKit 会话整体重建，彻底释放 JS 堆，不需二次登录；空闲 2 分钟或朗读结束后 2 秒自动回收，朗读前等待页面重新就绪。
- 降低 TTS 期间的内存抖动：轮询间隔由 80ms 放宽到 140ms，每次最多取 8 条事件，PCM 二进制字符串分块由 32KB 降为 8KB，避免单次求值返回超大 base64 文本。
- 引用角标改为按当前正文字号计算高度：方框总高度等于字号，绘制严格落在对象框内，不再比文字高出一截；新增几何单测锁定该行为。

## 2026-12-22 — 侧栏宽度还原、会话行等距留白（0.6.3）

- 侧栏宽度恢复为原来的 258pt，不再占用对话区空间。
- 侧栏会话行改为左右各 10pt 等距留白：行本身比上一版更宽，两侧空隙完全一致，滚动条仍在最右侧贴边。

## 2026-12-22 — 引用角标去下划线、实时测速、回到底部动画与丝滑切换（0.6.2）

- 引用角标彻底去掉下划线（常规态与悬浮态都没有）：改为与正文等高的主题色圆角方框 + 白色数字，绘制覆盖整行盒以杜绝链接装饰线透出。
- 生成速度改为真实实时显示：窗口测速优先、累计 token/用时保底，从第一个 token 起就显示精确数字，移除“测速中…”占位；总 token 仍在结束后显示。
- “回到底部”圆形按钮点击后用快速平滑滚动动画滑到最下方，不再瞬间跳转。
- 会话切换去除旧列表的退场副本与位置补间，避免两份消息列表同帧渲染造成的卡顿；侧栏加宽至 292pt，标题更舒展。
- 朗读高亮改为水彩笔涂抹质感：已读词零圆角无横向内边距，拼成一条连续柔和色带，消除色块重叠与深色接缝；当前词带更深“湿笔尖”并平滑跟随语音。

## 2026-12-22 — 滚动条贴边、引用角标、朗读高亮与本地数据管理（0.6.1）

- 侧栏会话列表滚动条移至侧栏最右侧贴边显示，悬停/拖拽时淡入，不再压住会话文字。
- 引用编号胶囊改为主题色实心小徽标 + 白色粗体数字，降低高度并与正文基线对齐，底部加短进度刻线，更易辨认。
- 朗读高亮增强：已读词为主题色、当前词为高对比主题色背景 + 白字；朗读进度做缓动插值与平滑步进行，逐字跟随更顺滑。
- 生成统计：token/s 改为流式期间实时刷新（2 秒滑窗 + 指数平滑），总 token 与用时结束后显示；三项数据保存到本地，默认保留 15 天，启动时清除过期记录。
- 设置新增“数据管理”独立分类：数据用于优化体验开关、我共享的链接管理页（复制 / 删除本机记录）、导出所有历史对话；每日用量账本与本地缓存统计一并归入该分类。
- 会话“…”菜单改为缩放 + 淡入淡出 + 逐行错峰弹出动画，关闭时保留内容直到退场动画结束。
- README 精简为快速说明；新增 store/service 单测覆盖 15 天过期清理、分享链接记录与删除。

## 2026-12-22 — 逐词朗读、引用直达、每日用量与稳定性优化

- 默认主题色恢复为上一版按钮默认的深海蓝（移除云灰），主题色预设回到五种。
- 引用胶囊去除下划线并精确垂直居中；点击直接打开来源网页；悬浮来源卡片加入缓动上浮过渡并优化定位。
- 修复搜索结果网页图标大量显示失败：内置 ICO 解码并增加 CDN / Google / DuckDuckGo 多级回退。
- 右侧搜索结果面板改为小圆角悬浮卡片，结果列表逐行淡入上浮；全文搜索弹框圆角收敛为 14 并加入结果入场动画。
- 设置中的朗读音色下拉改为绝对定位浮层，不再挤压下方朗读倍速行。
- 附件缩略图右上角加入常驻清晰的移除按钮，悬浮变红放大。
- 每个对话独立记忆输入内容与附件，切换会话后恢复，并持久化到本地缓存。
- 喜欢/不喜欢激活态去掉背景色块，只保留主题色填充图标。
- 修复点击朗读或长时间使用后的崩溃：隐藏桥接 WebView 空闲时自动静默重载释放 WebKit JSC 堆，UI 缓存与预览图定期裁剪，朗读结束立即释放分词缓存；降低 TTS 轮询频率。
- 朗读高亮改为逐字/逐词推进：已读词渐变为主题色，当前词带柔和主题色背景与文字颜色过渡，平滑自动滚动对齐。
- 账号设置新增本地每日用量账本：展示今日总消耗 tokens 与金额，按日保存每轮 tokens、金额与分项明细，可点击日期展开查看。
- 版本号递增至 0.6.0，重新打包 `.app` 与 `.dmg`。

## 2026-12-22 — 朗读跟随、主题色扩展与交互打磨

- 修复思考折叠：改为手动测量自然高度的缓动裁剪动画，不再依赖退出 ghost 副本，折叠/展开丝滑且不再与回答重叠。
- 对话区顶部居中新增当前会话标题。
- 默认主题色改为云灰并新增灰色预设；主题色统一应用于新对话、发送按钮、开关与胶囊标签、选中会话与设置项、引用角标、用户气泡、喜欢/不喜欢激活态、搜索与朗读高亮。
- 侧栏“…”菜单改为向下弹出并带缓动过渡；置顶会话独立显示在顶部“置顶”分组。
- 生成统计恢复默认中性色，token 总数改为“本轮消耗额度”各项用量之和；速度、token 与用时统一两位小数（token 用量带 `.00` 后缀）。
- 本轮消耗额度弹框重新设计为更简洁的三列指标（单价/用量/金额），显示合计 tokens，并统一 `.00` 数值格式。
- 右侧消息导航垂直居中，鼠标离开后快速平滑消失。
- 修复粘贴图片后输入焦点丢失；搜索结果显示用户头像徽标，再次打开搜索框保留上次查询、结果与滚动位置。
- 朗读时自动定位回答并按 Markdown 块高亮当前朗读内容，随音频进度平滑滚动对齐；停止或结束后恢复原排版。
- 版本号递增至 0.5.0，重新打包 `.app` 与 `.dmg`。

## 2026-12-22 — 额度查看、全文搜索、主题色与生成统计

- 额度查看：完整解析并展示 `usage_breakdown`（标题、说明、徽标、合计、分节单价/用量/金额、提示与页脚进度）；服务端未返回明细时按父问题输入 token、本轮输出 token 与标准/空闲时段价格本地估算，弹框样式对齐网页端。
- 生成统计：设置 → 对话新增“显示生成统计”开关，开启后回答下方显示输出速度（tok/s）、token 用量与用时，数字带平滑缓动动画并在流式期间持续更新。
- 主题色：设置 → 外观新增五种主题色（深海蓝 / 青碧 / 松绿 / 暖橙 / 绯粉），应用于主按钮、喜欢/不喜欢激活态（实心填充图标+主题色浅底）、引用与搜索高亮等。
- 账号与缓存：设置 → 账号与缓存显示头像、昵称、账号 ID（可复制）、连接状态与本地缓存统计。
- 侧栏会话菜单：会话行“…”按钮提供 重命名 / 置顶·取消置顶 / 分享 / 删除，删除使用居中毛玻璃确认弹框；不包含多选。
- 全文搜索：新增 ⌘K / 侧边栏搜索入口，接入 `/api/v0/index/prepare` 与 `/api/v0/index/query` SSE，实时搜索全部对话标题与消息内容，主题色高亮关键词，点击结果跳转并定位消息。
- 动效与修复：思考折叠/展开改为缓动高度与透明度过渡并修复折叠后内容重叠；对话区顶部增加随滚动出现的毛玻璃渐隐；桥接请求补齐 Web 客户端标识头以获取完整功能载荷。
- 版本号递增至 0.4.0，重新打包 `.app` 与 `.dmg`。

## 2026-12-22 — 设置重做、协议修复与长思考性能优化

- 设置：改为居中左右分栏对话框（分类列表 + 内容区）并加毛玻璃背景；新增“阅读样式”分栏（字体大小 12–22、行间距、字间距与实时预览，作用于回答、思考、用户消息和输入框）和“朗读倍速”（0.75x / 1x / 1.25x / 1.5x / 2x，保持音调）。
- 修复反馈：喜欢/不喜欢改用服务端 `GOOD`/`BAD` 线值，历史反馈归一为本地 `LIKE`/`DISLIKE`。
- 修复分享：按服务端要求成对提交 `[用户问题, 回答]`，解决业务码 6（`MESSAGES_MUST_APPEAR_IN_PAIRS`）。
- 修复带文件消息被拒：上传后轮询 `/api/v0/file/fetch_files` 直到 `SUCCESS` 再发送或编辑重发，解决业务码 9；上传完成后界面即时刷新。
- 用量：SSE 解析 `accumulated_token_usage` 并持久化；用量改为居中毛玻璃弹框，无费用明细时展示累计 token 用量。
- 界面：引用胶囊数字垂直居中；搜索结果面板点击空白区域动画关闭；滚动条独立留白不再压住圆角行；思考区使用 Markdown 增量渲染并显示代码框；`html` 代码块增加“运行”按钮，写入临时文件并在默认浏览器打开。
- 性能：长思考流式时仅渲染最近 3000 字并可一键展开全部；引用改写增量缓存、消息文本零拷贝快路径、流式 token 事件 6 ms 合并刷新，长内容保持满帧。
- 版本号递增至 0.3.0，重新打包 `.app` 与 `.dmg`。

## 2026-12-22 — 朗读改用 DeepSeek 服务端 TTS

- 朗读：不再调用系统 `say`，改为在已登录页面内获取 `tts` 票据并连接 `wss://chat.deepseek.com/api/v0/chat/tts/`，按会话与消息 ID 由服务端合成，流式回传 24 kHz 单声道 s16le PCM；Go 侧用自定义流式解码器 + 300 ms 预缓冲交给 mygo 原生音频播放；支持中途停止、切换音色即停、按服务端错误码给出中文提示。
- 音色：音色列表使用服务端真实 ID（mira 贝壳 / echo 白浪 / stella 海星 / tide 暗潮），设置面板与消息按钮联动，切换后调用 `/api/v0/chat/tts/voice`。
- 协议：桥接脚本升级到 v7，新增 `ttsStart/ttsPoll/ttsStop`（带流 ID 防串台）；真实登录态探针验证 `tts/voices`、票据与 WebSocket 音频流（4 个音色、20 个 PCM 分片、约 1.97 秒音频）。
- 测试：新增 model 用量解析、store `meta` 迁移与往返、transport 扩展接口（含 TTS 流/错误/取消）、service 操作、appui PCM 解码与错误文案单测。
- 版本号递增至 0.2.0，重新打包 `.app` 与 `.dmg`。

## 2026-12-22 — 引用来源、操作栏、附件、朗读、编辑与消息导航

- 搜索结果面板：思考区“搜索到 N 个网页”显示站点图标并可点击，右侧滑出“搜索结果”面板（标题、关闭、滚动列表，每项含站点图标、站名、日期、引用编号徽标、标题与摘要），打开/关闭带位移动画与进度插值。
- 引用胶囊：正文 `[reference:N]` 渲染为灰色圆角数字胶囊；绑定所属消息 ID 解析片段引用，悬浮显示来源卡片（站点图标、站名、日期、标题、摘要），点击打开搜索结果面板并定位到对应条目。
- 消息操作栏：复制、重新生成、喜欢、不喜欢、朗读、分享、本轮消耗额度，外加“显示 N 个网页”按钮；带悬停/按压过渡、加载旋转态与复制/分享成功反馈。
- 本轮消耗额度浮层：展示总额与徽标、计费说明、输入/输出分节（单价、用量、金额）与底部对话长度占比圆环；无明细时显示占位说明。
- 附件：回形针选择文件、⌘V 粘贴剪贴板图片；最多 20 个、每个 ≤100 MB；缩略图预览与上传中/失败状态；发送携带 `ref_file_ids`，历史消息渲染图片缩略图或文档卡片。
- 朗读：调用系统 `say` 朗读回答，朗读中喇叭变为 4 根跳动音柱；再次点击停止；设置中新增“朗读音色”选择器（贝壳 / 白浪 / 海星 / 暗潮，服务端 `tts/voices` + 系统中文语音兜底）。
- 用户消息二次编辑：铅笔进入内联编辑框（蓝色描边、预填原文、回形针、取消、蓝色发送按钮），Enter 发送 / Shift+Enter 换行 / Esc 取消。
- 消息导航条：窗口最右侧一列刻度，每个用户问题一条，当前条为蓝色长条；悬浮显示右对齐的问题摘要卡片，点击滚动到对应消息。
- 流式流畅度：移除列表行位移动画与带尺寸补间的外层过渡，修正流式光标高度，回答输出期间不再抖动。
- 持久化：消息反馈等元数据存入 SQLite `messages.meta`（旧库自动 `ALTER TABLE` 迁移）。
