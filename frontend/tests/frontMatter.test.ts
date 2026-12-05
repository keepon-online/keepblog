import { test } from "node:test";
import assert from "node:assert/strict";
import {
  parseMarkdownWithFrontMatter,
  sanitizeFilename,
  stringifyMarkdownWithFrontMatter
} from "../src/utils/frontMatter.ts";

test("parse: 识别标题、描述、标签列表与正文", () => {
  const parsed = parseMarkdownWithFrontMatter(
    [
      "---",
      'title: "Go 并发编程"',
      "description: '聊聊 channel 的底层实现'",
      "tags:",
      '  - "Go"',
      "  - 并发",
      "---",
      "",
      "# 正文",
      "",
      "内容"
    ].join("\n")
  );
  assert.deepEqual(parsed.frontMatter, {
    title: "Go 并发编程",
    description: "聊聊 channel 的底层实现",
    tags: ["Go", "并发"]
  });
  assert.equal(parsed.body, "# 正文\n\n内容");
});

test("parse: 行内数组、多行文本与行尾注释", () => {
  const parsed = parseMarkdownWithFrontMatter(
    [
      "---",
      "tags: [Go, \"Vue 3\", 'Rust']",
      "category: 后端 # 分类",
      "description: >",
      "  第一行",
      "  第二行",
      "summary: |",
      "  保留",
      "  换行",
      "---",
      "正文"
    ].join("\n")
  );
  assert.deepEqual(parsed.frontMatter, {
    tags: ["Go", "Vue 3", "Rust"],
    category: "后端",
    description: "第一行 第二行",
    summary: "保留\n换行"
  });
});

test("parse: 转义引号被还原，键名不区分大小写", () => {
  const parsed = parseMarkdownWithFrontMatter(
    '---\nTitle: "所谓 \\"并发\\""\nSERIES: Go 系列\n---\n'
  );
  assert.deepEqual(parsed.frontMatter, {
    title: '所谓 "并发"',
    series: "Go 系列"
  });
});

test("parse: 嵌套对象与对象列表整个键丢弃，不影响其它键", () => {
  const parsed = parseMarkdownWithFrontMatter(
    [
      "---",
      "title: 标题",
      "models:",
      "  - name: deepseek",
      "    model: deepseek-chat",
      "telegram:",
      "  token: abc",
      "draft: false",
      "---",
      "正文"
    ].join("\n")
  );
  assert.deepEqual(parsed.frontMatter, { title: "标题", draft: "false" });
});

test("parse: 没有 Front Matter 或分隔线未闭合时整篇当正文", () => {
  assert.deepEqual(parseMarkdownWithFrontMatter("# 标题\n正文"), {
    frontMatter: {},
    body: "# 标题\n正文"
  });
  assert.deepEqual(parseMarkdownWithFrontMatter("---\ntitle: x\n正文"), {
    frontMatter: {},
    body: "---\ntitle: x\n正文"
  });
});

test("parse: 兼容 CRLF 与 BOM", () => {
  const parsed = parseMarkdownWithFrontMatter(
    "\uFEFF---\r\ntitle: 标题\r\n---\r\n\r\n正文\r\n"
  );
  assert.deepEqual(parsed.frontMatter, { title: "标题" });
  assert.equal(parsed.body, "正文\r\n");
});

test("stringify → parse 往返不丢信息", () => {
  const frontMatter = {
    title: '带 "引号" 与 \\ 反斜杠',
    date: "2026-12-05T00:00:00.000Z",
    description: "摘要",
    tags: ["Go", "并发"],
    empty: "",
    emptyList: []
  };
  const text = stringifyMarkdownWithFrontMatter(frontMatter, "# 正文\n内容");
  assert.equal(
    text,
    [
      "---",
      'title: "带 \\"引号\\" 与 \\\\ 反斜杠"',
      'date: "2026-12-05T00:00:00.000Z"',
      'description: "摘要"',
      "tags:",
      '  - "Go"',
      '  - "并发"',
      "---",
      "",
      "# 正文",
      "内容"
    ].join("\n")
  );
  const parsed = parseMarkdownWithFrontMatter(text);
  assert.deepEqual(parsed.frontMatter, {
    title: frontMatter.title,
    date: frontMatter.date,
    description: "摘要",
    tags: ["Go", "并发"]
  });
  assert.equal(parsed.body, "# 正文\n内容");
});

test("sanitizeFilename: 去掉非法字符（含 Windows 不允许的引号）并限制长度", () => {
  assert.equal(
    sanitizeFilename('Go/并发: "编程"? <核心>|原理*'),
    "Go 并发 编程 核心 原理"
  );
  assert.equal(sanitizeFilename("...hidden..."), "hidden...");
  assert.equal(sanitizeFilename("   "), "untitled");
  assert.equal(sanitizeFilename("a".repeat(100), 30).length, 30);
});
