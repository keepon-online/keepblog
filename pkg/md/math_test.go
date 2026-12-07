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
		{"前后段落不受影响", "前文\n\n$$\nx\n$$\n\n后文\n",
			"<p>前文</p>\n" + `<div class="katex-display-math" data-tex="x"><code>x</code></div>` + "\n<p>后文</p>"},
		{"定界符后有内容且未闭合时是普通段落", "$$x\n正文\n", "<p>$$x<br>\n正文</p>"},
		// 没等到闭合符的不算公式块：漏写一个闭合符不能把后面的正文都收进公式里
		{"未闭合时回落成段落", "$$\nabc\n", "<p>$$<br>\nabc</p>"},
		{"未闭合时其后的块结构保持原样", "前文\n\n$$\nabc\n\n## 标题\n\n- 列表项\n",
			"<p>前文</p>\n<p>$$<br>\nabc</p>\n<h2 id=\"heading\">标题</h2>\n<ul>\n<li>列表项</li>\n</ul>"},
		{"引用块里未闭合时回落成段落", "> $$\n> x\n\n后文 $$\n",
			"<blockquote>\n<p>$$<br>\nx</p>\n</blockquote>\n<p>后文 $$</p>"},
		{"列表里未闭合时回落成段落", "- $$\n  x\n\n后文 $$\n",
			"<ul>\n<li>$$<br>\nx</li>\n</ul>\n<p>后文 $$</p>"},
		{"未闭合的引用块里已有的公式不受影响", "$$\nabc\n$$\n\n$$\ndef\n",
			`<div class="katex-display-math" data-tex="abc"><code>abc</code></div>` + "\n<p>$$<br>\ndef</p>"},
		// 同一行写了几段行内公式时按段落解析，文字不能被埋进公式里
		{"一行多段行内公式不当公式块", "$$a$$ 文字 $$b$$",
			`<p><span class="katex-math" data-tex="a">a</span> 文字 <span class="katex-math" data-tex="b">b</span></p>`},
		{"一行多段行内公式（\\[ 定界）不当公式块", `\[a\] 文字 \[b\]`,
			`<p><span class="katex-math" data-tex="a">a</span> 文字 <span class="katex-math" data-tex="b">b</span></p>`},
		{"一行多段行内公式之间没有文字", "$$a$$b$$",
			`<p><span class="katex-math" data-tex="a">a</span>b$$</p>`},
		{"定界符背靠背的空公式块", "$$$$\n",
			`<div class="katex-display-math" data-tex=""><code></code></div>`},
		{"定界符之间只有空白的空公式块", "$$ $$\n",
			`<div class="katex-display-math" data-tex=""><code></code></div>`},
		// 紧跟在段落后面的 $$ 行回落成该段的懒惰续行，与普通文字的行为一致
		{"CRLF 换行下未闭合时回落成段落", "a\r\n$$\r\nb\r\n\r\nc\r\n",
			"<p>a<br>\n$$<br>\nb</p>\n<p>c</p>"},
		{"引用块里未闭合（CRLF）", "> $$\r\n> x\r\n\r\n> 后文 $$\r\n",
			"<blockquote>\n<p>$$<br>\nx</p>\n</blockquote>\n<blockquote>\n<p>后文 $$</p>\n</blockquote>"},
		{"回落成段落后行内公式照常解析", "> $$\n> x $$ y\n\n后文\n",
			"<blockquote>\n<p><span class=\"katex-math\" data-tex=\"\nx \">\nx </span> y</p>\n</blockquote>\n<p>后文</p>"},
		{"回落段落裁掉行首空白与容器末尾的空行", "- $$\n\tx\n\t\n\n后文 $$\n",
			"<ul>\n<li>$$<br>\nx</li>\n</ul>\n<p>后文 $$</p>"},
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
		{"未闭合的公式不当公式", "$$\nabc\n", false, false},
		{"一行多段行内公式", "$$a$$ 文字 $$b$$", true, false},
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

// 公式块没成立时，其中的文字照常计入字数与摘要——此前这些行被吞成公式，字数记 0。
func TestMathFallbackKeepsText(t *testing.T) {
	cases := []struct{ name, in, text string }{
		{"一行多段行内公式", "$$a$$ 文字 $$b$$", "文字"},
		{"未闭合的公式块", "$$\nabc\n后面还有正文", "abc后面还有正文"},
	}
	for _, tc := range cases {
		if got, want := CountWords([]byte(tc.in)), CountWords([]byte(tc.text)); got != want {
			t.Errorf("%s: CountWords = %d, want %d", tc.name, got, want)
		}
		if got := Excerpt([]byte(tc.in), 50); !strings.Contains(got, tc.text) {
			t.Errorf("%s: Excerpt = %q, want 含 %q", tc.name, got, tc.text)
		}
	}
}
