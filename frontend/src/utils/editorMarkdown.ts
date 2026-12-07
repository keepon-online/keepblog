/**
 * 编辑器预览的 Markdown 扩展，与前台渲染（pkg/md）保持同一套规则：
 *
 * - GitHub 风格提示块：引用块首行是 > [!NOTE] / [!TIP] / [!IMPORTANT] / [!WARNING] /
 *   [!CAUTION] 时渲染成带标题的提示块。斜杠命令插入的就是这种写法，此前预览和前台
 *   都把它当普通引用，"[!TIP]" 原样显示。
 * - 原始 HTML 白名单：前台只放行不带属性的 br / kbd / sub / sup / mark / details /
 *   summary，其余整段丢弃。预览里再按同一份白名单过滤，白名单外的用占位块标出来，
 *   免得写的时候看着正常、发布后凭空消失。
 * - 放行的标签还要求成对（br 除外）：漏写闭合的 <details> 前台不输出，否则其后的
 *   正文整个被收进默认折叠的块里。预览同样处理，不成对的标签换成占位块。
 *
 * 不直接 import markdown-it：规则作用于 token 数组，由 md-editor-v3 的
 * markdownItConfig 回调安装，也因此可以在 Node 下用伪造的 token 做单测。
 */

export const ALERT_TITLES: Record<string, string> = {
  note: "备注",
  tip: "提示",
  important: "重要",
  warning: "警告",
  caution: "注意"
};

const ALERT_RE = /^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(?:\n|$)/i;

// 与 pkg/md/rawhtml.go 的 rawTagAllowed 是同一个正则（子匹配 1 为闭合标签的 "/"），
// 两边必须字符级一致：pkg/md 的 TestRawTagAllowedInSyncWithEditor 会读取这一行的字面量
// 与 Go 侧逐字比对。JS 里 "/" 写成 \/，大小写不敏感用 i 标志（Go 侧是 (?i:…)）
export const RAW_TAG_ALLOWED =
  /^<\s*(\/?)\s*(br|kbd|sub|sup|mark|details|summary)\s*(?:\/\s*)?>$/i;

export const RAW_HTML_PLACEHOLDER =
  '<span class="raw-html-dropped" title="前台不渲染这段 HTML">原始 HTML 前台不生效</span>';

export interface MdToken {
  type: string;
  content: string;
  info?: string;
  children?: MdToken[] | null;
}

/**
 * 把引用块首行的提示块标记转成 blockquote_open 的 info。
 * 返回识别出的提示块数量；直接修改传入的 token。
 */
export function applyGitHubAlerts(tokens: MdToken[]): number {
  let count = 0;
  for (let i = 0; i < tokens.length; i++) {
    if (tokens[i].type !== "blockquote_open") continue;

    // 引用块里的第一个 inline token；嵌套的更深层引用块不算
    let depth = 0;
    let inline: MdToken | null = null;
    for (let j = i + 1; j < tokens.length; j++) {
      const type = tokens[j].type;
      if (type === "blockquote_open") depth++;
      else if (type === "blockquote_close") {
        if (depth === 0) break;
        depth--;
      } else if (depth === 0 && type === "inline") {
        inline = tokens[j];
        break;
      }
    }
    if (!inline) continue;

    const match = ALERT_RE.exec(inline.content);
    if (!match) continue;
    const kind = match[1].toLowerCase();
    inline.content = inline.content.slice(match[0].length);

    // 子 token 同步去掉首行："["、"!"、"TIP]"…被拆成多个文本 token，直到第一个换行为止
    const children = inline.children ?? [];
    let lineEnd = 0;
    while (lineEnd < children.length && children[lineEnd].type === "text") {
      lineEnd++;
    }
    const breakType = children[lineEnd]?.type;
    if (breakType === "softbreak" || breakType === "hardbreak") {
      children.splice(0, lineEnd + 1);
    } else if (lineEnd === children.length) {
      children.splice(0, lineEnd);
    }

    tokens[i].info = kind;
    count++;
  }
  return count;
}

/** 白名单内的一个标签在所在文本中的位置与种类 */
export interface HtmlTag {
  /** 起止位置：start 含、end 不含 */
  start: number;
  end: number;
  /** 小写标签名 */
  name: string;
  /** 是否闭合标签 */
  closing: boolean;
}

// Go 正则的 \s 只认 [\t\n\f\r ]，JS 的 \s 还匹配 \v 与不换行空格等 Unicode 空白。
// 白名单标签本身全是可见 ASCII，所以标签里一旦出现可见 ASCII 与这四种空白之外的
// 字符，前台必然不放行；预览同样拒掉，两边才是同一口径
const OUTSIDE_GO_SYNTAX_RE = /[^\x20-\x7e\t\n\f\r]/;

/**
 * 按出现顺序返回 raw 里各个标签；没有标签，或有任何一个不是白名单内的完整标签时
 * 返回 null。与 pkg/md/rawhtml.go 的 allowedTags 同一逻辑
 */
export function splitAllowedTags(raw: string): HtmlTag[] | null {
  const tags: HtmlTag[] = [];
  let offset = 0;
  while (offset < raw.length) {
    const start = raw.indexOf("<", offset);
    if (start < 0) break;
    const end = raw.indexOf(">", start);
    if (end < 0) return null;
    const text = raw.slice(start, end + 1);
    const match = RAW_TAG_ALLOWED.exec(text);
    if (!match || OUTSIDE_GO_SYNTAX_RE.test(text)) return null;
    tags.push({
      start,
      end: end + 1,
      // 去掉两端尖括号后的标签体，如 "/kbd"、"br /"
      name: raw
        .slice(start + 1, end)
        .replace(/^[ \t\r\n/]+|[ \t\r\n/]+$/g, "")
        .toLowerCase(),
      closing: match[1] === "/"
    });
    offset = end + 1;
  }
  return tags.length > 0 ? tags : null;
}

/** 报告一段 HTML 里每个 "<" 开头的片段是否都是白名单内的完整标签（且至少有一个） */
export function allTagsAllowed(raw: string): boolean {
  return splitAllowedTags(raw) !== null;
}

/** 通过白名单的原始 HTML token 与其中的标签 */
interface RawHtmlCandidate {
  token: MdToken;
  tags: HtmlTag[];
  /** 成对检查后各标签是否放行，与 tags 一一对应 */
  keep: boolean[];
}

/**
 * 给各候选里的标签标注是否放行，与 pkg/md/rawhtml.go 的 markUnbalanced 同一逻辑：
 * br 是空元素，单独成立；其余标签的开始先放行并压栈，闭合标签要与栈顶同名才放行
 * 并出栈；全文结束后还留在栈里的开始标签撤回放行
 */
function markPaired(cands: RawHtmlCandidate[]): void {
  const stack: { cand: RawHtmlCandidate; idx: number }[] = [];
  for (const cand of cands) {
    cand.tags.forEach((tag, idx) => {
      if (tag.name === "br") {
        cand.keep[idx] = true;
      } else if (!tag.closing) {
        cand.keep[idx] = true;
        stack.push({ cand, idx });
      } else if (stack.length > 0) {
        const top = stack[stack.length - 1];
        if (top.cand.tags[top.idx].name === tag.name) {
          cand.keep[idx] = true;
          stack.pop();
        }
      }
    });
  }
  for (const open of stack) {
    open.cand.keep[open.idx] = false;
  }
}

/**
 * 按前台的白名单过滤预览里的原始 HTML，白名单外的替换成占位块。
 * 返回被处理的 token 数（内容被改写过的 html_block / html_inline）
 */
export function applyRawHtmlPolicy(tokens: MdToken[]): number {
  const cands: RawHtmlCandidate[] = [];
  let dropped = 0;
  // 先序深度优先：候选的顺序就是标签在全文中的出现顺序
  const walk = (list: MdToken[]) => {
    for (const token of list) {
      if (token.type === "html_block" || token.type === "html_inline") {
        const tags = splitAllowedTags(token.content);
        // 行内 token 必须恰好是一个标签。不满足的与整段都不在白名单内的 html_block
        // 一样直接换成占位块，其中的标签也不参与成对检查
        const sole =
          tags !== null &&
          tags.length === 1 &&
          tags[0].start === 0 &&
          tags[0].end === token.content.length;
        if (tags && (token.type === "html_block" || sole)) {
          cands.push({ token, tags, keep: tags.map(() => false) });
        } else {
          token.content = RAW_HTML_PLACEHOLDER;
          dropped++;
        }
      }
      if (token.children) walk(token.children);
    }
  };
  walk(tokens);
  markPaired(cands);

  for (const { token, tags, keep } of cands) {
    if (keep.every(Boolean)) continue;
    dropped++;
    // 只把不放行的标签换成占位块，其余标签与文字原样保留
    const raw = token.content;
    let text = "";
    let last = 0;
    tags.forEach((tag, i) => {
      text += raw.slice(last, tag.start);
      text += keep[i] ? raw.slice(tag.start, tag.end) : RAW_HTML_PLACEHOLDER;
      last = tag.end;
    });
    text += raw.slice(last);
    // 标签全被换掉、其余只剩空白时就是整块占位（前台此时整个块都不输出）
    token.content =
      text.trim() === RAW_HTML_PLACEHOLDER ? RAW_HTML_PLACEHOLDER : text;
  }
  return dropped;
}

// 只描述用到的 markdown-it 接口；它的 Token 类没有索引签名，这里按 any 承接
type MarkdownItLike = {
  core: {
    ruler: {
      push(name: string, fn: (state: { tokens: any[] }) => void): void;
    };
  };
  renderer: {
    rules: Record<string, any>;
  };
};

/**
 * 安装到 md-editor-v3 的 markdown-it 实例上（markdownItConfig 回调）。
 * 两条规则都 push 到核心规则末尾：内置的 xss 规则先过滤一遍，这里再按前台白名单收口。
 */
export function installEditorMarkdownExtensions(md: MarkdownItLike): void {
  md.core.ruler.push("keepblog_alerts", state => {
    applyGitHubAlerts(state.tokens as MdToken[]);
  });
  md.core.ruler.push("keepblog_raw_html_policy", state => {
    applyRawHtmlPolicy(state.tokens as MdToken[]);
  });

  // md-editor-v3 没有单独的 blockquote_open 渲染规则，走默认的 renderToken；
  // 这里只接管带 info 的提示块，其余交回默认实现
  md.renderer.rules.blockquote_open = (
    tokens: MdToken[],
    idx: number,
    options: unknown,
    _env: unknown,
    slf: { renderToken: (t: MdToken[], i: number, o: unknown) => string }
  ): string => {
    const kind = tokens[idx].info ?? "";
    if (ALERT_TITLES[kind]) {
      return `<blockquote class="markdown-alert markdown-alert-${kind}">\n<p class="markdown-alert-title">${ALERT_TITLES[kind]}</p>\n`;
    }
    return slf.renderToken(tokens, idx, options);
  };
}
