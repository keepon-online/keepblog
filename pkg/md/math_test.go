package md

import (
	"strings"
	"testing"
)

func trimNL(s string) string { return strings.TrimSuffix(s, "\n") }

// 行内公式的定界规则与编辑器预览对齐；单个 $ 比 $5/$10 这类金额写法从严。
func TestMathInline(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"单个 $ 行内公式", "质能方程 $E=mc^2$ 很有名",
			`<p>质能方程 <span class="katex-math" data-tex="E=mc^2">E=mc^2</span> 很有名</p>`},
		{"双 $ 行内公式", "等式 $$a+b=c$$ 成立",
			`<p>等式 <span class="katex-math" data-tex="a+b=c">a+b=c</span> 成立</p>`},
		{"圆括号定界", `行内 \(x_i\) 下标`,
			`<p>行内 <span class="katex-math" data-tex="x_i">x_i</span> 下标</p>`},
		{"金额写法不当公式", "价格 $5，运费 $3", "<p>价格 $5，运费 $3</p>"},
		{"闭合符后紧跟数字不当公式", "花了 $5 和 $10 元", "<p>花了 $5 和 $10 元</p>"},
		{"开定界符后是空白不当公式", "符号 $ x$ 不是公式", "<p>符号 $ x$ 不是公式</p>"},
		{"转义的 $ 保持原样", `价格 \$5`, "<p>价格 $5</p>"},
		{"代码跨度里不解析", "变量 `$x$` 不变", "<p>变量 <code>$x$</code> 不变</p>"},
		{"源码里的特殊字符被转义", "$a<b$ & $c$",
			`<p><span class="katex-math" data-tex="a&lt;b">a&lt;b</span> &amp; <span class="katex-math" data-tex="c">c</span></p>`},
		{"跨行的 $$ 公式", "文字 $$a\nb$$ 结尾",
			"<p>文字 <span class=\"katex-math\" data-tex=\"a\nb\">a\nb</span> 结尾</p>"},
		{"未闭合的 $$ 保持原样", "文字 $$a\nb 结尾", "<p>文字 $$a<br>\nb 结尾</p>"},
	}
	for _, tc := range cases {
		if got := trimNL(ToHTML([]byte(tc.in))); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// 独占段落的 $$ 与 \[ 是块级公式。
func TestMathBlock(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"多行 $$", "$$\nx^2 + y^2 = z^2\n$$\n",
			`<div class="katex-display-math" data-tex="x^2 + y^2 = z^2"><code>x^2 + y^2 = z^2</code></div>`},
		{"单行 $$", "$$E = mc^2$$\n",
			`<div class="katex-display-math" data-tex="E = mc^2"><code>E = mc^2</code></div>`},
		{"多行 \\[", "\\[\n\\int_0^1 x\\,dx\n\\]\n",
			`<div class="katex-display-math" data-tex="\int_0^1 x\,dx"><code>\int_0^1 x\,dx</code></div>`},
		{"闭合符前有内容", "$$\na + b\n= c$$\n",
			"<div class=\"katex-display-math\" data-tex=\"a + b\n= c\"><code>a + b\n= c</code></div>"},
		{"未闭合到文末", "$$\nabc\n", `<div class="katex-display-math" data-tex="abc"><code>abc</code></div>`},
		{"前后段落不受影响", "前文\n\n$$\nx\n$$\n\n后文\n",
			"<p>前文</p>\n" + `<div class="katex-display-math" data-tex="x"><code>x</code></div>` + "\n<p>后文</p>"},
		{"定界符后有内容且未闭合时是普通段落", "$$x\n正文\n", "<p>$$x<br>\n正文</p>"},
	}
	for _, tc := range cases {
		if got := trimNL(ToHTML([]byte(tc.in))); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// Render 标出需要前台脚本的语法，供文章页按需加载。
func TestRenderContentFlags(t *testing.T) {
	cases := []struct {
		name       string
		in         string
		hasMath    bool
		hasMermaid bool
	}{
		{"纯文本", "普通段落", false, false},
		{"行内公式", "有 $x$ 公式", true, false},
		{"块级公式", "$$\nx\n$$\n", true, false},
		{"mermaid 图表", "```mermaid\nflowchart TD\n  A --> B\n```\n", false, true},
		{"语言名不区分大小写", "```Mermaid\nflowchart TD\n```\n", false, true},
		{"普通代码块", "```go\nfmt.Println()\n```\n", false, false},
		{"公式与图表都有", "$x$\n\n```mermaid\nflowchart TD\n```\n", true, true},
	}
	for _, tc := range cases {
		r := Render([]byte(tc.in))
		if r.HasMath != tc.hasMath || r.HasMermaid != tc.hasMermaid {
			t.Errorf("%s: HasMath, HasMermaid = %v, %v; want %v, %v", tc.name, r.HasMath, r.HasMermaid, tc.hasMath, tc.hasMermaid)
		}
	}
	if r := Render(nil); r.HasMath || r.HasMermaid {
		t.Error("空内容不应带任何标记")
	}
}

// 公式源码不计入字数，也不进摘要。CountWords 的口径是"非空白字符数"。
func TestMathNotCountedAsText(t *testing.T) {
	if with, without := CountWords([]byte("正文 $abc def$ 结束")), CountWords([]byte("正文  结束")); with != without {
		t.Errorf("CountWords(含公式) = %d, want 与不含公式一致 = %d", with, without)
	}
	if got := Excerpt([]byte("正文 $abc def$ 结束"), 50); strings.Contains(got, "abc") || !strings.Contains(got, "结束") {
		t.Errorf("Excerpt = %q, want 不含公式源码", got)
	}
}
