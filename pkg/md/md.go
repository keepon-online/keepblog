package md

import (
	"bytes"
	stdhtml "html"
	"strings"
	"sync"

	formathtml "github.com/alecthomas/chroma/formatters/html"
	"github.com/gookit/slog"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.abhg.dev/goldmark/toc"
)

// 高亮样式，集中一处便于统一调整。
const highlightStyle = "monokai"

var (
	// markdown 负责解析 Markdown 与渲染正文 HTML：带 GFM、代码高亮、自动标题 ID。
	// 正文不再内嵌目录，侧边栏目录由 Render 通过 toc.Inspect 单独产出。
	// goldmark.Markdown 本身是 goroutine 安全的，构造一次后即可并发复用。
	markdown goldmark.Markdown
	once     sync.Once
)

// linkAndImageEnhancer 为正文图片补 loading="lazy" decoding="async"，
// 为外部链接补 target="_blank" rel="noopener noreferrer"，避免跳转打断阅读并提升安全性。
// 正文图绝大多数在首屏之外，懒加载可减少初始请求、改善 LCP；
// 若首图恰在首屏，浏览器对首屏内的 lazy 图仍会立即加载，无副作用。
type linkAndImageEnhancer struct{}

func (linkAndImageEnhancer) Transform(node *gast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	_ = gast.Walk(node, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		// Walk 对每个节点进出各回调一次，只在进入时处理避免重复设置。
		if entering {
			switch x := n.(type) {
			case *gast.Image:
				// 危险地址（含实体编码绕过）置空，渲染为 src=""
				if isDangerousDestination(x.Destination) {
					x.Destination = nil
				}
				x.SetAttributeString("loading", []byte("lazy"))
				x.SetAttributeString("decoding", []byte("async"))
			case *gast.Link:
				if isDangerousDestination(x.Destination) {
					x.Destination = nil
				} else if isExternalURL(string(x.Destination)) {
					x.SetAttributeString("target", []byte("_blank"))
					x.SetAttributeString("rel", []byte("noopener noreferrer"))
				}
			case *gast.AutoLink:
				if isExternalURL(string(x.URL(source))) {
					x.SetAttributeString("target", []byte("_blank"))
					x.SetAttributeString("rel", []byte("noopener noreferrer"))
				}
			}
		}
		return gast.WalkContinue, nil
	})
}

// isExternalURL 判断链接是否为外部链接（http://、https://、// 开头）。
func isExternalURL(raw string) bool {
	return strings.HasPrefix(raw, "http://") ||
		strings.HasPrefix(raw, "https://") ||
		strings.HasPrefix(raw, "//")
}

// isDangerousDestination 判断链接/图片来源是否为危险地址（javascript:/vbscript:/file:/data:）。
// goldmark 自带的检查只看原始字符串前缀，而 `javascript&colon;alert(1)` 这类
// HTML 实体编码会在写出 URL 属性时被解码还原成可执行 scheme，从而绕过检查；
// 这里按浏览器解析口径先解码实体、去掉空白与控制字符，再做前缀判断。
func isDangerousDestination(dest []byte) bool {
	if len(dest) == 0 {
		return false
	}
	decoded := stdhtml.UnescapeString(string(dest))
	decoded = strings.Map(func(r rune) rune {
		if r <= 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, decoded)
	return html.IsDangerousURL([]byte(decoded))
}

// initEngines 懒初始化 goldmark 实例。
func initEngines() {
	once.Do(func() {
		markdown = goldmark.New(
			goldmark.WithParserOptions(
				parser.WithAutoHeadingID(),
				parser.WithAttribute(),
				parser.WithHeadingAttribute(),
				// 上下标的行内解析器要排在 GFM 删除线（优先级 500）之前，
				// 否则单个 ~ 会先被删除线规则吃掉
				parser.WithInlineParsers(
					util.Prioritized(&scriptParser{
						marker:      '~',
						processor:   subScriptProcessor,
						strictOpen:  subOpenAllowed,
						strictClose: subCloseAllowed,
					}, 400),
					util.Prioritized(&scriptParser{
						marker:    '^',
						processor: &scriptDelimiterProcessor{marker: '^', tag: "sup"},
					}, 400),
					// 公式排在代码跨度（100）之后：反引号里的 $ 不当定界符
					util.Prioritized(&mathInlineParser{}, 150),
				),
				// 块级公式排在段落（1000）之前
				parser.WithBlockParsers(
					util.Prioritized(&mathBlockParser{}, 650),
				),
				parser.WithASTTransformers(
					util.Prioritized(linkAndImageEnhancer{}, 100),
					util.Prioritized(alertEnhancer{}, 200),
					util.Prioritized(rawHTMLAllowEnhancer{}, 300),
				),
			),
			goldmark.WithRendererOptions(
				html.WithHardWraps(),
				renderer.WithNodeRenderers(
					util.Prioritized(&scriptRenderer{}, 500),
					util.Prioritized(&mathRenderer{}, 500),
					util.Prioritized(&alertRenderer{}, 500),
					util.Prioritized(&rawHTMLRenderer{}, 500),
				),
			),
			goldmark.WithExtensions(
				extension.GFM,
				extension.Table,
				extension.Linkify,
				highlighting.NewHighlighting(
					highlighting.WithStyle(highlightStyle),
					highlighting.WithFormatOptions(
						formathtml.LinkableLineNumbers(true, ""),
						formathtml.WithLineNumbers(true),
					),
				),
			),
		)
	})
}

// Result 是一次 Markdown 解析产出的集合，避免对同一份内容多次解析。
type Result struct {
	HTML  string // 渲染后的正文 HTML
	TOC   string // 侧边栏目录（<ol>...</ol>），无标题时为空
	Stats *Info  // 字数/阅读时长统计，content 为空时为 nil

	// HasMath / HasMermaid 标出正文用到了需要前台脚本的语法，文章页据此按需
	// 加载 KaTeX、mermaid.js；用不到的文章不多下载这些资源。
	HasMath    bool
	HasMermaid bool
}

// contentFlags 扫描解析树，标出需要前台按需加载脚本的语法。
func contentFlags(doc gast.Node, source []byte) (hasMath, hasMermaid bool) {
	_ = gast.Walk(doc, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *mathInlineNode, *mathBlockNode:
			hasMath = true
		case *gast.FencedCodeBlock:
			if lang := x.Language(source); len(lang) > 0 && bytes.EqualFold(lang, []byte("mermaid")) {
				hasMermaid = true
			}
		}
		return gast.WalkContinue, nil
	})
	return hasMath, hasMermaid
}

// Render 一次解析 content，同时产出正文 HTML、侧边栏目录和字数统计。
// 适用于文章页这类同时需要三者的场景。content 为空时返回零值 Result。
func Render(content []byte) *Result {
	r := &Result{}
	if len(content) == 0 {
		return r
	}
	initEngines()

	// 正文 HTML。
	var buf bytes.Buffer
	if err := markdown.Convert(content, &buf); err != nil {
		slog.Errorf("md to html fail: %s", err.Error())
		return r
	}
	r.HTML = buf.String()

	// 目录与统计共享同一次解析。
	doc := markdown.Parser().Parse(text.NewReader(content))
	r.Stats = NewStats(doc, content)
	r.HasMath, r.HasMermaid = contentFlags(doc, content)

	if tree, err := toc.Inspect(doc, content); err != nil {
		slog.Errorf("md toc inspect fail: %s", err.Error())
	} else if treeList := toc.RenderList(tree); treeList != nil {
		var bufToc bytes.Buffer
		if err := markdown.Renderer().Render(&bufToc, content, treeList); err != nil {
			slog.Errorf("md toc render fail: %s", err.Error())
		} else {
			// 侧边栏模板（card-toc.html）使用 <ol>，与 goldmark 默认的 <ul> 对齐。
			r.TOC = strings.ReplaceAll(bufToc.String(), "ul", "ol")
		}
	}
	return r
}

// CountWords 统计 Markdown 正文的字数：只解析 AST 不渲染 HTML，
// 适用于入库时计算 word_count。口径与 Info.NoSpaces 一致——仅统计
// 字母与数字（CJK 文字逐字计数，空白与标点不计入）。
func CountWords(content []byte) int {
	if len(content) == 0 {
		return 0
	}
	initEngines()
	doc := markdown.Parser().Parse(text.NewReader(content))
	return NewStats(doc, content).NoSpaces
}

// Excerpt 从 Markdown 提取纯文本摘要：跳过代码块与行内代码，
// 收集正文文本后按 rune 截取 limit 字（中文按字数截断）。
// 用作文章 summary 为空时的 meta description / RSS description 兜底。
func Excerpt(content []byte, limit int) string {
	if len(content) == 0 || limit <= 0 {
		return ""
	}
	initEngines()
	doc := markdown.Parser().Parse(text.NewReader(content))

	var sb strings.Builder
	_ = gast.Walk(doc, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		switch n.Kind() {
		case gast.KindCodeBlock, gast.KindFencedCodeBlock, gast.KindCodeSpan:
			return gast.WalkSkipChildren, nil
		case gast.KindText, gast.KindString:
			sb.Write(n.Text(content))
		}
		return gast.WalkContinue, nil
	})

	runes := []rune(strings.TrimSpace(sb.String()))
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes)
}

// ToHTML 仅渲染正文 HTML，不计算目录与统计。适用于只需正文的页面（如关于页）。
func ToHTML(content []byte) string {
	if len(content) == 0 {
		return ""
	}
	initEngines()
	var buf bytes.Buffer
	if err := markdown.Convert(content, &buf); err != nil {
		slog.Errorf("md to html fail: %s", err.Error())
		return ""
	}
	return buf.String()
}

// Goldmark2html 渲染正文 HTML。
//
// Deprecated: 改用 ToHTML（仅 HTML）或 Render（HTML+TOC+Stats）。
func Goldmark2html(content []byte) []byte {
	return []byte(ToHTML(content))
}

// Goldmark2htmlToc 渲染侧边栏目录（<ol>）。
//
// Deprecated: 改用 Render，可一次解析同时拿到 HTML/TOC/Stats。
func Goldmark2htmlToc(content []byte) string {
	if len(content) == 0 {
		return ""
	}
	return Render(content).TOC
}

// Goldmarkstats 返回字数/阅读时长统计。
//
// Deprecated: 改用 Render，可一次解析同时拿到 HTML/TOC/Stats。
func Goldmarkstats(content []byte) *Info {
	if len(content) == 0 {
		return nil
	}
	return Render(content).Stats
}
