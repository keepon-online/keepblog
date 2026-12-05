package md

import (
	"os"
	"strings"
	"testing"
)

// 前台的按需加载脚本里写死了库地址，必须与这里的常量一致：
// 文章页的预加载提示和脚本动态加载的才是同一个文件。
func TestVendorAssetURLsInSync(t *testing.T) {
	src, err := os.ReadFile("../../static/js/post-enhance.js")
	if err != nil {
		t.Fatalf("读取 post-enhance.js 失败: %v", err)
	}
	for _, url := range []string{KaTeXJSURL, KaTeXCSSURL, MermaidJSURL} {
		if !strings.Contains(string(src), "'"+url+"'") {
			t.Errorf("post-enhance.js 未引用 %s，与 assets.go 不一致", url)
		}
	}
}

// 自托管资源随仓库提供，版本号改了而文件没跟上时这里会先失败。
func TestVendorAssetsPresent(t *testing.T) {
	for _, path := range []string{
		"../../static/plugins/katex/" + KaTeXVersion + "/katex.min.js",
		"../../static/plugins/katex/" + KaTeXVersion + "/katex.min.css",
		"../../static/plugins/katex/" + KaTeXVersion + "/fonts/KaTeX_Main-Regular.woff2",
		"../../static/plugins/mermaid/" + MermaidVersion + "/mermaid.min.js",
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("缺少自托管资源 %s: %v", path, err)
			continue
		}
		if info.Size() == 0 {
			t.Errorf("自托管资源为空文件: %s", path)
		}
	}
}

// 预加载地址只在正文用到对应语法时才给出。
func TestPreloadScripts(t *testing.T) {
	if got := (&Result{}).PreloadScripts(); len(got) != 0 {
		t.Errorf("空正文 PreloadScripts = %v, want 空", got)
	}
	if got := Render([]byte("$$\nx\n$$\n")).PreloadScripts(); len(got) != 1 || got[0] != KaTeXJSURL {
		t.Errorf("公式正文 PreloadScripts = %v, want [%s]", got, KaTeXJSURL)
	}
	if got := Render([]byte("```mermaid\nflowchart TD\n```\n")).PreloadScripts(); len(got) != 1 || got[0] != MermaidJSURL {
		t.Errorf("图表正文 PreloadScripts = %v, want [%s]", got, MermaidJSURL)
	}
	if got := Render([]byte("$x$\n\n```mermaid\nflowchart TD\n```\n")).PreloadScripts(); len(got) != 2 {
		t.Errorf("公式 + 图表 PreloadScripts = %v, want 两条", got)
	}
}
