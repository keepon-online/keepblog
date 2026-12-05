import { test } from "node:test";
import assert from "node:assert/strict";
import { parseCandidateLines } from "../src/utils/candidates.ts";

test("parseCandidateLines: 解析带数字编号的候选标题", () => {
  const text = "1. 第一个标题\n2. 第二个标题\n3. 第三个标题";
  assert.deepEqual(parseCandidateLines(text, 5), [
    "第一个标题",
    "第二个标题",
    "第三个标题"
  ]);
});

test("parseCandidateLines: 解析星号列表并跳过空行", () => {
  const text = "* 标签一\n\n* 标签二\n   \n*标签三\n";
  assert.deepEqual(parseCandidateLines(text, 8), ["标签一", "标签二", "标签三"]);
});

test("parseCandidateLines: limit 截断候选数量", () => {
  const text = "甲\n乙\n丙\n丁\n戊\n己";
  assert.deepEqual(parseCandidateLines(text, 2), ["甲", "乙"]);
});

test("parseCandidateLines: 支持中文顿号编号 1、", () => {
  const text = "1、标题甲\n2、标题乙";
  assert.deepEqual(parseCandidateLines(text, 5), ["标题甲", "标题乙"]);
});
