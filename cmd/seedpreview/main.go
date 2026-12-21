// Command seedpreview fills a throwaway cache with sample data for UI
// previews and performance screenshots. It is a development helper only.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"deepmac/internal/model"
	"deepmac/internal/store"
)

func main() {
	dir := os.Args[1]
	_ = os.RemoveAll(dir)
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		panic(err)
	}
	defer st.Close()
	now := model.NowMillis()
	day := int64(24 * 3600 * 1000)
	sessions := []model.Session{
		{ID: "s-math", Title: "勾股定理证明与公式排版", UpdatedAt: now - 1000, Pinned: true},
		{ID: "s-code", Title: "用 Go 写一个并发安全的 LRU 缓存", UpdatedAt: now - 60000},
		{ID: "s-search", Title: "今日微博热搜", UpdatedAt: now, Pinned: true},
		{ID: "s-cite", Title: "引用与思考代码预览", UpdatedAt: now - 500},
		{ID: "s-long", Title: "长对话与公式压测", UpdatedAt: now - 3600000},
		{ID: "s-empty", Title: "空的缓存会话", UpdatedAt: now - 7200000},
		{ID: "s-yday", Title: "昨天的数学问题", UpdatedAt: now - day - 3600000},
		{ID: "s-week", Title: "本周代码评审要点", UpdatedAt: now - 4*day},
		{ID: "s-month", Title: "月度总结草稿", UpdatedAt: now - 16*day},
		{ID: "s-old", Title: "更早的对话：旅行计划", UpdatedAt: now - 95*day},
	}
	// Extra history rows so the sidebar scrolls and its frosted bottom fade is visible.
	for i := 0; i < 30; i++ {
		sessions = append(sessions, model.Session{
			ID:        fmt.Sprintf("s-fill-%02d", i),
			Title:     fmt.Sprintf("示例历史对话 %02d", i+1),
			UpdatedAt: now - int64(2+(i*3)%120)*day - int64(i+1)*60000,
		})
	}
	if err := st.UpsertSessions(sessions); err != nil {
		panic(err)
	}
	msgs := []model.Message{
		{ID: "m1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 9000, AccumulatedTokenUsage: 72, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "证明勾股定理，带公式，并用表格对比 TCP 与 UDP。"}}},
		{ID: "m2", ParentID: "m1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 8000, AccumulatedTokenUsage: 3555, Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "先给出构造法证明：作边长为 a+b 的正方形，内部放置四个全等直角三角形，中间形成边长为 c 的正方形。比较两种面积表达即可。"},
			{Type: model.FragResponse, Content: "## 勾股定理的构造证明\n\n设直角三角形两条直角边为 $a, b$，斜边为 $c$。构造边长为 $a+b$ 的大正方形，在四个角各放一个全等直角三角形：\n\n$$\n(a+b)^2 = 4 \\cdot \\frac{1}{2}ab + c^2\n$$\n\n展开左边：\n\n$$\na^2 + 2ab + b^2 = 2ab + c^2 \\quad\\Longrightarrow\\quad a^2 + b^2 = c^2\n$$\n\n行内也会渲染：$e^{i\\pi}+1=0$，以及 S = \\pi r^2 这类写法用 `$S = \\pi r^2$`。\n\n```go\nfunc sum(n int) int {\n\ts := 0\n\tfor i := 1; i <= n; i++ {\n\t\ts += i\n\t}\n\treturn s\n}\n```\n\n| 特性 | TCP | UDP |\n| --- | --- | --- |\n| 连接 | 面向连接 | 无连接 |\n| 可靠性 | 可靠有序 | 不保证送达 |\n| 首部 | 20 字节起 | 8 字节 |\n\n> 注意：$a, b$ 为直角边，$c$ 为斜边。\n\n- [x] 构造大正方形\n- [x] 展开并化简\n- [ ] 推广到三维\n"}},
		},
	}
	if err := st.ReplaceMessages("s-math", msgs); err != nil {
		panic(err)
	}
	codeMsgs := []model.Message{
		{ID: "c1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 61000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "用 Go 写一个并发安全的 LRU 缓存"}}},
		{ID: "c2", ParentID: "c1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 60000, Fragments: []model.Fragment{{Type: model.FragResponse, Content: "下面是一个最小实现：\n\n```go\ntype LRU struct {\n\tmu    sync.Mutex\n\tcap   int\n\torder *list.List\n\titems map[string]*list.Element\n}\n```\n\n时间复杂度为 $O(1)$。"}}},
	}
	_ = st.ReplaceMessages("s-code", codeMsgs)

	usageJSON := `{"title":"本轮消耗额度","description":"按「空闲时段」价格计算","badges":[{"text":"限时免费","style":"FREE"}],"cost":[{"label":"total","value":"0.00760236","currency":"CNY"}],"footer":{"text":"截至本轮，对话长度已用 0%"},"sections":[{"title":"输入","items":[{"title":"输入 · 缓存命中","unit_price":"0.02 元 / 百万 tokens","quantity":"3,968 tokens","cost":"0.00007936 元"},{"title":"输入 · 缓存未命中","subtitle":"首次提交的提示词按未命中缓存计费","unit_price":"2 元 / 百万 tokens","quantity":"1,212 tokens","cost":"0.002424 元"}]},{"title":"输出","items":[{"title":"输出","unit_price":"8 元 / 百万 tokens","quantity":"637 tokens","cost":"0.005098 元"}]}]}`
	hotResults := []model.SearchResult{
		{URL: "https://example.com/hot", Title: "微博热搜榜实时更新 - 热搜第一：多地迎来今冬最强降温", SiteName: "微博", SiteIcon: "https://cdn.deepseek.com/site-icons/hupu.com", Snippet: "实时更新微博热搜榜，包含话题热度、讨论量与即时排名变化。example.com", PublishedAt: 1797667200},
		{URL: "https://example.com/news", Title: "今日热点新闻汇总（2026年12月22日）", SiteName: "新闻", SiteIcon: "https://cdn.deepseek.com/site-icons/baidu.com", Snippet: "汇总当日国内外重要新闻：寒潮预警、年度科技盘点发布、多项体育赛事赛况。", PublishedAt: 1797660000},
		{URL: "https://example.com/finance", Title: "财经要闻速览：年度经济数据与市场回顾", SiteName: "财经", SiteIcon: "https://cdn.deepseek.com/site-icons/weibo.com", Snippet: "年度经济数据公布，市场关注消费复苏与制造业投资的最新变化。", PublishedAt: 1797656400},
		{URL: "https://example.com/sports", Title: "体育赛事赛况：本周焦点比赛时间表", SiteName: "体育", SiteIcon: "https://cdn.deepseek.com/site-icons/github.com", Snippet: "本周多项焦点赛事开打，以下是完整赛程与直播入口整理。", PublishedAt: 1797649200},
		{URL: "https://example.com/tech", Title: "年度科技盘点：十款值得关注的硬件产品", SiteName: "科技", SiteIcon: "https://cdn.deepseek.com/site-icons/bilibili.com", Snippet: "从芯片到终端，年度科技产品盘点与行业趋势总结。", PublishedAt: 1797642000},
		{URL: "https://example.com/life", Title: "降温天气出行与健康防护提示", SiteName: "生活", SiteIcon: "https://cdn.deepseek.com/site-icons/zhihu.com", Snippet: "多地气温骤降，出行注意保暖，老人儿童减少清晨户外活动。", PublishedAt: 1797634800},
	}
	hotRefs := make([]model.FragmentRef, 0, len(hotResults))
	for _, r := range hotResults {
		hotRefs = append(hotRefs, model.FragmentRef{ID: "ts-hot", Type: "SEARCH", URLs: []string{r.URL}})
	}
	// Ids above are per-reference placeholders; give each reference the shared
	// tool id so resolveRef can match the TOOL_SEARCH fragment.
	for i := range hotRefs {
		hotRefs[i].ID = "ts-hot"
	}
	searchMsgs := []model.Message{
		{ID: "q1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 121000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "今日微博热搜有哪些？"}}},
		{ID: "q2", ParentID: "q1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 120000,
			Feedback: model.FeedbackLike, AccumulatedTokenUsage: 7936, UsageBreakdown: []byte(usageJSON),
			Fragments: []model.Fragment{
				{Type: model.FragThink, Content: "用户想知道今日的微博热搜。我需要搜索当天的微博热搜榜，并同时打开相关链接以核实来源。", ElapsedSecs: 0.6},
				{ID: "ts-hot", Type: "TOOL_SEARCH", Status: "FINISHED", Content: "搜索到 6 个网页", Queries: []model.SearchQuery{{Query: "2026-12-22 微博热搜"}, {Query: "今日微博热搜榜"}}, Results: hotResults},
				{Type: model.FragThink, Content: "搜索结果给出了一些相关条目。为了全面了解，需要同时打开所有相关的链接进行核实。", ElapsedSecs: 0.4},
				{ID: "to-hot", Type: "TOOL_OPEN", Status: "FINISHED", Result: &model.SearchResult{URL: hotResults[0].URL, Title: "微博热搜榜实时更新 - 热搜第一：示例话题", SiteName: "微博", SiteIcon: hotResults[0].SiteIcon, PublishedAt: hotResults[0].PublishedAt}},
				{ID: "to-news", Type: "TOOL_OPEN", Status: "FINISHED", Result: &model.SearchResult{URL: hotResults[1].URL, Title: "今日热点新闻汇总（2026年12月22日）", SiteName: "新闻", Snippet: hotResults[1].Snippet, PublishedAt: hotResults[1].PublishedAt}},
				{Type: model.FragThink, Content: "这些搜索结果提供了今日微博热搜的多个条目。整理一份当日热搜榜摘要并注明来源。", ElapsedSecs: 0.5},
				{Type: model.FragResponse, Content: "今日微博热搜摘要如下[reference:0]：\n\n- 示例话题一：多地迎来降温天气[reference:1]\n- 示例话题二：年度科技盘点发布[reference:2]\n- 示例话题三：体育赛事赛况[reference:3]\n\n以上内容整理自搜索结果，仅供参考。", References: hotRefs},
			},
		},
		{ID: "q3", ParentID: "q2", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 100000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "还有别的吗"}}},
		{ID: "q4", ParentID: "q3", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 99000, Feedback: model.FeedbackDislike,
			Fragments: []model.Fragment{
				{ID: "ts-more", Type: "TOOL_SEARCH", Status: "FINISHED", Content: "搜索到 2 个网页", Queries: []model.SearchQuery{{Query: "今日财经要闻"}}, Results: []model.SearchResult{hotResults[2], hotResults[5]}},
				{Type: model.FragResponse, Content: "补充两点：\n\n1. 财经方面，年度经济数据与市场回顾同样是讨论焦点[reference:0]。\n2. 出行方面，多地发布降温天气出行与健康防护提示[reference:1]。\n\n如需更细的分类榜单，可以告诉我具体方向。", References: []model.FragmentRef{{ID: "ts-more", Type: "SEARCH", URLs: []string{hotResults[2].URL}}, {ID: "ts-more", Type: "SEARCH", URLs: []string{hotResults[5].URL}}}},
			},
		},
		{ID: "q5", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 80000, Fragments: []model.Fragment{
			{Type: model.FragRequest, Content: "看看这张截图里的内容，顺便解释一下"},
			{Type: "FILE", Files: []model.FileInfo{{ID: "file-preview-1", Status: "SUCCESS", FileName: "screenshot-notes.png", FileSize: 482133, IsImage: true, Width: 1280, Height: 800}}},
		}},
		{ID: "q6", ParentID: "q5", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 79000,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "这是一张截图附件示例。上传文件后会以图片缩略图展示，点击可在浏览器打开原图；文档类附件则以卡片显示文件名与大小。"}}},
		{ID: "q7", ParentID: "q6", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 60000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "陈泽和陈伯现在的比赛是啥"}}},
		{ID: "q8", ParentID: "q7", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 59000,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "目前没有检索到明确赛程信息，可以开启「联网搜索」后再问一次，或补充赛事名称与时间范围。"}}},
		{ID: "q9", ParentID: "q8", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 40000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "陈泽和陈伯现在的比赛是啥，顺便看看赛程安排"}}},
		{ID: "q10", ParentID: "q9", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 39000,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "建议直接查看赛事官方渠道的实时赛程与比分页；如果需要，我可以帮你整理一个查询模板。"}}},
		{ID: "q11", ParentID: "q10", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 20000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "hello"}}},
		{ID: "q12", ParentID: "q11", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 19000,
			Fragments: []model.Fragment{{Type: model.FragResponse, Content: "你好！有什么我可以帮你的？"}}},
	}
	_ = st.ReplaceMessages("s-search", searchMsgs)
	citeMsgs := []model.Message{
		{ID: "ct1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 4000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "总结一下，并展示思考里的代码框与引用数字"}}},
		{ID: "ct2", ParentID: "ct1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 3500, Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "先检查一下示例代码，再整理结论：\n\n```go\nfunc add(a, b int) int {\n\treturn a + b\n}\n```\n\n确认引用编号与正文基线对齐。", ElapsedSecs: 1.2},
			{ID: "ts-cite", Type: "TOOL_SEARCH", Status: "FINISHED", Content: "搜索到 2 个网页", Results: []model.SearchResult{hotResults[0], hotResults[1]}},
			{Type: model.FragResponse, Content: "根据资料，增长[reference:0]，下降[reference:1]。\n\n```html\n<!doctype html>\n<html>\n<body style=\"font-family: system-ui; padding: 24px\">\n<h1>DeepMac HTML 预览</h1>\n<p>点击运行按钮后会在默认浏览器中打开这个页面。</p>\n</body>\n</html>\n```", References: []model.FragmentRef{{ID: "ts-cite", Type: "SEARCH", URLs: []string{hotResults[0].URL}}, {ID: "ts-cite", Type: "SEARCH", URLs: []string{hotResults[1].URL}}}},
		}},
	}
	_ = st.ReplaceMessages("s-cite", citeMsgs)

	// Long conversation with many formulas and code blocks for performance
	// measurements.
	long := make([]model.Message, 0, 40)
	for i := 0; i < 20; i++ {
		base := now - int64(120000) + int64(i)*100
		long = append(long,
			model.Message{ID: fmt.Sprintf("l-u-%d", i), Role: model.RoleUser, Status: model.StatusOK, CreatedAt: base, Fragments: []model.Fragment{{Type: model.FragRequest, Content: fmt.Sprintf("第 %d 题：推导积分并给出复杂度。", i+1)}}},
			model.Message{ID: fmt.Sprintf("l-a-%d", i), ParentID: fmt.Sprintf("l-u-%d", i), Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: base + 1, Fragments: []model.Fragment{{Type: model.FragResponse, Content: fmt.Sprintf(longAnswer, i+1)}}},
		)
	}
	_ = st.ReplaceMessages("s-long", long)
	_ = st.SaveSettings(model.Settings{Theme: model.ThemeDark, Thinking: false, Search: false, ShowThink: true,
		FontSize: model.DefaultFontSize, LineHeight: model.DefaultLineHeight, LetterSpacing: model.DefaultLetterSpacing,
		ReadSpeed: model.DefaultReadSpeed, ShowStats: true, Accent: model.DefaultAccent}) // default blue

	// Sample local usage ledger for Settings → Account previews.
	todayStr := time.Now().Format("2006-01-02")
	ydayStr := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	_ = st.UpsertUsageRecord(model.UsageRecord{
		MessageID: "seed-usage-1", SessionID: "s-search", Title: "今日微博热搜", Day: todayStr, CreatedAt: now - 120000,
		Tokens: 5817, CostCNY: 0.00760236,
		Details: []model.UsageDetail{
			{Title: "输入 · 缓存命中", Quantity: "3,968 tokens", Cost: "0.00007936 元"},
			{Title: "输入 · 缓存未命中", Quantity: "1,212 tokens", Cost: "0.002424 元"},
			{Title: "输出", Quantity: "637 tokens", Cost: "0.005098 元"},
		},
	})
	_ = st.UpsertUsageRecord(model.UsageRecord{
		MessageID: "seed-usage-2", SessionID: "s-math", Title: "勾股定理证明与公式排版", Day: todayStr, CreatedAt: now - 3600000,
		Tokens: 3555, CostCNY: 0.00412800,
		Details: []model.UsageDetail{{Title: "输出", Quantity: "3,555 tokens", Cost: "0.004128 元"}},
	})
	_ = st.UpsertUsageRecord(model.UsageRecord{
		MessageID: "seed-usage-3", SessionID: "s-code", Title: "用 Go 写一个并发安全的 LRU 缓存", Day: ydayStr, CreatedAt: now - day - 3600000,
		Tokens: 8210, CostCNY: 0.01234800,
		Details: []model.UsageDetail{
			{Title: "输入 · 缓存未命中", Quantity: "4,100 tokens", Cost: "0.008200 元"},
			{Title: "输出", Quantity: "4,110 tokens", Cost: "0.004148 元"},
		},
	})
	// Persisted per-conversation draft with an uploaded attachment, used to
	// preview draft restoration and the attachment remove badge.
	_ = st.SetMeta("draft:s-empty", `{"input":"这个草稿在切换对话后仍然保留","attachments":[{"key":"att-1","name":"季度报告.pdf","mime":"application/pdf","size":182400,"file_id":"file-draft-demo"}]}`)
	fmt.Println("seeded", dir)
}

var longAnswer = `### 第 %d 题\n\n考虑积分 $I_n = \int_0^1 x^n e^{-x}\,dx$，由分部积分可得递推：\n\n$$\nI_n = -e^{-1} + n I_{n-1}, \qquad I_0 = 1 - e^{-1}\n$$\n\n因此 $I_n$ 的闭式表达为：\n\n$$\nI_n = n! \left(1 - e^{-1}\sum_{k=0}^{n}\frac{1}{k!}\right)\n$$\n\n~~~go\nfunc integral(n int) float64 {\n\tacc := 1 - math.Exp(-1)\n\tfor k := 1; k <= n; k++ {\n\t\tacc = -math.Exp(-1) + float64(k)*acc\n\t}\n\treturn acc\n}\n~~~\n\n| n | I_n 近似值 | 误差界 |\n| --- | --- | --- |\n| 1 | 0.2642 | < 1e-3 |\n| 2 | 0.1606 | < 1e-4 |\n\n复杂度为 $O(n)$ 时间、$O(1)$ 空间。行内公式如 $\sum_{k=1}^{n} k = \frac{n(n+1)}{2}$ 与 $\sqrt{a^2+b^2}$ 保持基线对齐。`
