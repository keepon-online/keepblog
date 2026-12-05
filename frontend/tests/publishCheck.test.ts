import { test } from "node:test";
import assert from "node:assert/strict";
import {
  cjkWeightedLength,
  checkImagesAlt,
  checkInternalLinks,
  checkSlugFormat,
  checkSummaryLength,
  checkTitleSerp,
  countExternalLinks,
  countImagesMissingAlt,
  countInternalLinks,
  computePublishHealthScore,
  findHeadingJump,
  runPublishChecks,
  type PublishCheckResults
} from "../src/utils/publishCheck.ts";
import { SLUG_RE } from "../src/utils/slug.ts";

test("cjkWeightedLength: 汉字计 1、其余计 0.5", () => {
  assert.equal(cjkWeightedLength("并发"), 2);
  assert.equal(cjkWeightedLength("Go并发"), 3); // G o 各 0.5，并发各 1
  assert.equal(cjkWeightedLength(""), 0);
});

test("checkTitleSerp: 超过 30 个 CJK 等效字符时告警", () => {
  const ok = checkTitleSerp("Go 并发编程核心原理");
  assert.equal(ok.level, "ok");
  const longTitle = "这是一个非常长的标题用来测试搜索结果页面截断风险的场景描述".repeat(
    1
  ) + "更多补充文字让标题变得足够长";
  const warn = checkTitleSerp(longTitle);
  assert.equal(warn.level, "warn");
});

test("checkSummaryLength: 空摘要沿用既有提示，过短过长各有提示", () => {
  assert.equal(
    checkSummaryLength("").hint,
    "未配置文章摘要，前台将自动截取正文首段"
  );
  assert.equal(checkSummaryLength("太短").level, "warn");
  const ok = checkSummaryLength("字".repeat(80));
  assert.equal(ok.level, "ok");
  assert.equal(checkSummaryLength("字".repeat(200)).level, "warn");
});

test("checkSlugFormat: 留空允许，非法格式报 error", () => {
  assert.equal(checkSlugFormat("").level, "ok");
  assert.equal(checkSlugFormat("  ").level, "ok");
  assert.equal(checkSlugFormat("go-concurrency-101").level, "ok");
  assert.equal(checkSlugFormat("Go Concurrency").level, "error");
  assert.equal(checkSlugFormat("-abc-").level, "error");
  assert.equal(checkSlugFormat("a".repeat(81)).level, "error");
  assert.equal(checkSlugFormat("a".repeat(80)).level, "ok");
});

test("checkSlugFormat: 判定与 utils/slug.ts 的 SLUG_RE 保持一致", () => {
  // publishCheck.ts 为支持 Node 单测复制了 SLUG_RE，这里盯住两份规则不漂移
  const samples = ["abc", "a-b", "A", "a--b", "-a", "a-", "a b", "a_b", "a/b", "1"];
  for (const s of samples) {
    const result = checkSlugFormat(s);
    if (SLUG_RE.test(s)) {
      assert.equal(result.level, "ok", `"${s}" 应被接受`);
    } else {
      assert.equal(result.level, "error", `"${s}" 应被拒绝`);
    }
  }
});

test("countImagesMissingAlt / checkImagesAlt: 识别 ![]() 形式", () => {
  const content = "![封面](a.png) ![](b.png) ![]( c.png ) ![描述](d.png)";
  assert.equal(countImagesMissingAlt(content), 2);
  assert.equal(checkImagesAlt(content).level, "warn");
  assert.equal(checkImagesAlt("![ok](a.png)").level, "ok");
});

test("findHeadingJump: 识别 h1 → h3 且跳过代码块内的 # 行", () => {
  const md = [
    "# 标题",
    "",
    "```go",
    "# 这是注释不是标题",
    "```",
    "",
    "### 直接跳级",
    "",
    "## 正常回退不触发"
  ].join("\n");
  assert.deepEqual(findHeadingJump(md), { from: 1, to: 3 });
  assert.equal(findHeadingJump("# 一\n## 二\n### 三"), null);
  assert.equal(findHeadingJump("没有标题"), null);
});

test("countInternalLinks / countExternalLinks: 分别统计内外链", () => {
  const content =
    "参考 [Go 文档](https://go.dev) 与 [站内文章](/post/go-channel) 以及 [相对路径](/tags/go)";
  assert.equal(countExternalLinks(content), 1);
  assert.equal(countInternalLinks(content), 2);
  assert.equal(checkInternalLinks("纯文本无链接").level, "info");
  assert.equal(checkInternalLinks(content).level, "ok");
});

const allOkChecks: PublishCheckResults = {
  title: { level: "ok", hint: "" },
  titleSerp: { level: "ok", hint: "" },
  summary: { level: "ok", hint: "" },
  slug: { level: "ok", hint: "" },
  imagesAlt: { level: "ok", hint: "" },
  headingJump: { level: "ok", hint: "" },
  internalLinks: { level: "ok", hint: "" },
  externalLinks: { level: "ok", hint: "" }
};

test("computePublishHealthScore: 全部达标满分 100，逐项劣化递减", () => {
  const full = computePublishHealthScore({
    checks: allOkChecks,
    taxonomyLevel: "ok",
    coverConfigured: true,
    wordCount: 200,
    unlabeledCodeBlocks: 0
  });
  assert.equal(full, 100);

  const degraded = computePublishHealthScore({
    checks: {
      ...allOkChecks,
      slug: { level: "error", hint: "" },
      imagesAlt: { level: "warn", hint: "" },
      headingJump: { level: "warn", hint: "" },
      internalLinks: { level: "info", hint: "" }
    },
    taxonomyLevel: "warn",
    coverConfigured: false,
    wordCount: 50,
    unlabeledCodeBlocks: 2
  });
  // 15+10+15+5+10+0+0+0+0+0+2 = 57
  assert.equal(degraded, 57);
  assert.ok(degraded < full);
});

test("runPublishChecks: 一次性返回全部检查结果", () => {
  const results = runPublishChecks({
    title: "一篇标题",
    summary: "",
    slug: "",
    content: "![](x.png)\n# 标题\n\n[内链](/post/a)"
  });
  assert.equal(results.imagesAlt.level, "warn");
  assert.equal(results.summary.level, "warn");
  assert.equal(results.slug.level, "ok");
  assert.equal(results.internalLinks.level, "ok");
  assert.equal(results.externalLinks.level, "ok");
});
