package md

import (
	"strings"
	"testing"
)

// paritySample 把前后台对齐的全部语法放进同一篇，钉住各扩展放在一处时的表现。
// 单个扩展各有细粒度用例，这里防的是它们互相干扰（比如公式落在提示块里、
// 上下标落在表格里、白名单标签落在原始 HTML 块旁边）。
const paritySample = "# 对齐验收\n\n" +
	"化学式 H~2~O，幂 x^2^，~~删除线~~，范围 2~3 秒。\n\n" +
	"行内公式 $E=mc^2$。\n\n" +
	"$$\n\\int_0^1 x^2 dx\n$$\n\n" +
	"```mermaid\nflowchart TD\n  A --> B\n```\n\n" +
	"> [!TIP]\n> 块里有 **加粗** 和 $x_i$\n\n" +
	"| 列一 | 列二 |\n" +
	"| --- | --- |\n" +
	"| a<br>b | <kbd>Ctrl</kbd> |\n\n" +
	"<details>\n<summary>详情</summary>\n\n- 展开后的列表项\n\n</details>\n\n" +
	"<script>alert(1)</script>\n"

func TestParitySample(t *testing.T) {
	r := Render([]byte(paritySample))
	html := r.HTML

	contained := []string{
		"<sub>2</sub>",               // 下标
		"<sup>2</sup>",               // 上标
		"<del>删除线</del>",             // 删除线不受上下标影响
		"范围 2~3 秒",                   // 范围写法保持原样
		`data-tex="E=mc^2"`,          // 行内公式
		`data-tex="\int_0^1 x^2 dx"`, // 块级公式
		`class="language-mermaid"`,
		`class="markdown-alert markdown-alert-tip"`,
		`<p class="markdown-alert-title">提示</p>`,
		"<strong>加粗</strong>", // 提示块里的行内格式照常解析
		`data-tex="x_i"`,      // 提示块里的公式照常解析
		"<td>a<br>b</td>",     // 表格里的白名单标签
		"<td><kbd>Ctrl</kbd></td>",
		"<summary>详情</summary>",
		"<li>展开后的列表项</li>",          // details 块后的空行让中间内容按 Markdown 解析
		"<!-- raw HTML omitted -->", // script 仍然丢弃
	}
	for _, want := range contained {
		if !strings.Contains(html, want) {
			t.Errorf("输出缺少 %q\n%s", want, html)
		}
	}

	forbidden := []string{"alert(1)", "[!TIP]", "<script", "raw HTML omitted -->\n<p>提示"}
	for _, bad := range forbidden {
		if strings.Contains(html, bad) {
			t.Errorf("输出不应包含 %q", bad)
		}
	}

	if !r.HasMath || !r.HasMermaid {
		t.Errorf("HasMath, HasMermaid = %v, %v; want true, true", r.HasMath, r.HasMermaid)
	}
	if len(r.PreloadScripts()) != 2 {
		t.Errorf("PreloadScripts = %v, want 两条", r.PreloadScripts())
	}
	if !strings.Contains(r.TOC, "<ol") {
		t.Errorf("TOC 缺失: %q", r.TOC)
	}
	if r.Stats == nil || r.Stats.Words == 0 {
		t.Error("Stats 不应为空")
	}
	// 公式、放行标签与提示块标题都不计入字数
	excerpt := Excerpt([]byte(paritySample), 400)
	for _, bad := range []string{"int_0", "x_i", "kbd", "alert", "[!", "提示"} {
		if strings.Contains(excerpt, bad) {
			t.Errorf("摘要不应包含 %q: %q", bad, excerpt)
		}
	}
}
