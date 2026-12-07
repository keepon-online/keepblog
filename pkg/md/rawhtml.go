package md

import (
	"bytes"
	"regexp"
	"strings"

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
//
// 放行的标签还要求成对：br 是空元素，单独成立；其余标签的开始与闭合要在全文范围内
// 配对且正确嵌套。不成对的不放行——否则一个漏写闭合的 <details> 会把其后的正文
// 整个收进默认折叠的块里，读者看不到。
// 编辑器预览应用同一份规则（utils/editorMarkdown.ts），两边保持一致，正则写法由
// TestRawTagAllowedInSyncWithEditor 钉住。

// rawTagAllowedPattern 是白名单标签的完整写法，与 editorMarkdown.ts 的
// RAW_TAG_ALLOWED 是同一个正则。子匹配 1 为闭合标签的 "/"。
const rawTagAllowedPattern = `^<\s*(/?)\s*(?i:br|kbd|sub|sup|mark|details|summary)\s*(?:/\s*)?>$`

var rawTagAllowed = regexp.MustCompile(rawTagAllowedPattern)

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
	var cands []rawHTMLCandidate

	_ = gast.Walk(node, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		switch x := n.(type) {
		case *gast.RawHTML:
			if tags := allowedTags(x.Text(source)); tags != nil {
				cands = append(cands, rawHTMLCandidate{node: n, text: bytes.Clone(x.Text(source)), tags: tags})
			}
		case *gast.HTMLBlock:
			raw := x.Lines().Value(source)
			if x.HasClosure() {
				raw = append(raw, x.ClosureLine.Value(source)...)
			}
			if tags := allowedTags(raw); tags != nil {
				cands = append(cands, rawHTMLCandidate{node: n, text: raw, tags: tags})
			}
		}
		return gast.WalkContinue, nil
	})

	markUnbalanced(cands)

	// 遍历过程中改树会让 Walk 走丢，收集完再统一替换。
	// 不成对的标签按白名单外的标签处理：行内的整个不输出，HTML 块只去掉它、其余照常输出
	for _, c := range cands {
		switch c.node.(type) {
		case *gast.RawHTML:
			if c.tags[0].keep {
				replaceNode(c.node, &rawHTMLInlineNode{text: c.text})
			}
		case *gast.HTMLBlock:
			if text := withoutUnbalanced(c); len(bytes.TrimSpace(text)) > 0 {
				replaceNode(c.node, &rawHTMLBlockNode{text: text})
			}
		}
	}
}

// rawHTMLCandidate 通过白名单的节点：行内是单个标签，HTML 块是其中全部的标签。
// Walk 是先序深度优先，收集顺序即标签在全文中的出现顺序。
type rawHTMLCandidate struct {
	node ast.Node
	text []byte
	tags []htmlTag
}

// htmlTag 白名单内的一个标签在所在节点文本中的位置与种类。
type htmlTag struct {
	start, end int    // 在所属节点文本中的起止，含两端
	name       string // 小写标签名
	closing    bool   // 是否闭合标签
	keep       bool   // 成对检查后是否放行
}

// allTagsAllowed 报告 raw 里每一个 "<" 开头的片段是否都是白名单内的完整标签
// （且至少有一个）。
func allTagsAllowed(raw []byte) bool {
	return len(allowedTags(raw)) > 0
}

// allowedTags 按出现顺序返回 raw 里各个标签；没有标签，或有任何一个不是白名单内的
// 完整标签时返回 nil。
func allowedTags(raw []byte) []htmlTag {
	var tags []htmlTag
	for offset := 0; offset < len(raw); {
		rest := raw[offset:]
		start := bytes.IndexByte(rest, '<')
		if start < 0 {
			break
		}
		end := bytes.IndexByte(rest[start:], '>')
		if end < 0 {
			return nil
		}
		// 大小写不敏感按 Unicode 折叠匹配，ſ 会被当成 s：带非 ASCII 字符的不是白名单标签。
		// 预览侧同样拒掉（editorMarkdown.ts 的 OUTSIDE_GO_SYNTAX_RE）
		tag := rest[start : start+end+1]
		if !isASCII(tag) {
			return nil
		}
		m := rawTagAllowed.FindSubmatch(tag)
		if m == nil {
			return nil
		}
		// 去掉两端尖括号后的标签体，如 "/kbd"、"br /"
		body := rest[start+1 : start+end]
		tags = append(tags, htmlTag{
			start:   offset + start,
			end:     offset + start + end + 1,
			name:    strings.ToLower(string(bytes.Trim(body, " \t\r\n/"))),
			closing: len(m[1]) > 0,
		})
		offset += start + end + 1
	}
	return tags
}

// isASCII 报告 b 是否只含 ASCII 字符。
func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// markUnbalanced 给各候选节点里的标签标注是否放行：br 单独成立；其余标签的开始
// 压栈，闭合标签要与栈顶同名才放行并出栈；全文结束后还留在栈里的开始标签不放行。
func markUnbalanced(cands []rawHTMLCandidate) {
	type openTag struct{ cand, idx int }
	var stack []openTag
	for ci := range cands {
		for ti := range cands[ci].tags {
			tag := &cands[ci].tags[ti]
			switch {
			case tag.name == "br":
				tag.keep = true
			case !tag.closing:
				tag.keep = true
				stack = append(stack, openTag{cand: ci, idx: ti})
			default:
				if len(stack) == 0 {
					break
				}
				top := stack[len(stack)-1]
				tag.keep = cands[top.cand].tags[top.idx].name == tag.name
				if tag.keep {
					stack = stack[:len(stack)-1]
				}
			}
		}
	}
	for _, open := range stack {
		cands[open.cand].tags[open.idx].keep = false
	}
}

// withoutUnbalanced 返回 HTML 块去掉不放行的标签后的内容，其余文字原样保留。
func withoutUnbalanced(c rawHTMLCandidate) []byte {
	out := make([]byte, 0, len(c.text))
	last := 0
	for _, tag := range c.tags {
		out = append(out, c.text[last:tag.start]...)
		if tag.keep {
			out = append(out, c.text[tag.start:tag.end]...)
		}
		last = tag.end
	}
	return append(out, c.text[last:]...)
}

func replaceNode(old, new ast.Node) {
	parent := old.Parent()
	parent.ReplaceChild(parent, old, new)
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
