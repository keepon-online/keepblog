import { test } from "node:test";
import assert from "node:assert/strict";
import {
  ALERT_TITLES,
  RAW_HTML_PLACEHOLDER,
  RAW_TAG_ALLOWED,
  allTagsAllowed,
  applyGitHubAlerts,
  applyRawHtmlPolicy,
  splitAllowedTags
} from "../src/utils/editorMarkdown.ts";

/** 模拟 markdown-it 对 "> [!TIP]\n> 正文" 的解析结果 */
function blockquoteWith(content, children) {
  return [
    { type: "blockquote_open", content: "" },
    { type: "paragraph_open", content: "" },
    { type: "inline", content, children },
    { type: "paragraph_close", content: "" },
    { type: "blockquote_close", content: "" }
  ];
}

test("applyGitHubAlerts: 标记独占首行时转成提示块", () => {
  const tokens = blockquoteWith("[!TIP]\n这是一个提示", [
    { type: "text", content: "[" },
    { type: "text", content: "!TIP" },
    { type: "text", content: "]" },
    { type: "softbreak", content: "" },
    { type: "text", content: "这是一个提示" }
  ]);
  assert.equal(applyGitHubAlerts(tokens), 1);
  assert.equal(tokens[0].info, "tip");
  const inline = tokens[2];
  assert.equal(inline.content, "这是一个提示");
  assert.deepEqual(
    inline.children.map(c => c.type),
    ["text"]
  );
  assert.equal(inline.children[0].content, "这是一个提示");
  assert.ok(ALERT_TITLES[tokens[0].info]);
});

test("applyGitHubAlerts: 五种类型与大小写", () => {
  for (const kind of ["NOTE", "TIP", "IMPORTANT", "WARNING", "CAUTION", "note"]) {
    const tokens = blockquoteWith(`[!${kind}]\n正文`, [
      { type: "text", content: `[!${kind}]` },
      { type: "softbreak", content: "" },
      { type: "text", content: "正文" }
    ]);
    assert.equal(applyGitHubAlerts(tokens), 1, kind);
    assert.equal(tokens[0].info, kind.toLowerCase());
  }
});

test("applyGitHubAlerts: 只有标记、没有正文", () => {
  const tokens = blockquoteWith("[!TIP]", [{ type: "text", content: "[!TIP]" }]);
  assert.equal(applyGitHubAlerts(tokens), 1);
  assert.equal(tokens[2].content, "");
  assert.deepEqual(tokens[2].children, []);
});

test("applyGitHubAlerts: 标记后跟正文、未知类型、标记不在首行都不算提示块", () => {
  const notAlone = blockquoteWith("[!TIP] 同一行", [
    { type: "text", content: "[!TIP] 同一行" }
  ]);
  assert.equal(applyGitHubAlerts(notAlone), 0);
  assert.equal(notAlone[0].info, undefined);

  const unknown = blockquoteWith("[!HELLO]\nx", [
    { type: "text", content: "[!HELLO]" },
    { type: "softbreak", content: "" },
    { type: "text", content: "x" }
  ]);
  assert.equal(applyGitHubAlerts(unknown), 0);
  assert.equal(unknown[2].content, "[!HELLO]\nx");

  const notFirstLine = blockquoteWith("前言\n[!TIP]\nx", [
    { type: "text", content: "前言" },
    { type: "softbreak", content: "" },
    { type: "text", content: "[!TIP]" },
    { type: "softbreak", content: "" },
    { type: "text", content: "x" }
  ]);
  assert.equal(applyGitHubAlerts(notFirstLine), 0);
});

test("applyGitHubAlerts: 普通引用不受影响", () => {
  const tokens = blockquoteWith("普通引用", [{ type: "text", content: "普通引用" }]);
  assert.equal(applyGitHubAlerts(tokens), 0);
  assert.equal(tokens[2].content, "普通引用");
});

test("applyRawHtmlPolicy: 白名单内保留，白名单外替换成占位块", () => {
  const tokens = [
    { type: "inline", content: "", children: [
      { type: "text", content: "按 " },
      { type: "html_inline", content: "<kbd>" },
      { type: "text", content: "Ctrl" },
      { type: "html_inline", content: "</kbd>" },
      { type: "html_inline", content: "<br class=\"x\">" }
    ] },
    // 标签成对且正确嵌套的块才原样保留；漏写闭合的情况见下面的成对用例
    {
      type: "html_block",
      content: "<details>\n<summary>展开</summary>\n</details>\n"
    },
    { type: "html_block", content: "<iframe src=\"https://x.example\"></iframe>\n" }
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 2);
  const children = tokens[0].children;
  assert.equal(children[1].content, "<kbd>");
  assert.equal(children[3].content, "</kbd>");
  assert.equal(children[4].content, RAW_HTML_PLACEHOLDER);
  assert.equal(
    tokens[1].content,
    "<details>\n<summary>展开</summary>\n</details>\n"
  );
  assert.equal(tokens[2].content, RAW_HTML_PLACEHOLDER);
});

test("RAW_TAG_ALLOWED: 与前台同一口径，只放行不带属性的白名单标签", () => {
  for (const ok of [
    "<br>",
    "<br >",
    "<br/>",
    "<br />",
    "</kbd>",
    "<KBD>",
    "<mark  >"
  ]) {
    assert.equal(RAW_TAG_ALLOWED.test(ok), true, ok);
  }
  for (const no of [
    "",
    "<br",
    "<br class=x>",
    "<details open>",
    "<script",
    // 行内 token 必须恰好是一个标签：前后夹了文字、或者有两个标签都不算
    "x<br>y",
    "<br><br>"
  ]) {
    assert.equal(RAW_TAG_ALLOWED.test(no), false, no);
  }
});

test("splitAllowedTags: 按出现顺序给出位置、小写标签名与是否闭合", () => {
  const raw = "<details>\n<Summary >标题</summary>\n</KBD >";
  const tags = splitAllowedTags(raw);
  assert.deepEqual(
    tags.map(t => [raw.slice(t.start, t.end), t.name, t.closing]),
    [
      ["<details>", "details", false],
      ["<Summary >", "summary", false],
      ["</summary>", "summary", true],
      ["</KBD >", "kbd", true]
    ]
  );
  // 起止位置：start 含、end 不含
  assert.equal(raw.slice(tags[1].end, tags[2].start), "标题");
  assert.equal(tags[3].end, raw.length);
});

test("splitAllowedTags: 没有标签或有白名单外的片段时返回 null", () => {
  for (const no of [
    "",
    "纯文字",
    "<br",
    "<br class=x>",
    "<script",
    "a < b",
    "<details>\n纯文字 a < b\n</details>",
    "<details>\n<script\n</details>",
    // Go 正则的 \s 只认 ASCII 空白：不换行空格、垂直制表符夹在标签里时前台不放行
    "<br\u00a0>",
    "<br\u000b>"
  ]) {
    assert.equal(splitAllowedTags(no), null, no);
    assert.equal(allTagsAllowed(no), false, no);
  }
  // 多个标签都合法时全部返回，不会只认第一个
  assert.equal(splitAllowedTags("<kbd>x</kbd>").length, 2);
});

/** 一段正文：pieces 依次是文字与行内 HTML（以 "<" 开头的是 html_inline） */
function paragraphWith(...pieces: string[]) {
  return [
    { type: "paragraph_open", content: "" },
    {
      type: "inline",
      content: pieces.join(""),
      children: pieces.map(content => ({
        type: content.startsWith("<") ? "html_inline" : "text",
        content
      }))
    },
    { type: "paragraph_close", content: "" }
  ];
}

test("applyRawHtmlPolicy: 漏写闭合的 details 只换掉它自己，文字与 summary 照常", () => {
  const tokens = [
    { type: "html_block", content: "<details>\n<summary>标题</summary>\n" },
    { type: "html_block", content: "<details>\n标题\n" },
    ...paragraphWith("正文段落")
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 2);
  assert.equal(
    tokens[0].content,
    `${RAW_HTML_PLACEHOLDER}\n<summary>标题</summary>\n`
  );
  assert.equal(tokens[1].content, `${RAW_HTML_PLACEHOLDER}\n标题\n`);
  // 其后的正文不会被收进折叠块：段落 token 不受影响
  assert.equal(tokens[3].children[0].content, "正文段落");
});

test("applyRawHtmlPolicy: 开闭分在前后两个 html_block 的 details 全部保留", () => {
  const tokens = [
    { type: "html_block", content: "<details>\n" },
    ...paragraphWith("正文段落"),
    { type: "html_block", content: "</details>\n" }
  ];
  const before = tokens.map(t => t.content);
  assert.equal(applyRawHtmlPolicy(tokens), 0);
  assert.deepEqual(
    tokens.map(t => t.content),
    before
  );
});

test("applyRawHtmlPolicy: 配对可以跨越 html_block 与行内", () => {
  const tokens = [
    { type: "html_block", content: "<mark>\n" },
    ...paragraphWith("重点", "</mark>", " 结尾")
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 0);
  assert.equal(tokens[0].content, "<mark>\n");
  assert.deepEqual(
    tokens[2].children.map(c => c.content),
    ["重点", "</mark>", " 结尾"]
  );
});

test("applyRawHtmlPolicy: 孤立的闭合标签、未闭合与自闭合写法的行内标签换成占位块", () => {
  const tokens = [
    ...paragraphWith("文字", "</kbd>", "结尾"),
    ...paragraphWith("按 ", "<kbd>", "Ctrl 继续"),
    ...paragraphWith("按 ", "<kbd/>", " 继续")
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 3);
  assert.deepEqual(
    tokens.flatMap(t => t.children ?? []).map(c => c.content),
    [
      "文字",
      RAW_HTML_PLACEHOLDER,
      "结尾",
      "按 ",
      RAW_HTML_PLACEHOLDER,
      "Ctrl 继续",
      "按 ",
      RAW_HTML_PLACEHOLDER,
      " 继续"
    ]
  );
});

test("applyRawHtmlPolicy: 嵌套写错时能配对的照常放行，其余换成占位块", () => {
  const tokens = [
    {
      type: "html_block",
      content: "<details>\n<summary>x\n</details>\n</summary>\n"
    }
  ];
  // 两个标签被换掉，但只算处理了一个 token
  assert.equal(applyRawHtmlPolicy(tokens), 1);
  assert.equal(
    tokens[0].content,
    [
      RAW_HTML_PLACEHOLDER,
      "<summary>x",
      RAW_HTML_PLACEHOLDER,
      "</summary>",
      ""
    ].join("\n")
  );
});

test("applyRawHtmlPolicy: 配对不看大小写", () => {
  const tokens = paragraphWith("按 ", "<KBD>", "Ctrl", "</kbd>", " 继续");
  assert.equal(applyRawHtmlPolicy(tokens), 0);
  assert.deepEqual(
    tokens[1].children.map(c => c.content),
    ["按 ", "<KBD>", "Ctrl", "</kbd>", " 继续"]
  );
});

test("applyRawHtmlPolicy: 跨段落配对的行内标签照常放行", () => {
  const tokens = [
    ...paragraphWith("前 ", "<mark>", "a"),
    ...paragraphWith("b", "</mark>", " 后")
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 0);
  assert.deepEqual(
    tokens.flatMap(t => t.children ?? []).map(c => c.content),
    ["前 ", "<mark>", "a", "b", "</mark>", " 后"]
  );
});

test("applyRawHtmlPolicy: br 是空元素，单独成立", () => {
  const tokens = paragraphWith("第一行", "<br />", "第二行", "<br>");
  assert.equal(applyRawHtmlPolicy(tokens), 0);
  assert.deepEqual(
    tokens[1].children.map(c => c.content),
    ["第一行", "<br />", "第二行", "<br>"]
  );
});

test("applyRawHtmlPolicy: 白名单外的块不参与配对，其后的 </details> 不因它放行", () => {
  const tokens = [
    // 整块都不在白名单内：直接换成占位块，其中的 <details> 不进栈
    { type: "html_block", content: "<details>\n<script>alert(1)</script>\n" },
    ...paragraphWith("正文"),
    { type: "html_block", content: "</details>\n" }
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 2);
  assert.equal(tokens[0].content, RAW_HTML_PLACEHOLDER);
  // 标签全被换掉、只剩空白：整块就是占位块，不留换行
  assert.equal(tokens[4].content, RAW_HTML_PLACEHOLDER);
});

test("applyRawHtmlPolicy: 白名单外的行内标签换成占位块，不影响其余标签配对", () => {
  const tokens = paragraphWith(
    "按 ",
    "<kbd>",
    "Ctrl ",
    '<br class="x">',
    "</kbd>",
    " 继续"
  );
  assert.equal(applyRawHtmlPolicy(tokens), 1);
  assert.deepEqual(
    tokens[1].children.map(c => c.content),
    ["按 ", "<kbd>", "Ctrl ", RAW_HTML_PLACEHOLDER, "</kbd>", " 继续"]
  );
});

test("applyRawHtmlPolicy: 行内 token 必须恰好是一个标签", () => {
  const tokens = [
    {
      type: "inline",
      content: "",
      children: [{ type: "html_inline", content: "x<br>y" }]
    }
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 1);
  assert.equal(tokens[0].children[0].content, RAW_HTML_PLACEHOLDER);
});

test("allTagsAllowed: 与前台 Go 实现同一口径", () => {
  for (const ok of ["<br>", "<kbd>x</kbd>", "<details>\n<summary>t</summary>\n</details>", "<br />"]) {
    assert.equal(allTagsAllowed(ok), true, ok);
  }
  for (const no of [
    "",
    "纯文字",
    "<br",
    "<br class=x>",
    "<script",
    "a < b",
    "<details>\n纯文字 a < b\n</details>",
    "<details>\n<script\n</details>"
  ]) {
    assert.equal(allTagsAllowed(no), false, no);
  }
});
