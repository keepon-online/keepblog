import { test } from "node:test";
import assert from "node:assert/strict";
import {
  ALERT_TITLES,
  RAW_HTML_PLACEHOLDER,
  allTagsAllowed,
  applyGitHubAlerts,
  applyRawHtmlPolicy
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
    { type: "html_block", content: "<details>\n<summary>展开</summary>\n" },
    { type: "html_block", content: "<iframe src=\"https://x.example\"></iframe>\n" }
  ];
  assert.equal(applyRawHtmlPolicy(tokens), 2);
  const children = tokens[0].children;
  assert.equal(children[1].content, "<kbd>");
  assert.equal(children[3].content, "</kbd>");
  assert.equal(children[4].content, RAW_HTML_PLACEHOLDER);
  assert.equal(tokens[1].content, "<details>\n<summary>展开</summary>\n");
  assert.equal(tokens[2].content, RAW_HTML_PLACEHOLDER);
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
