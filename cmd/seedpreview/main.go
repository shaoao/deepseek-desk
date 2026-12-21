// Command seedpreview fills a throwaway cache with sample data for UI
// previews and performance screenshots. It is a development helper only.
package main

import (
	"fmt"
	"os"
	"path/filepath"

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
		{ID: "m1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 9000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "证明勾股定理，带公式，并用表格对比 TCP 与 UDP。"}}},
		{ID: "m2", ParentID: "m1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 8000, Fragments: []model.Fragment{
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

	searchMsgs := []model.Message{
		{ID: "q1", Role: model.RoleUser, Status: model.StatusOK, CreatedAt: now - 121000, Fragments: []model.Fragment{{Type: model.FragRequest, Content: "今日微博热搜有哪些？"}}},
		{ID: "q2", ParentID: "q1", Role: model.RoleAssistant, Status: model.StatusOK, CreatedAt: now - 120000, Fragments: []model.Fragment{
			{Type: model.FragThink, Content: "用户想知道今日的微博热搜。我需要搜索当天的微博热搜榜，并同时打开相关链接以核实来源。", ElapsedSecs: 0.6},
			{Type: "TOOL_SEARCH", Status: "FINISHED", Content: "搜索到 9 个网页", Queries: []model.SearchQuery{{Query: "2026-12-22 微博热搜"}, {Query: "今日微博热搜榜"}}, Results: []model.SearchResult{
				{URL: "https://example.com/hot", Title: "微博热搜榜实时更新", SiteName: "微博", SiteIcon: ""},
				{URL: "https://example.com/news", Title: "今日热点新闻汇总", SiteName: "新闻", SiteIcon: ""},
				{URL: "https://example.com/finance", Title: "财经要闻速览", SiteName: "财经", SiteIcon: ""},
			}},
			{Type: model.FragThink, Content: "搜索结果给出了一些相关条目。为了全面了解，需要同时打开所有相关的链接进行核实。", ElapsedSecs: 0.4},
			{Type: "TOOL_OPEN", Status: "FINISHED", Result: &model.SearchResult{URL: "https://example.com/hot", Title: "微博热搜榜实时更新 - 热搜第一：示例话题", SiteName: "微博"}},
			{Type: "TOOL_OPEN", Status: "FINISHED", Result: &model.SearchResult{URL: "https://example.com/news", Title: "今日热点新闻汇总（2026年12月22日）", SiteName: "新闻"}},
			{Type: model.FragThink, Content: "这些搜索结果提供了今日微博热搜的多个条目。整理一份当日热搜榜摘要并注明来源。", ElapsedSecs: 0.5},
			{Type: model.FragResponse, Content: "今日微博热搜摘要如下[reference:0]：\n\n- 示例话题一：多地迎来降温天气\n- 示例话题二：年度科技盘点发布\n- 示例话题三：体育赛事赛况\n\n以上内容整理自搜索结果，仅供参考。"},
		}},
	}
	_ = st.ReplaceMessages("s-search", searchMsgs)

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
	_ = st.SaveSettings(model.Settings{Theme: model.ThemeDark, Thinking: false, Search: false, ShowThink: true})
	fmt.Println("seeded", dir)
}

var longAnswer = `### 第 %d 题\n\n考虑积分 $I_n = \int_0^1 x^n e^{-x}\,dx$，由分部积分可得递推：\n\n$$\nI_n = -e^{-1} + n I_{n-1}, \qquad I_0 = 1 - e^{-1}\n$$\n\n因此 $I_n$ 的闭式表达为：\n\n$$\nI_n = n! \left(1 - e^{-1}\sum_{k=0}^{n}\frac{1}{k!}\right)\n$$\n\n~~~go\nfunc integral(n int) float64 {\n\tacc := 1 - math.Exp(-1)\n\tfor k := 1; k <= n; k++ {\n\t\tacc = -math.Exp(-1) + float64(k)*acc\n\t}\n\treturn acc\n}\n~~~\n\n| n | I_n 近似值 | 误差界 |\n| --- | --- | --- |\n| 1 | 0.2642 | < 1e-3 |\n| 2 | 0.1606 | < 1e-4 |\n\n复杂度为 $O(n)$ 时间、$O(1)$ 空间。行内公式如 $\sum_{k=1}^{n} k = \frac{n(n+1)}{2}$ 与 $\sqrt{a^2+b^2}$ 保持基线对齐。`
