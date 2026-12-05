/**
 * Markdown Front Matter（YAML 子集）解析与序列化。
 *
 * .md 导入导出只用得到"字符串 / 字符串数组"两类值，这里按行解析这一子集，
 * 不引入 YAML 库。原先用正则只认 title/description 两个键，导出时带走的
 * 标签、分类、系列、封面在导入时全部丢失。
 */

export type FrontMatterValue = string | string[];
export type FrontMatter = Record<string, FrontMatterValue>;

export interface ParsedMarkdown {
  frontMatter: FrontMatter;
  body: string;
}

const DELIMITER = /^---\s*$/;

/**
 * 拆出开头的 Front Matter 块。没有闭合分隔线时整篇都当正文，
 * 避免 half-written 的 `---` 把内容吃掉。
 */
export function parseMarkdownWithFrontMatter(raw: string): ParsedMarkdown {
  // 正文原样保留（含 CRLF），只有解析 Front Matter 时才去掉行尾的 \r
  const rawLines = raw.replace(/^\uFEFF/, "").split("\n");
  const lines = rawLines.map(line => line.replace(/\r$/, ""));
  if (!DELIMITER.test(lines[0] ?? "")) {
    return { frontMatter: {}, body: rawLines.join("\n") };
  }

  let end = -1;
  for (let i = 1; i < lines.length; i++) {
    if (DELIMITER.test(lines[i]) || /^\.\.\.\s*$/.test(lines[i])) {
      end = i;
      break;
    }
  }
  if (end === -1) {
    return { frontMatter: {}, body: rawLines.join("\n") };
  }

  const bodyLines = rawLines.slice(end + 1);
  while (bodyLines.length > 0 && bodyLines[0].trim() === "") {
    bodyLines.shift();
  }

  return {
    frontMatter: parseYamlSubset(lines.slice(1, end)),
    body: bodyLines.join("\n")
  };
}

/** 序列化为带 Front Matter 的 Markdown，空值与空列表不输出 */
export function stringifyMarkdownWithFrontMatter(
  frontMatter: FrontMatter,
  body: string
): string {
  const lines: string[] = ["---"];
  for (const [key, value] of Object.entries(frontMatter)) {
    if (Array.isArray(value)) {
      if (value.length === 0) continue;
      lines.push(`${key}:`, ...value.map(item => `  - ${quote(item)}`));
    } else if (value !== "") {
      lines.push(`${key}: ${quote(value)}`);
    }
  }
  lines.push("---", "");
  return lines.join("\n") + "\n" + body;
}

/**
 * 把标题一类的自由文本变成安全的文件名：去掉各文件系统不允许的字符，
 * 折叠空白，限制长度。
 */
export function sanitizeFilename(name: string, max = 60): string {
  const cleaned = name
    .replace(/[\\/:*?"<>|\u0000-\u001f]/g, " ")
    .replace(/\s+/g, " ")
    .replace(/^[.\s]+/, "")
    .trim();
  return (cleaned || "untitled").slice(0, max).trim() || "untitled";
}

// 解析 Front Matter 内部：逐行识别 "key: value"、"key:" + 缩进列表项、
// "key: |" / "key: >" 多行文本与 "key: [a, b]" 行内数组。
// 嵌套对象等更复杂的结构不在支持范围内，整个键丢弃。
function parseYamlSubset(lines: string[]): FrontMatter {
  const result: FrontMatter = {};
  let key = "";
  let list: string[] | null = null;
  let listValid = true;
  let scalar: string[] | null = null;
  let fold = false;

  const flush = () => {
    if (!key) return;
    if (list && listValid && list.length > 0) {
      result[key] = list;
    } else if (scalar) {
      const value = scalar.join(fold ? " " : "\n").trim();
      if (value) result[key] = value;
    }
    key = "";
    list = null;
    listValid = true;
    scalar = null;
  };

  for (const rawLine of lines) {
    const line = rawLine.replace(/\s+$/, "");
    const trimmed = line.trim();

    if (!trimmed || trimmed.startsWith("#")) {
      // 多行文本里的空行保留为段落间隔
      if (scalar) scalar.push("");
      continue;
    }

    // 顶格的 key: value 结束上一个列表；缩进的列表项归属当前列表
    const listItem = line.match(/^\s+-\s*(.*)$/);
    if (list && /^\s/.test(line)) {
      if (listItem && !/^\s*[\w.-]+:\s*/.test(listItem[1])) {
        list.push(unquote(listItem[1]));
      } else {
        // 列表项是对象（- name: x）等不支持的形式：该键丢弃
        listValid = false;
      }
      continue;
    }

    const isNestedKey = /^\s+[\w.-]+:\s/.test(line);
    if (scalar && /^\s+/.test(line) && !isNestedKey) {
      scalar.push(trimmed);
      continue;
    }

    const kv = trimmed.match(/^([A-Za-z0-9_.-]+):\s*(.*)$/);
    if (!kv || /^\s/.test(line)) continue;

    flush();
    key = kv[1].toLowerCase();
    const value = kv[2].trim();

    if (value === "|" || value === ">") {
      scalar = [];
      fold = value === ">";
    } else if (value === "") {
      list = [];
    } else if (value.startsWith("[") && value.endsWith("]")) {
      const items = value
        .slice(1, -1)
        .split(",")
        .map(item => unquote(item))
        .filter(Boolean);
      if (items.length > 0) result[key] = items;
      key = "";
    } else {
      result[key] = unquote(value);
      key = "";
    }
  }
  flush();
  return result;
}

// 去掉引号与引号外的行尾注释
function unquote(value: string): string {
  const v = value.trim();
  const doubleQuoted = v.match(/^"(?:[^"\\]|\\.)*"/);
  if (doubleQuoted) {
    return doubleQuoted[0]
      .slice(1, -1)
      .replace(/\\"/g, '"')
      .replace(/\\\\/g, "\\");
  }
  const singleQuoted = v.match(/^'[^']*'/);
  if (singleQuoted) {
    return singleQuoted[0].slice(1, -1).replace(/''/g, "'");
  }
  return v.replace(/\s+#.*$/, "").trim();
}

function quote(value: string): string {
  return `"${value.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}
