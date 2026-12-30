# DeepMac

原生 macOS DeepSeek 网页版客户端（Go + mygo）。单窗口、原生对话界面；内嵌 WebKit 仅用于手动登录与页内 Bridge 请求，不使用官方 API / API Key。

> 第三方实验项目，与 DeepSeek 官方无关。登录态保存在应用专属 WebKit 会话，Bundle ID `app.deepmac.client`，更新后通常无需二次登录。

## 主要功能

- **对话**：原生会话列表（按日期分组、懒加载、⌘K 全文搜索）、虚拟化消息流、流式回答、思考过程、Markdown / 代码高亮 / 原生公式排版。
- **来源**：搜索结果站点图标与右侧结果面板，`[reference:N]` 引用胶囊悬浮来源卡；可复制、重新生成、反馈、朗读、分享、查看用量。
- **输入**：深度思考 / 联网搜索开关、文件选择与图片粘贴（≤20 个，每个 ≤100 MB）、按会话保存草稿与附件、用户消息二次编辑。
- **朗读**：服务端 TTS，四种音色、倍速控制、逐字高亮跟随与自动滚动。
- **设置**：外观 / 主题色、对话、阅读样式、朗读、连接、账号管理、数据管理（分享链接、导出历史、用量账本、15 天本地统计）。

## 构建与运行

要求 macOS 15+、Go 1.27+；Apple Silicon 已验证。

```bash
go build -o bin/deepmac .
./bin/deepmac
```

首次启动在唯一窗口内显示登录页，登录后自动进入原生对话。

开发参数：`-version`、`-diag`、`-open-settings`、`-settings-tab <id>`、`-preview-session <id>`、`-open-usage`、`-open-search`、`-collapsed`、`-skip-login`、`-force-theme light|dark|system`、`-demo-stream`、`-shot <png>`、`-perf <json>`。数据目录可用 `DEEPMAC_HOME` 覆盖。

## 测试与打包

```bash
go test ./...
go vet ./...
./scripts/package.sh            # 仅本地打包
./scripts/package.sh --release  # 打包并发布 GitHub Release（需 gh 已登录且工作区干净、与 origin/main 同步）
```

产物：`dist/DeepMac.app`、`dist/DeepMac-<版本>-<架构>.dmg`。更新检查读取 GitHub Releases 的最新版本，所以发版时请用 `--release`，否则应用内检查更新看不到新版本。脚本使用 ad-hoc 签名，未公证；跨机器分发需开发者证书重签并公证。

## 文档

- `docs/protocol.md`：接口协议与 BridgeTransport
- `docs/features.md`：功能验收清单
- `docs/rendering.md`：渲染与动效
- `docs/evidence/deepseek-stage1/`：截图与帧时间证据
- `CHANGELOG.md`：更新内容

## 限制

依赖网页协议，接口变化可能导致功能失效；实验性直连关闭；第三方登录回调、VoiceOver、外接屏帧率与输入法候选窗位置需人工验收。代码仅供学习与个人使用，DeepSeek 商标归其权利人所有。
