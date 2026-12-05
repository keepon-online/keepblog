import { test } from "node:test";
import assert from "node:assert/strict";
import { SLUG_RE, slugify } from "../src/utils/slug.ts";

const assertValidOrEmpty = (slug: string) => {
  assert.ok(
    slug === "" || SLUG_RE.test(slug),
    `slug 应匹配 ${SLUG_RE} 或为空，实际为 "${slug}"`
  );
};

test("slugify: 中文标题转拼音音节并以连字符连接", () => {
  const slug = slugify("Go 并发编程核心原理");
  assert.equal(slug, "go-bing-fa-bian-cheng-he-xin-yuan-li");
  assertValidOrEmpty(slug);
});

test("slugify: 英文单词与数字原样保留并转小写", () => {
  const slug = slugify("Hello World 2024");
  assert.equal(slug, "hello-world-2024");
  assertValidOrEmpty(slug);
});

test("slugify: 中英混排时符号只作为分隔符", () => {
  const slug = slugify("Vue 3 响应式原理（下篇）！");
  assert.equal(slug, "vue-3-xiang-ying-shi-yuan-li-xia-pian");
  assertValidOrEmpty(slug);
});

test("slugify: 空标题与纯符号标题返回空串", () => {
  assert.equal(slugify(""), "");
  assert.equal(slugify("!!!###"), "");
  assert.equal(slugify("   "), "");
});

test("slugify: 超长标题在连字符边界处截断到 60 字符", () => {
  const slug = slugify(
    "深入理解 Go 语言 channel 底层实现原理与调度器协作机制完全指南详解篇"
  );
  assert.ok(slug.length <= 60, `长度应不超过 60，实际为 ${slug.length}`);
  assert.ok(slug.endsWith("-yu"), "应在连字符边界处截断");
  assertValidOrEmpty(slug);
});

test("slugify: 产出恒满足后端 slug 校验规则", () => {
  const titles = [
    "所谓并发",
    "TypeScript 类型体操入门",
    "2024 年度总结",
    "a-b-c 已经是 slug 的标题",
    "emoji 🎉 表情标题",
    "全角符号·间隔·标题",
    "  前后空格  "
  ];
  for (const title of titles) {
    assertValidOrEmpty(slugify(title));
  }
});
