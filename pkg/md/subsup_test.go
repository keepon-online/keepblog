package md

import (
	"strings"
	"testing"
)

// 上下标与编辑器预览（markdown-it-sub / markdown-it-sup）保持同一套语法。
func TestSubscriptSuperscript(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"单波浪线下标", "H~2~O", "<p>H<sub>2</sub>O</p>"},
		{"脱字符上标", "x^2^", "<p>x<sup>2</sup></p>"},
		{"双波浪线仍是删除线", "~~删除~~", "<p><del>删除</del></p>"},
		{"同一行混用", "H~2~O 与 x^2^ 和 ~~del~~", "<p>H<sub>2</sub>O 与 x<sup>2</sup> 和 <del>del</del></p>"},
		{"没有闭合标记保持原样", "100~200 和 300", "<p>100~200 和 300</p>"},
		{"范围写法：内容含空白不算下标", "5~10 分钟，20~30 个", "<p>5~10 分钟，20~30 个</p>"},
		{"范围写法：闭合符后紧跟数字不算下标", "耗时2~3秒，间隔10~20毫秒", "<p>耗时2~3秒，间隔10~20毫秒</p>"},
		{"范围写法不影响同一行的真下标", "H~2~O，耗时2~3秒，间隔10~20毫秒", "<p>H<sub>2</sub>O，耗时2~3秒，间隔10~20毫秒</p>"},
		{"同一行多处下标都能配对", "H~2~O 与 x~i~", "<p>H<sub>2</sub>O 与 x<sub>i</sub></p>"},
		{"转义波浪线保持原样", `5\~10 分钟`, "<p>5~10 分钟</p>"},
		{"标记后跟空白不是下标", "a ~ b ~ c", "<p>a ~ b ~ c</p>"},
		{"下标内可嵌套强调", "~*x*~", "<p><sub><em>x</em></sub></p>"},
	}
	for _, tc := range cases {
		if got := strings.TrimSuffix(ToHTML([]byte(tc.in)), "\n"); got != tc.want {
			t.Errorf("%s: ToHTML = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// 上下标里的文字照常计入字数与摘要，与不带标记时一致。
func TestScriptTextCounted(t *testing.T) {
	marked := []byte("化学式 H~2~O 与面积 x^2^")
	plain := []byte("化学式 H2O 与面积 x2")
	if CountWords(marked) != CountWords(plain) {
		t.Errorf("CountWords(带上下标) = %d, want 与纯文本一致 = %d", CountWords(marked), CountWords(plain))
	}
	if excerpt := Excerpt(marked, 50); !strings.Contains(excerpt, "H2O") || !strings.Contains(excerpt, "x2") {
		t.Errorf("Excerpt = %q, want 含上下标里的文字", excerpt)
	}
}
