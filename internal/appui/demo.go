package appui

// demoThink is a long reasoning trace used by the -perf harness to exercise
// the thinking column next to a streaming answer (including code in thinking).
const demoThink = "我们需要先分析这个问题，确认每一步推导是否严谨，并把可能的边界情况列出来。\n\n" +
	"### 第一步：明确目标\n\n" +
	"目标是把递推关系转成闭式表达，同时保证数值稳定。对每个 $n$ 来说，积分 $I_n$ 都在 $[0,1]$ 上单调，因此可以先用归纳法证明上界，再考虑误差累积。\n\n" +
	"### 第二步：检查递推\n\n" +
	"由分部积分：\n\n" +
	"```go\nfunc integral(n int) float64 {\n\tacc := 1 - math.Exp(-1)\n\tfor k := 1; k <= n; k++ {\n\t\tacc = -math.Exp(-1) + float64(k)*acc\n\t}\n\treturn acc\n}\n```\n\n" +
	"这里的每一步都要确认舍入误差不会放大：系数 $k$ 随迭代增长，但 $acc$ 本身按阶乘倒数衰减，两者相互抵消。\n\n" +
	"### 第三步：核对边界\n\n" +
	"- 当 $n=0$ 时，$I_0=1-e^{-1}$，公式成立；\n- 当 $n$ 很大时，$I_n$ 趋近于 $0$，数值上接近机器精度；\n- 如果中途出现负数或 NaN，需要回到递推式检查。\n\n" +
	"### 第四步：整理表达\n\n" +
	"继续重复上面的检查，确保每一个段落、代码块与公式在长文本中都能保持稳定排版。\n\n" +
	"### 第五步：更多检查\n\n" +
	"再次核对每一项系数、符号与边界条件，确认没有遗漏。\n\n" +
	"### 第六步：补充说明\n\n" +
	"把推导过程写得更详细一些，方便逐步阅读与验证。\n\n" +
	"### 第七步：最终确认\n\n" +
	"所有条件均已检查完毕，可以给出最终回答。\n\n"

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
