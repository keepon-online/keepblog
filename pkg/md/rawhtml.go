package md

import (
	"bytes"
	"regexp"

	"github.com/yuin/goldmark/ast"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// 原始 HTML 白名单。
//
// Markdown 里内嵌的 HTML 默认整段丢弃（不开 goldmark 的 unsafe），方向是对的；
// 但 <br>、<kbd>、<details> 这类纯排版标签对技术文章很实用。这里只放行不带任何
// 属性的少数标签，其余维持丢弃——没有属性就没有事件处理器与外部资源，攻击面很小。
// 白名单之外只要出现一个未闭合的 "<"（例如没有 ">" 的 <script）也整体丢弃，
// 防止浏览器把残缺的标签补全成可执行内容。
// 编辑器预览应用同一份白名单（utils/editorMarkdown.ts），两边保持一致。

var rawTagAllowed = regexp.MustCompile(`^<\s*/?\s*(?i:br|kbd|sub|sup|mark|details|summary)(?:\s*/\s*)?>$`)

var kindRawHTMLInline = ast.NewNodeKind("RawHTMLInline")
var kindRawHTMLBlock = ast.NewNodeKind("RawHTMLBlock")

// rawHTMLInlineNode 白名单内的单个标签（如 <br>），按原文输出。
// 不复用 ast.String：字数统计与摘要会把 String 当正文文字处理。
type rawHTMLInlineNode struct {
	ast.BaseInline
	text []byte
}

func (n *rawHTMLInlineNode) Inline() {}

func (n *rawHTMLInlineNode) Kind() ast.NodeKind {
	return kindRawHTMLInline
}

func (n *rawHTMLInlineNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// rawHTMLBlockNode 全部标签都在白名单内的 HTML 块（如 <details>/<summary>）。
type rawHTMLBlockNode struct {
	ast.BaseBlock
	text []byte
}

func (n *rawHTMLBlockNode) Kind() ast.NodeKind {
	return kindRawHTMLBlock
}

// IsRaw 声明本节点不含行内内容，内容按原文输出。
func (n *rawHTMLBlockNode) IsRaw() bool {
	return true
}

func (n *rawHTMLBlockNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type rawHTMLAllowEnhancer struct{}

func (rawHTMLAllowEnhancer) Transform(node *gast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	type replacement struct {
		old ast.Node
		new ast.Node
	}
	var reps []replacement

	_ = gast.Walk(node, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *gast.RawHTML:
			raw := x.Text(source)
			if rawTagAllowed.Match(raw) {
				reps = append(reps, replacement{n, &rawHTMLInlineNode{text: append([]byte(nil), raw...)}})
			}
		case *gast.HTMLBlock:
			raw := x.Lines().Value(source)
			if x.HasClosure() {
				raw = append(raw, x.ClosureLine.Value(source)...)
			}
			if allTagsAllowed(raw) {
				reps = append(reps, replacement{n, &rawHTMLBlockNode{text: append([]byte(nil), raw...)}})
			}
		}
		return gast.WalkContinue, nil
	})

	// 遍历过程中改树会让 Walk 走丢，收集完再统一替换
	for _, r := range reps {
		parent := r.old.Parent()
		parent.ReplaceChild(parent, r.old, r.new)
	}
}

// allTagsAllowed 报告 raw 里每一个 "<" 开头的片段是否都是白名单内的完整标签。
func allTagsAllowed(raw []byte) bool {
	sawTag := false
	for len(raw) > 0 {
		start := bytes.IndexByte(raw, '<')
		if start < 0 {
			return sawTag
		}
		end := bytes.IndexByte(raw[start:], '>')
		if end < 0 {
			return false
		}
		if !rawTagAllowed.Match(raw[start : start+end+1]) {
			return false
		}
		sawTag = true
		raw = raw[start+end+1:]
	}
	return sawTag
}

type rawHTMLRenderer struct{}

func (r *rawHTMLRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindRawHTMLInline, r.renderInline)
	reg.Register(kindRawHTMLBlock, r.renderBlock)
}

func (r *rawHTMLRenderer) renderInline(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.Write(node.(*rawHTMLInlineNode).text)
	}
	return ast.WalkContinue, nil
}

func (r *rawHTMLRenderer) renderBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		text := node.(*rawHTMLBlockNode).text
		_, _ = w.Write(text)
		if len(text) > 0 && text[len(text)-1] != '\n' {
			_ = w.WriteByte('\n')
		}
	}
	return ast.WalkContinue, nil
}
