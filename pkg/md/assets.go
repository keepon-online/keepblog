package md

// 前台按需加载的第三方库。版本必须与编辑器预览所用的一致——md-editor-v3 默认从
// CDN 加载的就是这两个版本，预览与文章页才是同一个渲染器、同一套输出。
// 这里自托管而不走 CDN：国内访问 jsDelivr 不稳定。资源在 static/plugins 下随二进制
// 嵌入，路径带版本号以配合静态资源的一年强缓存。
const (
	KaTeXVersion   = "0.16.33"
	MermaidVersion = "11.12.3"

	KaTeXJSURL   = "/plugins/katex/" + KaTeXVersion + "/katex.min.js"
	KaTeXCSSURL  = "/plugins/katex/" + KaTeXVersion + "/katex.min.css"
	MermaidJSURL = "/plugins/mermaid/" + MermaidVersion + "/mermaid.min.js"
)

// PreloadScripts 返回正文需要的库脚本地址，供文章页在 head 里写 <link rel="preload">：
// 浏览器不必等到页脚的按需加载脚本执行时才开始下载。
func (r *Result) PreloadScripts() []string {
	var urls []string
	if r.HasMath {
		urls = append(urls, KaTeXJSURL)
	}
	if r.HasMermaid {
		urls = append(urls, MermaidJSURL)
	}
	return urls
}
