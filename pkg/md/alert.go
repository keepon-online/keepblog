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

// GitHub 风格提示块：引用块第一行是 [!NOTE] / [!TIP] / [!IMPORTANT] / [!WARNING] / [!CAUTION]。
// 编辑器的斜杠命令（/tip、/warn、/note）插入的就是这种写法，此前前台把它当普通引用
// 渲染，"[!TIP]" 这几个字符原样显示在正文里。语法沿用 GitHub 的，导出的 Markdown
// 在 GitHub 上同样渲染成提示块。
//
// 标记必须独占首行（与 GitHub 一致）：标记后跟正文的不算提示块。

var alertMarker = regexp.MustCompile(`^\[!((?i:NOTE|TIP|IMPORTANT|WARNING|CAUTION))\][ \t]*(?:\r?\n|$)`)

// alertTitles 提示块标题，与编辑器预览（utils/editorMarkdown.ts）保持一致。
var alertTitles = map[string]string{
	"note":      "备注",
	"tip":       "提示",
	"important": "重要",
	"warning":   "警告",
	"caution":   "注意",
}

var kindAlertTitle = ast.NewNodeKind("AlertTitle")

// alertTitleNode 提示块标题行，渲染成 <p class="markdown-alert-title">。
type alertTitleNode struct {
	ast.BaseBlock
	text string
}

func (n *alertTitleNode) Kind() ast.NodeKind {
	return kindAlertTitle
}

func (n *alertTitleNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type alertEnhancer struct{}

func (alertEnhancer) Transform(node *gast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	_ = gast.Walk(node, func(n gast.Node, entering bool) (gast.WalkStatus, error) {
		if !entering {
			return gast.WalkContinue, nil
		}
		bq, ok := n.(*gast.Blockquote)
		if !ok {
			return gast.WalkContinue, nil
		}
		para, ok := bq.FirstChild().(*gast.Paragraph)
		if !ok {
			return gast.WalkContinue, nil
		}
		// 首行可能被拆成多个文本节点（"["、"!" 是行内解析的触发字符），从段首
		// 收集到第一个带软换行的文本节点为止，拼起来才是完整的首行
		var lineNodes []*gast.Text
		var lineText []byte
		endedByBreak := false
		for c := para.FirstChild(); c != nil; {
			tx, ok := c.(*gast.Text)
			if !ok {
				break
			}
			lineNodes = append(lineNodes, tx)
			lineText = append(lineText, tx.Text(source)...)
			c = tx.NextSibling()
			if tx.SoftLineBreak() || tx.HardLineBreak() {
				endedByBreak = true
				break
			}
		}
		if len(lineNodes) == 0 {
			return gast.WalkContinue, nil
		}

		trimmed := bytes.TrimSpace(lineText)
		m := alertMarker.FindSubmatch(trimmed)
		if m == nil || len(m[0]) != len(trimmed) {
			return gast.WalkContinue, nil
		}
		// 标记必须独占首行：首行以换行结束，或它就是段落唯一的 内容
		if !endedByBreak && lineNodes[len(lineNodes)-1].NextSibling() != nil {
			return gast.WalkContinue, nil
		}
		kind := strings.ToLower(util.BytesToReadOnlyString(m[1]))

		// 连同首行的文本节点一起移除，行尾的软换行随之消失
		for _, tx := range lineNodes {
			para.RemoveChild(para, tx)
		}
		if para.FirstChild() == nil {
			bq.RemoveChild(bq, para)
		}

		bq.SetAttributeString("class", []byte("markdown-alert markdown-alert-"+kind))
		title := &alertTitleNode{text: alertTitles[kind]}
		if ref := bq.FirstChild(); ref != nil {
			bq.InsertBefore(bq, ref, title)
		} else {
			bq.AppendChild(bq, title)
		}
		return gast.WalkContinue, nil
	})
}

type alertRenderer struct{}

func (r *alertRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindAlertTitle, r.renderTitle)
}

func (r *alertRenderer) renderTitle(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<p class="markdown-alert-title">`)
		_, _ = w.WriteString(node.(*alertTitleNode).text)
		_, _ = w.WriteString("</p>\n")
	}
	return ast.WalkContinue, nil
}
