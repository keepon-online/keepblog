/**
 * 编辑器预览的 Markdown 扩展，与前台渲染（pkg/md）保持同一套规则：
 *
 * - GitHub 风格提示块：引用块首行是 > [!NOTE] / [!TIP] / [!IMPORTANT] / [!WARNING] /
 *   [!CAUTION] 时渲染成带标题的提示块。斜杠命令插入的就是这种写法，此前预览和前台
 *   都把它当普通引用，"[!TIP]" 原样显示。
 * - 原始 HTML 白名单：前台只放行不带属性的 br / kbd / sub / sup / mark / details /
 *   summary，其余整段丢弃。预览里再按同一份白名单过滤，白名单外的用占位块标出来，
 *   免得写的时候看着正常、发布后凭空消失。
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

// 与 pkg/md/rawhtml.go 的 rawTagAllowed 保持一致
export const RAW_TAG_ALLOWED =
  /^<\s*\/?\s*(br|kbd|sub|sup|mark|details|summary)(?:\s*\/?\s*)?>$/i;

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

/** 报告一段 HTML 里每个 "<" 开头的片段是否都是白名单内的完整标签 */
export function allTagsAllowed(raw: string): boolean {
  let rest = raw;
  let sawTag = false;
  for (;;) {
    const start = rest.indexOf("<");
    if (start < 0) return sawTag;
    const end = rest.indexOf(">", start);
    if (end < 0) return false;
    if (!RAW_TAG_ALLOWED.test(rest.slice(start, end + 1))) return false;
    sawTag = true;
    rest = rest.slice(end + 1);
  }
}

/**
 * 按前台的白名单过滤预览里的原始 HTML，白名单外的替换成占位块。
 * 返回被替换的数量。
 */
export function applyRawHtmlPolicy(tokens: MdToken[]): number {
  let dropped = 0;
  const walk = (list: MdToken[]) => {
    for (const token of list) {
      if (token.type === "html_block") {
        if (!allTagsAllowed(token.content)) {
          token.content = RAW_HTML_PLACEHOLDER;
          dropped++;
        }
      } else if (token.type === "html_inline") {
        if (!RAW_TAG_ALLOWED.test(token.content)) {
          token.content = RAW_HTML_PLACEHOLDER;
          dropped++;
        }
      }
      if (token.children) walk(token.children);
    }
  };
  walk(tokens);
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
