package md

import (
	"bytes"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// 上下标语法与编辑器预览对齐（markdown-it-sub / markdown-it-sup）：
// H~2~O 渲染下标，x^2^ 渲染上标。此前前台没有对应解析器，单个波浪线被 GFM 的
// 删除线规则吃掉，H~2~O 在前台显示成"H + 删除线的 2 + O"。
//
// 实现沿用 GFM 删除线的套路：行内解析器只认单个标记符并压入定界符栈，
// 由定界符处理器配对。两个波浪线（~~）不是上下标，原样交还给删除线解析器。

var (
	kindSubscript   = ast.NewNodeKind("Subscript")
	kindSuperscript = ast.NewNodeKind("Superscript")
)

// scriptNode 是上下标节点，tag 区分 sub / sup。
type scriptNode struct {
	ast.BaseInline
	tag string
}

func (n *scriptNode) Inline() {}

func (n *scriptNode) Kind() ast.NodeKind {
	if n.tag == "sub" {
		return kindSubscript
	}
	return kindSuperscript
}

func (n *scriptNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// scriptDelimiterProcessor 只让"单标记符配单标记符"成对。
type scriptDelimiterProcessor struct {
	marker byte
	tag    string
}

func (p *scriptDelimiterProcessor) IsDelimiter(b byte) bool {
	return b == p.marker
}

func (p *scriptDelimiterProcessor) CanOpenCloser(opener, closer *parser.Delimiter) bool {
	return opener.Char == closer.Char && opener.OriginalLength == closer.OriginalLength
}

func (p *scriptDelimiterProcessor) OnMatch(consumes int) ast.Node {
	return &scriptNode{tag: p.tag}
}

type scriptParser struct {
	marker    byte
	processor parser.DelimiterProcessor
	// strictOpen / strictClose 非空时对标记符加额外约束，见 subOpenAllowed。
	// 两个都判不过的标记符由本解析器直接按文本输出，不再交给删除线规则。
	strictOpen  func(line []byte) bool
	strictClose func(source []byte, pos int, line []byte) bool
}

func (s *scriptParser) Trigger() []byte {
	return []byte{s.marker}
}

func (s *scriptParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	line, segment := block.PeekLine()
	node := parser.ScanDelimiter(line, before, 1, s.processor)

	// 只认单个标记符：`~~` / `^^` 不是上下标（~~ 是删除线），交给后续解析器；
	// 紧跟在同类标记符后面的也不处理，避免 ~~~ 这类连续标记被拆错
	if node == nil || node.OriginalLength != 1 || before == rune(s.marker) {
		return nil
	}

	if s.strictOpen != nil {
		allowed := (node.CanOpen && s.strictOpen(line)) ||
			(node.CanClose && s.strictClose(block.Source(), segment.Start, line))
		if !allowed {
			// 普通波浪线：自己吃掉按文本输出。若返回 nil，会被 GFM 删除线规则接手
			// 渲染成 <del>，范围写法照样出错
			block.Advance(1)
			return ast.NewTextSegment(segment.WithStop(segment.Start + 1))
		}
	}

	node.Segment = segment.WithStop(segment.Start + 1)
	block.Advance(1)
	pc.PushDelimiter(node)
	return node
}

func (s *scriptParser) CloseBlock(parent ast.Node, pc parser.Context) {
	// nothing to do
}

var subScriptProcessor = &scriptDelimiterProcessor{marker: '~', tag: "sub"}

// subOpenAllowed 判断行首这个 ~ 能否作为下标的开标记符。
//
// 下标比编辑器预览（markdown-it-sub，内容不限）多两条约束：中文技术文章里
// "5~10 分钟，20~30 个"这类范围写法很常见，同一行只要再出现一个 ~ 就会被配成
// 下标。约束是——到同一行下一个 ~ 之间不能有空白，且那个 ~ 后面不能紧跟数字。
// 真正的下标（H~2~O、x~i~）不受影响。
func subOpenAllowed(line []byte) bool {
	next := bytes.IndexByte(line[1:], '~')
	if next < 0 {
		return true
	}
	if bytes.IndexFunc(line[1:1+next], unicode.IsSpace) >= 0 {
		return false
	}
	return subCloseFollowedOK(line[1+next+1:])
}

func subCloseFollowedOK(after []byte) bool {
	return len(after) == 0 || !isASCIIDigit(after[0])
}

// subCloseAllowed 判断当前位置这个 ~ 能否作为下标的闭合标记符：同一行上一个 ~ 必须
// 是合法的开标记符（按原样重跑一遍扫描，确认它当时确实入了栈），且它俩之间没有别的 ~。
func subCloseAllowed(source []byte, pos int, line []byte) bool {
	start := pos
	for start > 0 && source[start-1] != '\n' {
		start--
	}
	prefix := source[start:pos]

	k := bytes.LastIndexByte(prefix, '~')
	if k < 0 {
		return false
	}
	var before rune = ' '
	if k > 0 {
		before, _ = utf8.DecodeLastRune(prefix[:k])
	}
	opener := parser.ScanDelimiter(prefix[k:], before, 1, subScriptProcessor)
	if opener == nil || opener.OriginalLength != 1 || !opener.CanOpen {
		return false
	}
	if bytes.IndexFunc(prefix[k+1:], unicode.IsSpace) >= 0 {
		return false
	}
	return subCloseFollowedOK(line[1:])
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// scriptRenderer 把上下标节点渲染成 <sub> / <sup>。
type scriptRenderer struct{}

func (r *scriptRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindSubscript, r.renderScript)
	reg.Register(kindSuperscript, r.renderScript)
}

func (r *scriptRenderer) renderScript(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*scriptNode)
	if entering {
		_, _ = w.WriteString("<" + n.tag + ">")
	} else {
		_, _ = w.WriteString("</" + n.tag + ">")
	}
	return ast.WalkContinue, nil
}
