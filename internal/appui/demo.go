package appui

// demoAnswer is the synthetic streaming answer used by offline animation
// previews and the frame-time harness. It exercises headings, display and
// inline math, a fenced code block, a table, a quote and task lists.
const demoAnswer = "### 递推与闭式解\n\n" +
	"考虑积分 $I_n = \\int_0^1 x^n e^{-x}\\,dx$，由分部积分可得：\n\n" +
	"$$\nI_n = -e^{-1} + n I_{n-1}, \\qquad I_0 = 1 - e^{-1}\n$$\n\n" +
	"因此闭式表达为 $I_n = n!\\left(1 - e^{-1}\\sum_{k=0}^{n}\\frac{1}{k!}\\right)$，时间复杂度为 $O(n)$。\n\n" +
	"~~~go\nfunc integral(n int) float64 {\n\tacc := 1 - math.Exp(-1)\n\tfor k := 1; k <= n; k++ {\n\t\tacc = -math.Exp(-1) + float64(k)*acc\n\t}\n\treturn acc\n}\n~~~\n\n" +
	"| n | I_n 近似值 | 误差界 |\n| --- | --- | --- |\n| 1 | 0.2642 | < 1e-3 |\n| 2 | 0.1606 | < 1e-4 |\n\n" +
	"> 提示：级数展开在 $n$ 较大时仍保持数值稳定。\n\n" +
	"- [x] 推导递推关系\n- [x] 写出闭式解\n- [ ] 分析数值误差\n\n" +
	"行内公式如 $\\sum_{k=1}^{n} k = \\frac{n(n+1)}{2}$ 与 $\\sqrt{a^2+b^2}$ 会随流式输出逐词淡入。" +
	"当段落增长时，列表保持贴底并向平滑跟随，新出现的文字不会让公式或代码块闪烁。\n\n" +
	"最后再补充一段较长的说明，用来让回答持续流式输出十几秒，以便观察滚动锚定、公式缓存与帧时间的稳定性。" +
	"这段话会继续重复若干句，确保测试期间 UI 一直处于活跃的流式渲染状态。"
