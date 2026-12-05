package md

import (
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

func TestAllTagsAllowed(t *testing.T) {
	yes := []string{
		"<br>",
		"<kbd>x</kbd>",
		"<details>\n<summary>t</summary>\n</details>",
	}
	no := []string{
		"",
		"纯文字",
		"<br",          // 没有闭合的 >
		"<br class=x>", // 带属性
		"<script",      // 未写完的标签，浏览器会把它补全成 script 起始标签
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
