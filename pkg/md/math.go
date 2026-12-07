package md

import (
	"bytes"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// 公式语法与编辑器预览对齐：$...$ 行内公式，$$...$$ 与 \(...\)、\[...\] 另外的
// 定界形式；$$ 与 \[ 独占段落时是块级公式。
//
// 服务端不计算公式，只把 TeX 源码放进带 data-tex 的占位元素，由前台按需加载的
// KaTeX 渲染——与编辑器预览用的是同一个渲染器，所见即所得；脚本没加载时显示源码。
// 此前前台没有公式支持，编辑器里正常的公式在文章页是一串原始的 $ 文本。

var (
	kindMathInline = ast.NewNodeKind("MathInline")
	kindMathBlock  = ast.NewNodeKind("MathBlock")
)

// mathInlineNode 行内公式，tex 为 TeX 源码。
type mathInlineNode struct {
	ast.BaseInline
	tex []byte
}

func (n *mathInlineNode) Inline() {}

func (n *mathInlineNode) Kind() ast.NodeKind {
	return kindMathInline
}

func (n *mathInlineNode) Text(source []byte) []byte {
	return n.tex
}

func (n *mathInlineNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// mathBlockNode 独占段落的块级公式。单行写法（$$x$$）在 Open 阶段就写好 tex；
// 多行写法由 Continue 逐行收集，Close 时合并。
type mathBlockNode struct {
	ast.BaseBlock
	tex     []byte
	close   string
	multiLn bool
	// opener 是首行从定界符到行尾的原始内容；closed 表示等到了闭合定界符。
	// 多行写法没等到闭合符时整块还原成段落，要用到这两者。
	opener text.Segment
	closed bool
}

func (n *mathBlockNode) Kind() ast.NodeKind {
	return kindMathBlock
}

// IsRaw 声明本节点不含行内内容。否则 goldmark 会把多行公式收集到的行再当行内
// 解析一遍挂成子节点——渲染时被跳过，但字数统计与摘要会读到公式源码。
func (n *mathBlockNode) IsRaw() bool {
	return true
}

func (n *mathBlockNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// mathInlineParser 解析行内公式。排在代码跨度（优先级 100）之后，
// 反引号里的 $ 不会被当成定界符。
type mathInlineParser struct{}

func (s *mathInlineParser) Trigger() []byte {
	return []byte{'$', '\\'}
}

func (s *mathInlineParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) == 0 {
		return nil
	}
	var open, close string
	switch {
	case len(line) > 1 && line[0] == '$' && line[1] == '$':
		open, close = "$$", "$$"
	case line[0] == '$':
		open, close = "$", "$"
	case len(line) > 1 && line[1] == '(':
		open, close = `\(`, `\)`
	case len(line) > 1 && line[1] == '[':
		open, close = `\[`, `\]`
	default:
		return nil
	}

	rest := line[len(open):]
	// 单个 $ 的定界规则从严，避免把"价格 $5，运费 $3"这类正文当成公式：
	// 开定界符后不能紧跟空白
	if open == "$" && (len(rest) == 0 || isASCIISpace(rest[0])) {
		return nil
	}

	tex, ok := s.findClose(block, rest, open, close)
	if !ok {
		return nil
	}
	if len(bytes.TrimSpace(tex)) == 0 {
		return nil
	}
	return &mathInlineNode{tex: tex}
}

func (s *mathInlineParser) CloseBlock(parent ast.Node, pc parser.Context) {
	// nothing to do
}

// findClose 找到闭合定界符并让读取位置停在它之后，返回两者之间的 TeX 源码。
//
// 单个 $ 与 \(...\) 只在同一行内配对；$$ 与 \[ 允许跨行（段落里的多行公式），
// 沿块的后续行继续找，找不到时恢复读取位置。
func (s *mathInlineParser) findClose(block text.Reader, rest []byte, open, close string) ([]byte, bool) {
	multiLn := open == "$$" || open == `\[`
	validate := open == "$"

	if end := indexUnescaped(rest, close); end >= 0 {
		if !validInlineMath(rest, end, close, validate) {
			return nil, false
		}
		block.Advance(len(open) + end + len(close))
		return rest[:end], true
	}
	if !multiLn {
		return nil, false
	}

	startLine, startSeg := block.Position()
	tex := append([]byte(nil), bytes.TrimRight(rest, " \r\n")...)
	for {
		block.AdvanceLine()
		line, segment := block.PeekLine()
		if line == nil {
			break
		}
		end := indexUnescaped(line, close)
		if end < 0 {
			tex = append(tex, '\n')
			tex = append(tex, bytes.TrimRight(line, "\r\n")...)
			continue
		}
		if !validInlineMath(line, end, close, validate) {
			break
		}
		lineNum, _ := block.Position()
		block.SetPosition(lineNum, segment.WithStart(segment.Start+end+len(close)))
		tex = append(tex, '\n')
		tex = append(tex, bytes.TrimRight(line[:end], "\r\n")...)
		return tex, true
	}
	block.SetPosition(startLine, startSeg)
	return nil, false
}

// validInlineMath 检查闭合定界符两侧：内容非空；单个 $ 时闭定界符前不能是空白、
// 后不能紧跟数字（"$5 和 $10"不应被配成公式）。
func validInlineMath(line []byte, end int, close string, strict bool) bool {
	if end == 0 {
		return false
	}
	if strict {
		if isASCIISpace(line[end-1]) {
			return false
		}
		if after := line[end+len(close):]; len(after) > 0 && isASCIIDigit(after[0]) {
			return false
		}
	}
	return true
}

// mathBlockParser 解析独占段落的 $$ 与 \[：定界符后的内容为空时进入多行模式，
// 直到以闭合符结尾的行为止；同一行就闭合的按单行公式块处理。
//
// 没等到闭合符的不算公式块。编辑器预览对未闭合的 $$ 同样回落成普通段落；此前这里
// 一路收集到文末，漏写一个闭合符，其后的标题、列表、正文就全被收进一个报错的
// 公式里，字数与摘要也一并读不到。
type mathBlockParser struct{}

func (b *mathBlockParser) Trigger() []byte {
	return []byte{'$', '\\'}
}

func (b *mathBlockParser) CanInterruptParagraph() bool {
	return true
}

func (b *mathBlockParser) CanAcceptIndentedLine() bool {
	return false
}

func (b *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	pos := pc.BlockOffset()
	if pos < 0 {
		return nil, parser.NoChildren
	}
	line, segment := reader.PeekLine()
	var close string
	switch {
	case bytes.HasPrefix(line[pos:], []byte("$$")):
		close = "$$"
	case bytes.HasPrefix(line[pos:], []byte(`\[`)):
		close = `\]`
	default:
		return nil, parser.NoChildren
	}

	// 首行从定界符到行尾的原始内容（含行尾换行符），还原成段落时作为段首
	node := &mathBlockNode{close: close, opener: segment.WithStart(segment.Start + pos)}

	rest := bytes.TrimRight(line[pos+2:], " \t\r\n")
	switch {
	case len(rest) == 0:
		// 往后找得到以闭合符结尾的行才开块。在这里就放弃的话，后面的内容照常
		// 解析，标题、列表的结构都还在
		if !hasClosingLine(reader.Source(), segment.Stop, close) {
			return nil, parser.NoChildren
		}
		node.multiLn = true
	case bytes.Equal(rest, []byte(close)):
		// 定界符背靠背：空公式块
		node.closed = true
	case bytes.HasSuffix(rest, []byte(close)) && indexUnescaped(rest[:len(rest)-len(close)], close) < 0:
		// 同一行闭合的单行公式块。两个定界符之间不能再出现闭合符：出现了说明这一行
		// 写的是几段行内公式（"$$a$$ 文字 $$b$$"），整行吞成一个公式会把文字埋进
		// 报错的公式里、字数也统计不到，按段落逐段解析。
		// 编辑器预览在这种情况下仍按单行公式处理，是两侧已知的一处差异
		node.tex = bytes.TrimRight(rest[:len(rest)-len(close)], " \t")
		node.closed = true
	default:
		// 定界符后面有内容且没在同一行闭合：不是公式块，交给段落
		return nil, parser.NoChildren
	}
	return node, parser.NoChildren
}

// hasClosingLine 判断 source 自 from（当前行末尾）起有没有以闭合符结尾的行。
// 判定与 Continue 收行时的条件一致。
func hasClosingLine(source []byte, from int, close string) bool {
	if from < len(source) && source[from] == '\n' {
		from++
	}
	for from < len(source) {
		nl := bytes.IndexByte(source[from:], '\n')
		var line []byte
		if nl < 0 {
			line, from = source[from:], len(source)
		} else {
			line, from = source[from:from+nl], from+nl+1
		}
		if bytes.HasSuffix(bytes.TrimRight(line, " \t\r\n"), []byte(close)) {
			return true
		}
	}
	return false
}

func (b *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	n := node.(*mathBlockNode)
	if !n.multiLn {
		// 单行公式块在 Open 阶段已经完整
		return parser.Close
	}

	line, segment := reader.PeekLine()
	trimmed := bytes.TrimRight(line, " \t\r\n")
	if bytes.HasSuffix(trimmed, []byte(n.close)) {
		n.closed = true
		content := bytes.TrimRight(trimmed[:len(trimmed)-len(n.close)], " \t")
		if len(content) > 0 {
			left := len(line) - len(bytes.TrimLeft(line, " \t"))
			seg := segment.WithStart(segment.Start + left)
			seg = seg.WithStop(seg.Start + len(content))
			seg.ForceNewline = true
			n.Lines().Append(seg)
		}
		reader.AdvanceToEOL()
		return parser.Close
	}

	seg := segment
	seg.ForceNewline = true
	n.Lines().Append(seg)
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (b *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {
	n := node.(*mathBlockNode)
	if n.multiLn && !n.closed {
		// 所在的引用块、列表先于闭合符结束：Open 时看到的闭合符在容器外面，够不着，
		// 同样还原成段落
		if parent := n.Parent(); parent != nil {
			parent.ReplaceChild(parent, n, n.toParagraph(reader.Source()))
			return
		}
	}
	if n.multiLn {
		// 逐行收集的内容每行都带结尾换行，去掉末尾那个
		n.tex = bytes.TrimRight(n.Lines().Value(reader.Source()), "\n")
	}
}

// toParagraph 把没等到闭合符的公式块还原成普通段落：首行（定界符本身）加上已经
// 收集到的行，原样作为段落的各行；行首空白、末行的行尾空白照普通段落裁掉。
//
// 行内解析器走到行尾时靠段里的换行符本身输出换行，所以除末行外每行的段都要把
// 行尾换行符包进来。这个段落是替换进去的，不在已打开块的记录里，段落级的转换不会
// 跑到它——首行一定是定界符，它不可能是只由链接引用定义组成的段落，无妨。
func (n *mathBlockNode) toParagraph(source []byte) *ast.Paragraph {
	lines := text.NewSegments()
	lines.Append(n.opener)
	for i := 0; i < n.Lines().Len(); i++ {
		lines.Append(n.Lines().At(i))
	}
	// 容器结束前的空行也收在其中，不保留，否则段落结尾会多出一个换行
	for lines.Len() > 1 {
		last := lines.At(lines.Len() - 1)
		if len(bytes.TrimSpace(source[last.Start:last.Stop])) > 0 {
			break
		}
		lines.SetSliced(0, lines.Len()-1)
	}
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		seg.ForceNewline = false
		seg = seg.TrimLeftSpace(source)
		if i == lines.Len()-1 {
			seg = seg.TrimRightSpace(source)
		} else if seg.Start == seg.Stop || source[seg.Stop-1] != '\n' {
			if nl := lineBreakLen(source[seg.Stop:]); nl > 0 {
				seg = seg.WithStop(seg.Stop + nl)
			}
		}
		lines.Set(i, seg)
	}
	para := ast.NewParagraph()
	para.SetLines(lines)
	para.SetBlankPreviousLines(n.HasBlankPreviousLines())
	return para
}

// lineBreakLen 返回 b 开头的换行符长度：\r\n 为 2，\n 为 1，不是换行符则为 0。
func lineBreakLen(b []byte) int {
	switch {
	case len(b) >= 2 && b[0] == '\r' && b[1] == '\n':
		return 2
	case len(b) >= 1 && b[0] == '\n':
		return 1
	}
	return 0
}

// mathRenderer 把公式渲染成占位元素，源码同时写进 data-tex 与元素内容：
// KaTeX 脚本到位前（或未启用时）读者看到的是 TeX 源码而不是空白。
type mathRenderer struct{}

func (r *mathRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindMathInline, r.renderInline)
	reg.Register(kindMathBlock, r.renderBlock)
}

func (r *mathRenderer) renderInline(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*mathInlineNode)
	_, _ = w.WriteString(`<span class="katex-math" data-tex="`)
	_, _ = w.Write(util.EscapeHTML(n.tex))
	_, _ = w.WriteString(`">`)
	_, _ = w.Write(util.EscapeHTML(n.tex))
	_, _ = w.WriteString(`</span>`)
	return ast.WalkSkipChildren, nil
}

func (r *mathRenderer) renderBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*mathBlockNode)
	_, _ = w.WriteString(`<div class="katex-display-math" data-tex="`)
	_, _ = w.Write(util.EscapeHTML(n.tex))
	_, _ = w.WriteString(`"><code>`)
	_, _ = w.Write(util.EscapeHTML(n.tex))
	_, _ = w.WriteString(`</code></div>`)
	_ = w.WriteByte('\n')
	return ast.WalkSkipChildren, nil
}

// indexUnescaped 返回 close 在 b 中第一次出现的位置，前面带奇数个反斜杠
// （被转义）的出现不算；找不到返回 -1。
func indexUnescaped(b []byte, close string) int {
	for i := 0; i+len(close) <= len(b); {
		j := bytes.Index(b[i:], []byte(close))
		if j < 0 {
			return -1
		}
		k := i + j
		backslashes := 0
		for p := k - 1; p >= 0 && b[p] == '\\'; p-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return k
		}
		i = k + len(close)
	}
	return -1
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t'
}
