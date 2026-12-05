package md

import (
	"strings"
	"testing"
)

// alertBlock 拼出提示块的期望输出。
func alertBlock(kind, title, body string) string {
	return `<blockquote class="markdown-alert markdown-alert-` + kind + `"><p class="markdown-alert-title">` + title + "</p>\n" + body + "</blockquote>\n"
}

// 提示块语法与 GitHub 一致：标记独占引用块首行，类型大小写不敏感。
func TestGitHubAlerts(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"TIP", "> [!TIP]\n> 这是一个提示\n", alertBlock("tip", "提示", "<p>这是一个提示</p>\n")},
		{"WARNING", "> [!WARNING]\n> 注意并发\n", alertBlock("warning", "警告", "<p>注意并发</p>\n")},
		{"IMPORTANT", "> [!IMPORTANT]\n> x\n", alertBlock("important", "重要", "<p>x</p>\n")},
		{"CAUTION", "> [!CAUTION]\n> y\n", alertBlock("caution", "注意", "<p>y</p>\n")},
		{"NOTE 与大小写不敏感", "> [!note]\n> 备注\n", alertBlock("note", "备注", "<p>备注</p>\n")},
		{"只有标记没有正文", "> [!TIP]\n", alertBlock("tip", "提示", "")},
		{"标记后跟正文的不算提示块", "> [!TIP] 同一行\n", "<blockquote>\n<p>[!TIP] 同一行</p>\n</blockquote>\n"},
		{"未知类型保持普通引用", "> [!HELLO]\n> x\n", "<blockquote>\n<p>[!HELLO]<br>\nx</p>\n</blockquote>\n"},
		{"标记不在首行", "> 前言\n>\n> [!TIP]\n> x\n", "<blockquote>\n<p>前言</p>\n<p>[!TIP]<br>\nx</p>\n</blockquote>\n"},
		{"标记前有空白仍然有效", ">   [!TIP]\n> x\n", alertBlock("tip", "提示", "<p>x</p>\n")},
		{"多行正文与行内格式", "> [!NOTE]\n> 第一行 **加粗**\n> 第二行\n",
			alertBlock("note", "备注", "<p>第一行 <strong>加粗</strong><br>\n第二行</p>\n")},
	}
	for _, tc := range cases {
		if got := ToHTML([]byte(tc.in)); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// 提示块标题与标记不计入字数与摘要，正文照常计入。
func TestAlertTextCounted(t *testing.T) {
	src := []byte("> [!TIP]\n> 正文内容\n")
	if CountWords(src) != CountWords([]byte("正文内容")) {
		t.Errorf("CountWords = %d, want 与正文一致 = %d", CountWords(src), CountWords([]byte("正文内容")))
	}
	if got := Excerpt(src, 50); got != "正文内容" {
		t.Errorf("Excerpt = %q, want 只含正文", got)
	}
	if excerpt := Excerpt([]byte("> 普通引用\n> 内容\n"), 50); !strings.Contains(excerpt, "普通引用") {
		t.Errorf("普通引用的 Excerpt = %q, want 含引用文字", excerpt)
	}
}
