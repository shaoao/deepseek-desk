# 版本与迁移结论（阶段 1 前检查）

检查日期：2026-12-22（UTC 数据取自 GitHub API 与本地源码克隆）

## 结论

**本阶段继续锁定 `mygo v0.10.0` + `lobe-mygo 301314e8`，不升级 mygo v1。** 上游适配 v1 的社区 PR（#13）已存在但**尚未合并、未经维护者评审、且仍停留在 `v1.0.0-beta.13`**（当前 mygo 已发布 beta.14），现在迁移等于把整个 UI 层押在未合并的 fork 上。建议在阶段 2/3 完成后、待 PR 合并且有正式版本时，再安排一次独立的迁移窗口；同时从现在起用分层约束把未来迁移成本限制在 `ui/` 层。

## 事实依据

### 版本时间线

| 版本 / 提交 | 日期 | 含义 |
| --- | --- | --- |
| `mygo v0.10.0`（`ebde9399`） | 2026-11-17 | 即时模式 UI 引擎：`func(c *ui.Context)`、`ui.Column(c)`、`.Clicked()`/`.Hovered()`、`ui.Local` |
| `lobe-mygo 301314e8`（main HEAD） | 2026-12-04 | 组件库，`go.mod` 固定 `mygo v0.10.0`；远端分支只有 `main`，无其它适配分支 |
| `mygo v1.0.0-beta.14`（`de401c21`） | 2026-12-18 | 全新保留式 + 信号引擎；官方迁移指南 `docs/ui/migration.md` |
| `mygo` main HEAD（`619c8c8d`） | 2026-12-21 | 新增 `PageOptions.HighRefreshRate`（>60 Hz WebView），与本次结论无关 |

### lobe-mygo 对 mygo v1 的适配状态（截至 2026-12-22）

- 仓库最后推送：`2026-12-04T06:30:54Z`；main 仍只依赖 `mygo v0.10.0`。
- **PR #13（open，未合并）**：`feat: upgrade mygo to v1.0.0-beta.13 (retained + signal engine)`，作者 `Dormxb`，创建于 2026-12-14，最后更新 2026-12-18；18 个提交、406 个文件、`+10,400 / -8,658`；GitHub 标记 `mergeable: true, mergeable_state: clean`，但**评论数为 0，无维护者评审或合并记录**。
  - PR 自述：340 个文件用 `go tool mygo migrate-ui` 重写；修复 45 个失败测试；558 个测试 / 100 个包通过；`go tool mygo vet` 零发现。
  - 目标依赖是 `v1.0.0-beta.13`，不是当前最新的 beta.14。
  - 列出的下游破坏性变化：组件签名不再接收 `*ui.Context`；`Clicked()`/`Hovered()` 等轮询 API 改为回调 / 信号绑定样式；受控值改为调用方持有的 `*ui.Signal[T]`。
- **Issue #10（open）**：`支持适配 MyGo v1.0.0-beta（保留式 / 信号驱动 UI 引擎）`，2026-12-07 由社区用户提问官方适配计划。两条评论分别为“我自己适配了下 跑了一天哈哈哈”和“wait 官方更新哈哈”——**没有官方时间表或承诺**。
- 结论：**目前不存在官方发布、可直接依赖的 mygo v1 兼容版 lobe-mygo**。

### mygo 1.0 的破坏性变化（迁移代价来源）

官方 `docs/ui/migration.md` 列出的核心变化：视图函数从“每帧执行 `func(c *ui.Context)`”变为“挂载时执行一次 `func()` + 信号驱动局部更新”；`ui.Column(c)` → `ui.Column()`；普通字段或 `ui.Local` → `ui.NewSignal` / `ui.NewMemo`；`.Clicked()` → `.OnClick(...)`；链式样式 → `s.*` 样式属性；`if`/`for` → `ui.Show`/`ui.For`/`ui.Dynamic`；`Hovered()` → `s.Hover(...)`；跨 goroutine 用 `c := ui.Current()` + `c.Post(...)` 或 `win.Update`；另有多个“同名不同义”的静默变化（`ui.Effect`、`ui.Current`、`ui.Placement`、`ui.Transition`、`ui.Selector`、`ui.Transform`、`ui.Matrix` 零值等）。

## 现在迁移 vs 以后迁移

| 维度 | 现在迁移（阶段 1 内） | 以后迁移（独立窗口，PR 合并后） |
| --- | --- | --- |
| 依赖来源 | 必须依赖未合并 PR 分支 / fork，或自行回溯 406 个文件；版本 beta.13 ≠ beta.14 | 官方 main / 正式 tag，可跟随 mygo 稳定版 |
| 对阶段 1 的影响 | 高：登录、Bridge、渲染验证全部停摆去做 UI 重写，且随时可能因上游变化返工 | 低：阶段 1–3 业务价值先落地 |
| 需要重写的部分 | 全部现有 UI：`internal/probe` 约 1,820 行（9 个文件）+ 全部新增聊天界面；lobe-mygo 组件语义变化波及每个控件 | 仅 `ui/` 层 + 少量组件绑定；业务/传输/状态零改动（前提是分层守住） |
| mygo 自身 API | 迁移指南 + `migrate-ui` 工具可覆盖大部分机械改写，但静默语义变化需逐项核对 | 同左，但可对照已评审的 lobe-mygo 迁移代码 |
| 估算工作量 | 不可控（依赖未合并上游 PR） | PR 合并：我们自己的 UI 层约 2–4 天 + 回归（估算）；PR 不合并：只移植我们用到的少量 lobe-mygo 组件（`Button`、`ActionIcon`、`DraggablePanel`、主题 token、7 个 lucide 图标）或自研替代，约 3–5 天 + 回归（估算） |

### 我们的耦合面（当前量化）

- 业务外 UI 文件共 9 个、1,820 行（阶段 0 探针），全部在 `internal/probe` 与 `main.go`。
- 实际用到的 lobe-mygo 公开接口很少：`action.Button`（13 处）、`action.ActionIcon`（1 处）、`layout.DraggablePanel`（1 处）、`theme.Apply` / `theme.TokensOf` / `theme.Tokens`、`lucide` 图标（7 种）；其余渲染直接使用 mygo 的 `ui` 与 `ui/markdown`。
- 这说明即使上游 PR 长期不合并，迁移或替换成本也是**有界的**，不必现在冒险。

## 建议（阶段 1 执行约束）

1. **依赖冻结**：`go.mod` 保持 `mygo v0.10.0` + `lobe-mygo v0.0.0-20261204063053-301314e86855`；本阶段不升级、不引入 PR 分支。
2. **UI 无关分层**（从阶段 1 第一天起执行）：`internal/transport`、`internal/service`、`internal/state`、`internal/model` 等包禁止导入 `github.com/egoist/mygo/ui`、`github.com/lobehub/lobe-mygo/...` 与 `ui/markdown`；用依赖规则测试/脚本在 CI 中强制。UI 代码集中在 `internal/ui`（或等价包），只通过纯 Go 接口读取状态、调用服务。
3. **监控升级信号**：定期查看 lobe-mygo PR #13 是否合入 main、是否发布兼容 `v1.0.0-beta.14+` 的版本；若合并且被维护者评审通过，再提交迁移提案（单独分支、单独验收），不在功能阶段混做。
4. **不因 UI 框架限制业务能力**：流式解析、SSE、Bridge 传输、SQLite 缓存、Keychain、WebView 持久化全部放在纯 Go 层，不依赖即时模式或信号模式。
