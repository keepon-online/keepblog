package md

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 白名单内的无属性标签放行，其余原始 HTML 维持丢弃。
func TestRawHTMLAllowlist(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"br", "第一行<br>第二行", "<p>第一行<br>第二行</p>"},
		{"自闭合 br", "第一行<br/>第二行", "<p>第一行<br/>第二行</p>"},
		// 标签名与 > 之间可以有空格，与编辑器预览同一口径（此前预览放行、前台丢弃）
		{"br 后带空格", "第一行<br >第二行", "<p>第一行<br >第二行</p>"},
		{"mark 后带空格", "<mark  >重点</mark>", "<p><mark  >重点</mark></p>"},
		{"kbd", "按 <kbd>Ctrl</kbd> + <kbd>C</kbd>", "<p>按 <kbd>Ctrl</kbd> + <kbd>C</kbd></p>"},
		{"details 块", "<details>\n<summary>展开</summary>\n\n- 列表项\n\n</details>\n",
			"<details>\n<summary>展开</summary>\n<ul>\n<li>列表项</li>\n</ul>\n</details>"},
		{"带属性的标签不放行", `x<br class="a">y`, "<p>x<!-- raw HTML omitted -->y</p>"},
		{"带事件属性的标签不放行", `行内 <img src="x" onerror="alert(1)"> 结尾`, "<p>行内 <!-- raw HTML omitted --> 结尾</p>"},
		{"script 不放行", "<script>alert(1)</script>\n", "<!-- raw HTML omitted -->"},
		{"iframe 不放行", "<iframe src=\"https://x.example\"></iframe>\n", "<!-- raw HTML omitted -->"},
		{"details 里夹带脚本不放行", "<details>\n<script>alert(1)</script>\n</details>\n", "<!-- raw HTML omitted -->"},
		{"未闭合的尖括号不放行", "<details>\n<script\n</details>\n", "<!-- raw HTML omitted -->"},
		{"注释不放行", "<!-- 隐藏 -->\n", "<!-- raw HTML omitted -->"},
		{"大小写不敏感的 KBD", "<kbd>x</kbd>", "<p><kbd>x</kbd></p>"},
	}
	for _, tc := range cases {
		if got := trimNL(ToHTML([]byte(tc.in))); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// 放行的标签不计入字数与摘要。
func TestRawHTMLNotCountedAsText(t *testing.T) {
	if CountWords([]byte("a<br>b")) != CountWords([]byte("a b")) {
		t.Errorf("CountWords(含 <br>) = %d, want 与不含一致 = %d", CountWords([]byte("a<br>b")), CountWords([]byte("a b")))
	}
	if got := Excerpt([]byte("按 <kbd>Ctrl</kbd> 键"), 50); strings.Contains(got, "kbd") {
		t.Errorf("Excerpt = %q, want 不含标签", got)
	}
}

// 放行的标签要成对，不成对的按白名单外的标签处理。
func TestRawHTMLPairing(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// 此前未闭合的 <details> 原样输出，其后的正文整个被收进默认折叠的块里
		{"漏写闭合的 details 不吞掉后面的正文", "<details>\n<summary>标题</summary>\n\n正文段落\n",
			"\n<summary>标题</summary>\n<p>正文段落</p>"},
		{"漏写闭合的 details 只输出其中的文字", "<details>\n标题\n\n正文段落\n",
			"\n标题\n<p>正文段落</p>"},
		{"孤立的闭合标签不放行", "文字</kbd>结尾", "<p>文字<!-- raw HTML omitted -->结尾</p>"},
		{"未闭合的行内标签不放行", "按 <kbd>Ctrl 继续", "<p>按 <!-- raw HTML omitted -->Ctrl 继续</p>"},
		{"自闭合写法的非空元素按开始标签处理", "按 <kbd/> 继续", "<p>按 <!-- raw HTML omitted --> 继续</p>"},
		{"嵌套写错时能配对的照常放行", "<details>\n<summary>x\n</details>\n</summary>\n",
			"\n<summary>x\n\n</summary>"},
		{"配对跨越块与行内", "文字 <summary>展开</summary> 结尾", "<p>文字 <summary>展开</summary> 结尾</p>"},
		{"跨段落配对的行内标签照常放行", "前 <mark>a\n\nb</mark> 后", "<p>前 <mark>a</p>\n<p>b</mark> 后</p>"},
	}
	for _, tc := range cases {
		if got := trimNL(ToHTML([]byte(tc.in))); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// 编辑器预览与前台各写了一份白名单正则，曾经分叉（预览放行 <br >，前台丢弃）。
// 这里读预览侧的源码，钉住两边是同一个正则。
func TestRawTagAllowedInSyncWithEditor(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/utils/editorMarkdown.ts")
	if err != nil {
		t.Fatalf("读取 editorMarkdown.ts 失败: %v", err)
	}
	m := regexp.MustCompile(`RAW_TAG_ALLOWED\s*=\s*/(.+)/i;`).FindSubmatch(src)
	if m == nil {
		t.Fatal("editorMarkdown.ts 里找不到 RAW_TAG_ALLOWED 正则")
	}
	// JS 正则里的 \/ 就是 /；Go 用 (?i:...) 表示大小写不敏感
	tsPattern := strings.ReplaceAll(string(m[1]), `\/`, `/`)
	goPattern := strings.ReplaceAll(rawTagAllowedPattern, "(?i:", "(")
	if tsPattern != goPattern {
		t.Errorf("原始 HTML 白名单正则前后台不一致:\n editor: %s\n pkg/md: %s", tsPattern, goPattern)
	}
}

func TestAllTagsAllowed(t *testing.T) {
	yes := []string{
		"<br>",
		"<br >",
		"<kbd>x</kbd>",
		"<details>\n<summary>t</summary>\n</details>",
	}
	no := []string{
		"",
		"纯文字",
		"<br",          // 没有闭合的 >
		"<br class=x>", // 带属性
		"<script",      // 未写完的标签，浏览器会把它补全成 script 起始标签
		"<ſub>",        // 大小写不敏感按 Unicode 折叠，长 s 会被当成 s；带非 ASCII 字符的不算
		"a < b",        // 白名单标签之外还有裸露的 <
		"<details>\n纯文字 a < b\n</details>",
		"<details>\n<script\n</details>",
	}
	for _, s := range yes {
		if !allTagsAllowed([]byte(s)) {
			t.Errorf("allTagsAllowed(%q) = false, want true", s)
		}
	}
	for _, s := range no {
		if allTagsAllowed([]byte(s)) {
			t.Errorf("allTagsAllowed(%q) = true, want false", s)
		}
	}
}
