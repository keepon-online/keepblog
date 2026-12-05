import { test } from "node:test";
import assert from "node:assert/strict";
import {
  findAll,
  pickNonOverlapping,
  resolveApplyRange
} from "../src/utils/textRange.ts";

test("findAll: 列出全部不重叠出现位置，重叠的子串不重复计数", () => {
  assert.deepEqual(findAll("的的之时", "的的"), [{ from: 0, to: 2 }]);
  assert.deepEqual(findAll("go go go", "go"), [
    { from: 0, to: 2 },
    { from: 3, to: 5 },
    { from: 6, to: 8 }
  ]);
  assert.deepEqual(findAll("abc", ""), []);
  assert.deepEqual(findAll("abc", "zz"), []);
});

test("resolveApplyRange: 快照区间原文未变时原样应用", () => {
  const doc = "前文 原选区 后文";
  assert.deepEqual(resolveApplyRange(doc, { from: 3, to: 6 }, "原选区"), {
    kind: "exact",
    from: 3,
    to: 6
  });
});

test("resolveApplyRange: 原文之前有插入时按内容重新定位到唯一匹配", () => {
  const doc = "在前面插了几个字 原选区 后文";
  const target = resolveApplyRange(doc, { from: 3, to: 6 }, "原选区");
  assert.equal(target.kind, "relocated");
  // "在前面插了几个字 " 共 9 个字符，原选区整体后移
  assert.deepEqual(target, { kind: "relocated", from: 9, to: 12 });
});

test("resolveApplyRange: 原文已被改写或出现多处时无法定位", () => {
  assert.deepEqual(resolveApplyRange("改没了", { from: 0, to: 3 }, "原选区"), {
    kind: "unresolved",
    matches: 0
  });
  // 快照区间已失效，而"原文"在全文出现两次：无法判断该替换哪一处
  assert.deepEqual(
    resolveApplyRange("原文 原文", { from: 1, to: 3 }, "原文"),
    { kind: "unresolved", matches: 2 }
  );
});

test("resolveApplyRange: 快照区间越界不会被误判为有效", () => {
  // 区间越界但原文在全篇唯一：按重新定位处理，而不是原样应用
  assert.equal(
    resolveApplyRange("ab", { from: 0, to: 9 }, "ab").kind,
    "relocated"
  );
  assert.equal(
    resolveApplyRange("ab", { from: 0, to: 9 }, "zz").kind,
    "unresolved"
  );
});

test("resolveApplyRange: 没有选区原文时退化为在给定位置插入", () => {
  assert.deepEqual(resolveApplyRange("abc", { from: 2, to: 2 }, ""), {
    kind: "exact",
    from: 2,
    to: 2
  });
  assert.deepEqual(resolveApplyRange("abc", null, ""), {
    kind: "exact",
    from: 0,
    to: 0
  });
});

test("pickNonOverlapping: 丢弃与前一区间重叠的候选", () => {
  const picked = pickNonOverlapping([
    { from: 10, to: 12, id: "b" },
    { from: 0, to: 4, id: "a" },
    { from: 11, to: 15, id: "c" },
    { from: 12, to: 14, id: "d" }
  ]);
  assert.deepEqual(
    picked.map(p => p.id),
    ["a", "b", "d"]
  );
});
